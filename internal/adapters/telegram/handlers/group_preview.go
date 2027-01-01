package handlers

import (
	"context"
	"fmt"
	"html"
	"log/slog"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/application/catalog"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (h *Handler) showGroupSearch(ctx context.Context, c tele.Context, state *dto.UserState, input string, day *dialogue.DayQuery) error {
	back := h.mainMenu(c)
	if day == nil {
		back = keyboards.CancelButton(state.FlowNonce)
	}
	universities, err := h.UniversityService.GetAll(ctx)
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось загрузить вузы."), back)
	}
	university, query, err := resolveGroupInput(input, state.UniversityID, false, universities)
	if err != nil {
		return c.Send(err.Error(), back)
	}
	group, groups, err := catalog.LookupGroup(ctx, h.GroupService, university.ID, query)
	if err != nil {
		slog.Error("find group failed", "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось выполнить поиск. Попробуйте позже."), back)
	}
	if group == nil {
		return c.Send(qualifiedGroupSuggestionsText(university.Name, groups, localization.Telegram(c)), back)
	}
	target, err := h.groupSearchTarget(ctx, c, state.Role, domain.PersonalTarget{
		ID: group.ID, Name: group.Name, UniversityID: university.ID, UniversityName: university.Name,
	})
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось загрузить настройки расписания."), back)
	}
	state.Step = "done"
	state.FlowNonce = ""
	state.GroupPreview = dto.GroupPreview{}
	if day == nil {
		h.StateManager.Set(c.Sender().ID, state)
		return h.sendTargetWeek(ctx, c, target, h.targetNow(ctx, target), 7)
	}
	now := h.targetNow(ctx, target)
	date := dateAtLocation(now, now.Location()).AddDate(0, 0, day.Offset)
	if day.Question.Specific() {
		h.StateManager.Set(c.Sender().ID, state)
		return h.sendQuestion(ctx, c, target, date, day.Question, state.LastDay)
	}
	days, err := h.getScheduleForTarget(ctx, target, date, date)
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	if len(days) == 0 {
		days = []dto.DaySchedule{{Date: date}}
	}
	if err := h.sendGroupPreview(ctx, c, state, target, days, date); err != nil {
		return err
	}
	h.rememberAnswer(c, target, dialogue.Answer{Date: date}, dialogue.Question{}, state.LastDay)
	return nil
}

func (h *Handler) groupSearchTarget(ctx context.Context, c tele.Context, role domain.UserRole, group domain.PersonalTarget) (*scheduleTarget, error) {
	target := &scheduleTarget{
		UserID: fmt.Sprint(c.Sender().ID), GroupID: group.ID, GroupName: group.Name,
		UniversityID: group.UniversityID, University: group.UniversityName, Public: true,
	}
	if role == domain.RoleStudent {
		subscriptions, err := h.SubscriptionService.GetGroupSubscriptions(ctx, target.UserID)
		if err != nil {
			return nil, err
		}
		for _, sub := range subscriptions {
			if sub.GroupID == group.ID {
				target.ViewFormat, target.Subgroup, target.Public = sub.ScheduleViewFormat, sub.Subgroup, false
				return target, nil
			}
		}
	}
	view, err := h.publicScheduleView(ctx, target.UserID)
	target.ViewFormat = view
	return target, err
}

func (h *Handler) sendGroupPreview(ctx context.Context, c tele.Context, state *dto.UserState, target *scheduleTarget, days []dto.DaySchedule, date time.Time) error {
	state.FlowNonce = ""
	state.GroupPreview = dto.GroupPreview{}
	menu := scheduleDayNavigationForTarget(date, target, false)
	if state.Role == domain.RoleStudent && state.GroupID != target.GroupID {
		state.GroupPreview = dto.GroupPreview{GroupID: target.GroupID, UniversityID: target.UniversityID, Name: target.GroupName, CanSubscribe: target.Public}
		state.FlowNonce = newFlowNonce()
		row := menu.Row()
		if target.Public {
			row = append(row, menu.Data(localization.Telegram(c).Text("Подписаться"), "quick_group", "subscribe", state.FlowNonce))
		}
		row = append(row, menu.Data(localization.Telegram(c).Text("Сделать основной"), "quick_group", "primary", state.FlowNonce))
		menu.Inline(row, menu.Row(
			menu.Data(localization.Telegram(c).Text("Подробнее"), "schedule_date", date.Format(time.DateOnly), target.navigationReference()),
			menu.Data(localization.Telegram(c).Text("Главное меню"), "open_main_menu"),
		))
	}
	h.StateManager.Set(c.Sender().ID, state)
	header := "<b>" + html.EscapeString(target.University+" · "+target.GroupName) + "</b>"
	return h.sendScheduleView(ctx, c, days, target, date, 1, menu, header)
}

