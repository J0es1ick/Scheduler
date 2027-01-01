package handlers

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/scheduletext"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func isAssistantControl(text string) bool {
	switch strings.ToLower(text) {
	case "помогать улучшать scheduler ai", "отключить обучение", "конфиденциальность", "начать заново", "подтвердить", "отмена":
		return true
	}
	return false
}

func (h *Handler) HandleAccount(c tele.Context) error {
	if h.AI == nil {
		return c.Send(localization.Telegram(c).Text("Управление аккаунтом недоступно."))
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	id := fmt.Sprint(c.Sender().ID)
	if _, err := h.UserService.RegisterOrGetUser(ctx, id, c.Sender().Username); err != nil {
		return err
	}
	link, err := h.AI.AccessURL(ctx, "telegram", id)
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось открыть настройки аккаунта."))
	}
	return c.Send(localization.Telegram(c).Text("Настройки аккаунта Scheduler. Личная ссылка действует 10 минут. Никому её не пересылайте.\n")+link, tele.NoPreview)
}

func (h *Handler) HandleAI(c tele.Context) error {
	if h.AI == nil {
		return c.Send(localization.Telegram(c).Text("Scheduler AI сейчас недоступен."))
	}
	text := strings.TrimSpace(strings.TrimPrefix(c.Text(), "/ai"))
	if text == "" {
		text = "/ai"
	}
	sent, err := h.assistantMessage(c, assistant.Input{Text: text})
	if !sent && err == nil {
		ctx, cancel := reqCtx(c)
		defer cancel()
		if !h.AI.Enabled(ctx, "telegram") {
			return c.Send(localization.Telegram(c).Text(assistant.DisabledMessage))
		}
		return c.Send(localization.Telegram(c).Text("Уточните запрос или выберите действие в меню /start."))
	}
	return err
}

func (h *Handler) HandleAIAnswer(c tele.Context) error {
	return h.assistantCallback(c, true)
}

func (h *Handler) HandleAIChoice(c tele.Context) error {
	return h.assistantCallback(c, false)
}

func (h *Handler) assistantCallback(c tele.Context, confirmation bool) error {
	args := callbackArguments(c)
	if h.AI == nil || isGroupChat(c) || len(args) != 2 || args[1] == "" || c.Sender() == nil {
		return respondStaleCallback(c)
	}
	if h.StateManager != nil {
		if state := h.StateManager.Get(c.Sender().ID); state != nil && state.Step != "done" && state.Step != "choosing_role" {
			return respondStaleCallback(c)
		}
	}
	input := assistant.Input{Text: args[0]}
	if confirmation {
		input.Ticket = args[1]
	} else {
		input.ChoiceID = args[1]
	}
	_ = c.Respond()
	_, err := h.assistantMessage(c, input)
	return err
}

func assistantKeyboard(r assistant.Result, lang localization.Language) *tele.ReplyMarkup {
	menu := &tele.ReplyMarkup{}
	if r.Ticket != "" {
		menu.Inline(menu.Row(menu.Data(lang.Text("Подтвердить"), "ai_answer", "да", r.Ticket), menu.Data(lang.Text("Отмена"), "ai_answer", "нет", r.Ticket)))
		return menu
	}
	if r.ChoiceID == "" || len(r.Choices) == 0 {
		return nil
	}
	rows := make([]tele.Row, 0, len(r.Choices)+1)
	for i, choice := range r.Choices {
		rows = append(rows, menu.Row(menu.Data(choice, "ai_choice", fmt.Sprint(i+1), r.ChoiceID)))
	}
	rows = append(rows, menu.Row(menu.Data(lang.Text("Отмена"), "ai_choice", "/cancel", r.ChoiceID)))
	menu.Inline(rows...)
	return menu
}

func (h *Handler) assistantMessage(c tele.Context, input assistant.Input) (bool, error) {
	ctx, cancel := reqCtx(c)
	defer cancel()
	id := fmt.Sprint(c.Sender().ID)
	var key string
	if c.Callback() != nil {
		key = "cb:" + c.Callback().ID
	} else if c.Message() != nil {
		key = fmt.Sprint(c.Message().ID)
	} else {
		return false, nil
	}
	input.ID, input.User, input.Surface = key, id, "telegram"
	r, err := h.AI.Talk(ctx, input)
	if err != nil {
		return true, c.Send(localization.Telegram(c).Text("Не удалось обработать запрос. Проверьте профиль через /start."))
	}
	if r.Text == "" {
		return false, nil
	}
	if r.Schedule != nil && len(r.Schedule.Days) > 0 && !isGroupChat(c) {
		state := h.StateManager.Get(c.Sender().ID)
		if state == nil || state.Step == "done" {
			state, err = h.readyState(ctx, c.Sender().ID)
			if err != nil {
				return true, sendScheduleLoadError(c, err)
			}
			if state != nil {
				return true, h.sendAssistantSchedule(ctx, c, state, r.Schedule)
			}
		}
	}
	opts := &tele.SendOptions{DisableWebPagePreview: true, ReplyMarkup: assistantKeyboard(r, localization.Telegram(c))}
	if opts.ReplyMarkup == nil && (input.ChoiceID != "" || input.Ticket != "") {
		if st := h.StateManager.Get(c.Sender().ID); st != nil && st.Step == "done" {
			opts.ReplyMarkup = h.mainMenu(c)
		}
	}
	parts := dialogue.Parts(r.Text)
	for i, part := range parts {
		options := opts
		if i < len(parts)-1 {
			options = &tele.SendOptions{DisableWebPagePreview: true}
		}
		if err = c.Send(part, options); err != nil {
			return true, err
		}
	}
	if (input.ChoiceID != "" || input.Ticket != "") && c.Callback() != nil && c.Message() != nil {
		_ = h.editTelegramMarkup(ctx, c, c.Message(), &tele.ReplyMarkup{})
	}
	for _, file := range r.Files {
		doc := &tele.Document{File: tele.FromReader(bytes.NewReader(file.Data)), FileName: file.Name}
		if err = c.Send(doc); err != nil {
			return true, err
		}
	}
	if slices.Contains(r.Changed, "profile") {
		return true, h.finishProfileSetup(c)
	}
	return true, nil
}

func (h *Handler) sendAssistantSchedule(ctx context.Context, c tele.Context, state *dto.UserState, preview *assistant.SchedulePreview) error {
	var target *scheduleTarget
	var err error
	if preview.Target.Role == domain.RoleTeacher {
		target, err = h.teacherScheduleTarget(ctx, c, preview.Target.UniversityID, preview.Target.Name)
	} else {
		target, err = h.groupSearchTarget(ctx, c, state.Role, preview.Target)
	}
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	loc := h.universityLocation(ctx, target.UniversityID)
	days := make([]dto.DaySchedule, len(preview.Days))
	for i, day := range preview.Days {
		days[i] = dto.DaySchedule{Date: dateAtLocation(day.Date, loc), Lessons: day.Lessons}
	}
	from := days[0].Date
	if len(days) == 1 {
		if target.TeacherName != "" {
			return h.sendSingleDayForTarget(ctx, c, days[0], target)
		}
		return h.sendGroupPreview(ctx, c, state, target, days, from)
	}
	menu := scheduleWeekNavigationForTarget(from, target, false, len(days))
	return h.sendScheduleView(ctx, c, days, target, from, len(days), menu, scheduletext.PeriodHTML(from, len(days), localization.Telegram(c)))
}
