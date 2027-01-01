package handlers

import (
	"fmt"
	"log/slog"
	"strings"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/application/catalog"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (h *Handler) HandleSearchTypeSelect(c tgbotapi.Context) error {
	userID := c.Sender().ID

	args := callbackArguments(c)
	if len(args) < 2 {
		return c.Respond(&tgbotapi.CallbackResponse{Text: localization.Telegram(c).Text("Некорректный запрос")})
	}
	searchType := dto.SearchType(args[0])

	state := h.StateManager.Get(userID)
	if !validFlow(state, "choosing_search_type", args[1]) {
		return respondStaleCallback(c)
	}

	var prompt string
	switch searchType {
	case dto.SearchTypeGroup:
		state.TeacherSearchOrigin = ""
		prompt = groupInputPrompt(state.UniversityID, localization.Telegram(c))
	case dto.SearchTypeTeacher:
		prompt = teacherSearchPrompt(localization.Telegram(c))
		state.TeacherSearchOrigin = "search"
	case dto.SearchTypeRoom:
		state.TeacherSearchOrigin = ""
		prompt = localization.Telegram(c).Text("Введите аудиторию (пример: А206):")
	case dto.SearchTypeDiscipline:
		state.TeacherSearchOrigin = ""
		prompt = localization.Telegram(c).Text("Введите дисциплину (пример: Большие данные):")
	default:
		return respondStaleCallback(c)
	}
	state.Step = "awaiting_search_query"
	state.SearchType = searchType
	state.FlowNonce = newFlowNonce()
	h.StateManager.Set(userID, state)
	_ = c.Respond()
	return editOrSend(c, prompt, keyboards.CancelButton(state.FlowNonce))
}

func (h *Handler) HandleTextInput(c tgbotapi.Context) error {
	if isGroupChat(c) {
		return nil
	}

	userID := c.Sender().ID
	state := h.StateManager.Get(userID)
	input := strings.TrimSpace(c.Text())
	if h.AI != nil && (state == nil || state.Step == "done" || state.Step == "choosing_role") && (h.AI.Parser != nil || isAssistantControl(localization.Telegram(c).AssistantInput(input))) {
		if sent, err := h.assistantMessage(c, assistant.Input{Text: input}); sent {
			return err
		}
	}
	if state == nil || state.Step == "done" {
		handled, err := h.handleQuickTextInput(c, input, state)
		if handled {
			return err
		}
	}
	if state == nil {
		return c.Send(localization.Telegram(c).Text("Неизвестная команда.\n\nСписок команд: /help"))
	}

	switch state.Step {
	case "daily_time":
		return h.saveDaily(c, state, input)
	case "awaiting_own_teacher":
		ctx, cancel := reqCtx(c)
		defer cancel()
		return h.beginTeacherSearch(ctx, c, state, input, "profile")

	case "awaiting_hotline_submission":
		return h.HandleHotlineSubmission(c, input)

	case "awaiting_query":
		if input == "" {
			return c.Send(qualifiedGroupPrompt(localization.Telegram(c)), groupInputBack(state))
		}

		ctx, cancel := reqCtx(c)
		defer cancel()

		universities, err := h.UniversityService.GetAll(ctx)
		if err != nil {
			return c.Send(localization.Telegram(c).Text("Не удалось загрузить вузы. Попробуйте позже."), groupInputBack(state))
		}
		university, query, err := resolveGroupInput(input, state.UniversityID, state.GroupChangeDestination == "subscriptions", universities)
		if err != nil {
			return c.Send(err.Error(), groupInputBack(state))
		}
		group, groups, err := catalog.LookupGroup(ctx, h.GroupService, university.ID, query)
		if err != nil {
			slog.Error("find group failed", "err", err)
			return c.Send(localization.Telegram(c).Text("Не удалось выполнить поиск. Попробуйте позже."), groupInputBack(state))
		}
		if group == nil {
			return c.Send(qualifiedGroupSuggestionsText(university.Name, groups, localization.Telegram(c)), groupInputBack(state))
		}

		state.GroupID = group.ID
		state.Query = group.Name
		state.UniversityID = university.ID
		state.University = university.Name

		if state.SetSelectedGroupDefault {
			state.Step = "confirming_primary_group"
			state.FlowNonce = newFlowNonce()
			state.GroupActive = group.IsActive
			h.StateManager.Set(userID, state)
			menu := &tgbotapi.ReplyMarkup{}
			menu.Inline(menu.Row(menu.Data(localization.Telegram(c).Text("Подтвердить основную группу"), "confirm_primary_group", "save", state.FlowNonce)), menu.Row(menu.Data(localization.Telegram(c).Text("Выбрать другую"), "confirm_primary_group", "back", state.FlowNonce)))
			return c.Send(fmt.Sprintf(localization.Telegram(c).Text("Основная группа: %s · %s\n\nПодтвердите выбор. Напоминания можно настроить отдельно после просмотра расписания."), state.University, state.Query), menu)
		}
		if saveErr := h.SubscriptionService.Subscribe(ctx, fmt.Sprint(userID), state.GroupID, "group"); saveErr != nil {
			slog.Error("subscribe failed", "user", userID, "group", state.GroupID, "err", saveErr)
			return c.Send(localization.Telegram(c).Text("Не удалось сохранить подписку. Попробуйте ещё раз позже."), groupInputBack(state))
		}
		if state.GroupChangeDestination == "subscriptions" {
			if _, _, err = h.restoreProfile(ctx, userID); err != nil {
				return c.Send(localization.Telegram(c).Text("Группа добавлена, но не удалось восстановить основную группу. Откройте /settings."))
			}
			return h.showSubscriptionSettingsPage(c, false, 0)
		}

		state.Step = "done"
		state.GroupActive = group.IsActive
		h.StateManager.Set(userID, state)

		text := fmt.Sprintf(
			localization.Telegram(c).Text("Настройка завершена.\nУниверситет: %s\nГруппа: %s\n\nТеперь выберите действие:"),
			state.University,
			group.Name,
		)
		return c.Send(text, h.mainMenu(c))

	case "awaiting_search_query":
		state.SearchQuery = input
		h.StateManager.Set(userID, state)
		return h.HandleSearchResult(c, state)

	case "choosing_teacher":
		ctx, cancel := reqCtx(c)
		defer cancel()
		return h.beginTeacherSearch(ctx, c, state, input, state.TeacherSearchOrigin)

	default:
		return c.Send(localization.Telegram(c).Text("Неизвестная команда.\n\nСписок команд: /help"))
	}
}