func (h *Handler) rememberAnswer(c tele.Context, target *scheduleTarget, answer dialogue.Answer, question dialogue.Question, previous dialogue.DayMemory) {
	if h.Assistant == nil || isGroupChat(c) {
		return
	}
	id := c.Sender().ID
	state := h.StateManager.Get(id)
	if state == nil || state.Step != "done" || state.UniversityID != target.UniversityID {
		return
	}
	group := ""
	if target.GroupID != "" && target.GroupID != state.GroupID {
		group = target.GroupName
	} else if target.TeacherName != state.TeacherName {
		return
	}
	now := time.Now().In(answer.Date.Location())
	state.LastDay = previous.Continue(answer, group, question, now).Observe(c.Text(), now)
	h.StateManager.Set(id, state)
}

func (h *Handler) HandleQuickGroup(c tele.Context) error {
	id := c.Sender().ID
	state := h.StateManager.Get(id)
	args := callbackArguments(c)
	if len(args) != 2 || !validFlow(state, "done", args[1]) || state.Role != domain.RoleStudent || state.GroupPreview.GroupID == "" {
		return respondStaleCallback(c)
	}
	preview := state.GroupPreview
	action := args[0]
	if preview.Confirming {
		if action != "save" && action != "cancel" {
			return respondStaleCallback(c)
		}
	} else if action != "primary" && !(action == "subscribe" && preview.CanSubscribe) {
		return respondStaleCallback(c)
	}
	_ = c.Respond()
	state.GroupPreview = dto.GroupPreview{}
	state.FlowNonce = ""
	h.StateManager.Set(id, state)
	if action == "cancel" {
		return editOrSend(c, localization.Telegram(c).Text("Основная группа осталась прежней."), h.mainMenu(c))
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	current, err := h.readyState(ctx, id)
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось проверить профиль. Повторите поиск позже."))
	}
	if current == nil || current.Role != domain.RoleStudent || current.GroupID != state.GroupID {
		return c.Send(localization.Telegram(c).Text("Профиль изменился. Откройте расписание группы ещё раз."))
	}
	group, err := h.GroupService.GetGroupByName(ctx, preview.UniversityID, preview.Name)
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось проверить группу. Повторите поиск позже."))
	}
	if group == nil || !group.IsActive || group.ID != preview.GroupID || group.UniversityID != preview.UniversityID {
		return c.Send(localization.Telegram(c).Text("Группа больше недоступна. Повторите поиск."))
	}
	university, err := h.UniversityService.GetByID(ctx, group.UniversityID)
	if err != nil || university == nil || !university.IsActive {
		return c.Send(localization.Telegram(c).Text("Вуз сейчас недоступен. Повторите поиск позже."))
	}
	name := university.Name + " · " + group.Name
	switch action {
	case "primary":
		preview.Confirming = true
		current.GroupPreview = preview
		current.FlowNonce = newFlowNonce()
		h.StateManager.Set(id, current)
		menu := &tele.ReplyMarkup{}
		menu.Inline(menu.Row(menu.Data(localization.Telegram(c).Text("Подтвердить"), "quick_group", "save", current.FlowNonce), menu.Data(localization.Telegram(c).Text("Отмена"), "quick_group", "cancel", current.FlowNonce)))
		return c.Send(fmt.Sprintf(localization.Telegram(c).Text("Сменить основную группу?\nСейчас — %s · %s\nПосле смены — %s"), current.University, current.Query, name), menu)
	case "subscribe":
		if err = h.SubscriptionService.Subscribe(ctx, fmt.Sprint(id), group.ID, "group"); err != nil {
			return c.Send(localization.Telegram(c).Text("Не удалось оформить подписку. Повторите поиск позже."))
		}
		return c.Send(localization.Telegram(c).Text("Подписка добавлена. ")+name, h.mainMenu(c))
	case "save":
		if err = h.SubscriptionService.SubscribeAndSetDefault(ctx, fmt.Sprint(id), group.ID); err != nil {
			return c.Send(localization.Telegram(c).Text("Не удалось сменить основную группу. Повторите поиск позже."))
		}
		if _, _, err = h.restoreProfile(ctx, id); err != nil {
			return c.Send(localization.Telegram(c).Text("Группа сохранена. Откройте /start для обновления профиля."))
		}
		return editOrSend(c, localization.Telegram(c).Text("Основная группа изменена. ")+name, h.mainMenu(c))
	}
	return respondStaleCallback(c)
}
