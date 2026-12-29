package handlers

import (
	"fmt"
	"log/slog"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (h *Handler) HandleChange(c tele.Context) error {
	return h.HandleChangeGroup(c)
}

func (h *Handler) HandleChangeUniversity(c tele.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()
	state, _, err := h.restoreProfile(ctx, c.Sender().ID)
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось загрузить профиль. Попробуйте ещё раз позже."))
	}
	if state == nil {
		return h.HandleRole(c)
	}
	if state.Role == domain.RoleTeacher {
		return h.chooseProfileUniversity(ctx, c, state)
	}
	state.Step = "choosing_university"
	state.FlowNonce = newFlowNonce()
	h.StateManager.Set(c.Sender().ID, state)

	universities, err := h.UniversityService.GetAll(ctx)
	if err != nil {
		slog.Error("load universities failed", "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось загрузить список вузов. Попробуйте ещё раз позже."))
	}
	_ = c.Send(localization.Telegram(c).Text("Выберите новый вуз. Текущие подписки сохранятся."))
	return c.Send(localization.Telegram(c).Text("Доступные вузы:"), keyboards.UniversitySelector(universities, state.FlowNonce))
}

func (h *Handler) HandleChangeGroup(c tele.Context) error {
	if teacher, err := h.teacherProfile(c); err != nil {
		return err
	} else if teacher {
		return h.HandleChangeTeacher(c)
	}
	return h.beginGroupChange(c, "main", 0)
}

func (h *Handler) beginGroupChange(c tele.Context, destination string, page int) error {
	if teacher, err := h.teacherProfile(c); err != nil {
		return err
	} else if teacher {
		return h.showTeacherSettings(c)
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	state, err := h.readyState(ctx, c.Sender().ID)
	if err != nil {
		slog.Error("restore profile before group change failed", "user_id", c.Sender().ID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось загрузить профиль. Попробуйте ещё раз позже."))
	}
	if state == nil {
		if destination != "subscriptions" {
			return c.Send(localization.Telegram(c).Text("Сначала выберите вуз: /change_university"))
		}
		state = &dto.UserState{}
	}
	state.Step = "awaiting_query"
	state.SearchType = dto.SearchTypeGroup
	state.FlowNonce = newFlowNonce()
	state.GroupChangeDestination = destination
	state.GroupChangePage = page
	state.SetSelectedGroupDefault = destination != "subscriptions" || state.GroupID == ""
	h.StateManager.Set(c.Sender().ID, state)

	backArguments := []string{destination}
	if destination == "subscriptions" {
		backArguments = append(backArguments, fmt.Sprint(page))
	}
	backArguments = append(backArguments, state.FlowNonce)
	prompt := groupInputPrompt(state.UniversityID, localization.Telegram(c))
	if destination == "subscriptions" {
		prompt = localization.Telegram(c).Text("Добавление группы. Основная подписка не изменится.\n\n") + qualifiedGroupPrompt(localization.Telegram(c))
		if state.GroupID == "" {
			prompt = localization.Telegram(c).Text("Добавление первой группы. Она станет основной.\n\n") + qualifiedGroupPrompt(localization.Telegram(c))
		}
	} else {
		prompt = localization.Telegram(c).Text("Смена основной группы. Прежняя останется в подписках.\n\n") + prompt
	}
	markup := keyboards.BackButton("cancel_group_change", backArguments...)
	if c.Callback() != nil {
		_ = c.Respond()
		return editOrSend(c, prompt, markup)
	}
	notice, err := h.sendTelegram(ctx, c, c.Recipient(), localization.Telegram(c).Text("Открываю выбор группы…"), &tele.ReplyMarkup{RemoveKeyboard: true}, tele.Silent)
	if err != nil {
		return err
	}
	defer func() { _ = h.deleteTelegram(ctx, c, notice) }()
	return c.Send(prompt, markup)
}