func groupInputPrompt(universityID string, languages ...localization.Language) string {
	return localization.First(languages).Text("Введите группу выбранного вуза, например 4/147 или 4 курс 147 группа. ") +
		localization.First(languages).Text("Можно указать другой вуз: ИГХТУ 4/147 или ИГЭУ 1-ЭЭ-В. Регистр не важен.")
}

func qualifiedGroupSuggestionsText(university string, groups []domain.Group, languages ...localization.Language) string {
	if len(groups) == 0 {
		return university + localization.First(languages).Text(": группа не найдена в актуальном расписании. Проверьте название и повторите запрос с аббревиатурой вуза.")
	}
	var result strings.Builder
	result.WriteString(localization.First(languages).Text("Точного совпадения нет. Отправьте один из вариантов целиком:\n"))
	for _, group := range groups {
		fmt.Fprintf(&result, "\n%s %s", university, group.Name)
	}
	return result.String()
}

func (h *Handler) HandleConfirmPrimaryGroup(c tgbotapi.Context) error {
	args := callbackArguments(c)
	current := h.StateManager.Get(c.Sender().ID)
	if len(args) != 2 || !validFlow(current, "confirming_primary_group", args[1]) {
		return respondStaleCallback(c)
	}
	_ = c.Respond()
	if args[0] == "back" {
		current.Step = "awaiting_query"
		current.FlowNonce = newFlowNonce()
		h.StateManager.Set(c.Sender().ID, current)
		return editOrSend(c, groupInputPrompt(current.UniversityID, localization.Telegram(c)), groupInputBack(current))
	}
	if args[0] != "save" {
		return respondStaleCallback(c)
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	group, err := h.GroupService.GetGroupByName(ctx, current.UniversityID, current.Query)
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось проверить группу. Попробуйте подтвердить выбор ещё раз."))
	}
	if group == nil || !group.IsActive || group.ID != current.GroupID {
		return c.Send(localization.Telegram(c).Text("Группа временно недоступна. Выберите другую группу или повторите /start позже."))
	}
	if err = h.SubscriptionService.SubscribeAndSetDefault(ctx, fmt.Sprint(c.Sender().ID), group.ID); err != nil {
		slog.Error("save primary group failed", "group", group.ID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось сохранить группу. Попробуйте подтвердить выбор ещё раз."))
	}
	if h.ProfileService != nil {
		return h.finishProfileSetup(c)
	}
	current.Step = "done"
	current.FlowNonce = ""
	current.GroupActive = true
	h.StateManager.Set(c.Sender().ID, current)
	if err = h.HandleToday(c); err != nil {
		return err
	}
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data(localization.Telegram(c).Text("Настроить напоминания"), "show_reminder_settings", "0")), menu.Row(menu.Data(localization.Telegram(c).Text("Главное меню"), "open_main_menu")))
	return c.Send(localization.Telegram(c).Text("Основная группа сохранена. Личные напоминания включаются только в настройках по вашему выбору."), menu)
}
