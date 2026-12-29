package handlers

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (h *Handler) HandleHotline(c tele.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()
	if _, err := h.UserService.RegisterOrGetUser(ctx, fmt.Sprint(c.Sender().ID), c.Sender().Username); err != nil {
		slog.Error("hotline register user failed", "user_id", c.Sender().ID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось открыть форму обращения. Попробуйте позже."))
	}
	state, _, err := h.restoreProfile(ctx, c.Sender().ID)
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось открыть форму обращения. Попробуйте позже."))
	}
	if state == nil {
		state = &dto.UserState{}
	}
	state.Step = "choosing_hotline_type"
	state.FlowNonce = newFlowNonce()
	h.StateManager.Set(c.Sender().ID, state)
	text := localization.Telegram(c).Text("Горячая линия\n\nСообщите об ошибке расписания, предложите новое учебное заведение или отправьте пожелание о работе бота. Выберите тип обращения:")
	if c.Callback() != nil {
		return editOrSend(c, text, keyboards.HotlineTypeSelector(state.FlowNonce))
	}
	return c.Send(text, keyboards.HotlineTypeSelector(state.FlowNonce))
}

func (h *Handler) HandleHotlineType(c tele.Context) error {
	args := callbackArguments(c)
	if len(args) < 2 || (args[0] != domain.SupportRequestUpdateExisting && args[0] != domain.SupportRequestNewInstitution && args[0] != domain.SupportRequestFeedback) {
		return respondStaleCallback(c)
	}
	current := h.StateManager.Get(c.Sender().ID)
	if !validFlow(current, "choosing_hotline_type", args[1]) {
		return respondStaleCallback(c)
	}
	_ = c.Respond()
	state := current
	state.Step = "awaiting_hotline_submission"
	state.HotlineType = args[0]
	state.FlowNonce = newFlowNonce()
	h.StateManager.Set(c.Sender().ID, state)
	return editOrSend(
		c,
		hotlineTemplate(args[0], localization.Telegram(c)),
		hotlineCancelButton(state.FlowNonce, localization.Telegram(c)),
	)
}

func (h *Handler) HandleCancelHotline(c tele.Context) error {
	args := callbackArguments(c)
	current := h.StateManager.Get(c.Sender().ID)
	if len(args) < 1 || !validFlow(current, "awaiting_hotline_submission", args[0]) {
		return respondStaleCallback(c)
	}
	_ = c.Respond()
	ctx, cancel := reqCtx(c)
	defer cancel()
	state, _, err := h.restoreProfile(ctx, c.Sender().ID)
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось восстановить профиль."))
	}
	if state == nil {
		state = &dto.UserState{}
	}
	state.Step = "choosing_hotline_type"
	state.FlowNonce = newFlowNonce()
	h.StateManager.Set(c.Sender().ID, state)
	return editOrSend(
		c,
		localization.Telegram(c).Text("Горячая линия\n\nВыберите тип обращения:"),
		keyboards.HotlineTypeSelector(state.FlowNonce),
	)
}

func (h *Handler) HandleHotlineSubmission(c tele.Context, input string) error {
	state := h.StateManager.Get(c.Sender().ID)
	if state == nil || state.Step != "awaiting_hotline_submission" {
		return c.Send(localization.Telegram(c).Text("Сначала откройте горячую линию: /hotline"))
	}
	details := strings.TrimSpace(input)
	length := utf8.RuneCountInString(details)
	if length < 20 {
		return c.Send(localization.Telegram(c).Text("Добавьте больше информации — минимум 20 символов."), hotlineCancelButton(state.FlowNonce, localization.Telegram(c)))
	}
	if utf8.RuneCountInString(state.HotlineContext)+length > 4096 {
		return c.Send(localization.Telegram(c).Text("Сообщение слишком длинное. Максимум — 4096 символов."), hotlineCancelButton(state.FlowNonce, localization.Telegram(c)))
	}

	ctx, cancel := reqCtx(c)
	defer cancel()
	id, err := h.SupportRequestService.Submit(ctx, fmt.Sprint(c.Sender().ID), state.HotlineType, state.HotlineContext+details)
	if errors.Is(err, domain.ErrSupportRequestBlocked) {
		return nil
	}
	if errors.Is(err, domain.ErrSupportRequestLimit) {
		return c.Send(localization.Telegram(c).Text("У вас уже есть три открытых обращения. Дождитесь решения администратора."), hotlineCancelButton(state.FlowNonce, localization.Telegram(c)))
	}
	if err != nil {
		slog.Error("submit hotline request failed", "user_id", c.Sender().ID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось сохранить обращение. Попробуйте позже."), hotlineCancelButton(state.FlowNonce, localization.Telegram(c)))
	}
	restored, _, restoreErr := h.restoreProfile(ctx, c.Sender().ID)
	if restoreErr != nil || restored == nil {
		h.StateManager.Delete(c.Sender().ID)
		return c.Send(fmt.Sprintf(localization.Telegram(c).Text("Обращение принято. Номер заявки: %s\nОтвет придёт в этот чат."), id))
	}
	return c.Send(
		fmt.Sprintf(localization.Telegram(c).Text("Обращение принято. Номер заявки: %s\nОтвет администратора придёт в этот чат."), id),
		h.mainMenu(c),
	)
}

func hotlineTemplate(requestType string, languages ...localization.Language) string {
	if requestType == domain.SupportRequestFeedback {
		return localization.First(languages).Text("Пожелания и обратная связь\n\nНапишите одним сообщением, что вы хотели бы улучшить или добавить. Можно рассказать о любой части бота — привязка к расписанию и шаблон не нужны. От 20 до 4096 символов.\n\nОбращение будет отправлено администраторам только после отправки вами текста.")
	}
	if requestType == domain.SupportRequestNewInstitution {
		return localization.First(languages).Text("Скопируйте шаблон, заполните его и отправьте одним сообщением:\n\n") +
			localization.First(languages).Text("Учебное заведение:\n") +
			localization.First(languages).Text("Тип и город (вуз, колледж и т. п.):\n") +
			localization.First(languages).Text("Официальный сайт:\n") +
			localization.First(languages).Text("Прямая ссылка на расписание:\n") +
			localization.First(languages).Text("Как на сайте выбирается группа:\n") +
			localization.First(languages).Text("Дополнительный комментарий:")
	}
	return localization.First(languages).Text("Скопируйте шаблон, заполните его и отправьте одним сообщением:\n\n") +
		localization.First(languages).Text("Учебное заведение:\n") +
		localization.First(languages).Text("Группа или подразделение:\n") +
		localization.First(languages).Text("Ссылка на страницу расписания:\n") +
		localization.First(languages).Text("Что изменилось или работает неверно:\n") +
		localization.First(languages).Text("Дополнительный комментарий:")
}

func hotlineCancelButton(flowNonce string, languages ...localization.Language) *tele.ReplyMarkup {
	menu := &tele.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data(localization.First(languages).Text("Назад"), "cancel_hotline", flowNonce)))
	return menu
}

func (h *Handler) HandleScheduleFeedback(c tele.Context) error {
	if isGroupChat(c) {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Отправьте обращение в личном чате с ботом")})
	}
	_ = c.Respond()
	args := callbackArguments(c)
	if len(args) != 2 {
		return respondStaleCallback(c)
	}
	date, err := time.Parse("2006-01-02", args[1])
	if err != nil {
		return respondStaleCallback(c)
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleCallbackTarget(ctx, c, args, 0)
	if target == nil {
		return nil
	}
	return h.openScheduleReport(c, target, date)
}
