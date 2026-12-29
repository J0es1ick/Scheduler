package handlers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/scheduleid"
)

type scheduleTarget struct {
	UserID       string
	GroupID      string
	GroupName    string
	TeacherName  string
	UniversityID string
	University   string
	ViewFormat   domain.ScheduleViewFormat
	Subgroup     int
	Public       bool
}

func (target *scheduleTarget) navigationReference() string {
	if target.TeacherName != "" {
		return scheduleid.TeacherToken(target.UniversityID, target.TeacherName)
	}
	reference := scheduleid.GroupToken(target.GroupID)
	if target.Public {
		return "p" + reference
	}
	return reference
}

func (target *scheduleTarget) showGroupNames() bool {
	return target.TeacherName != ""
}

func (target *scheduleTarget) displayName(languages ...localization.Language) string {
	if target.TeacherName != "" {
		return localization.First(languages).Text("Преподаватель: ") + target.TeacherName
	}
	return target.GroupName
}

func isGroupChat(c tele.Context) bool {
	chat := c.Chat()
	return chat != nil &&
		(chat.Type == tele.ChatGroup || chat.Type == tele.ChatSuperGroup)
}

func (h *Handler) PrivateOnly(next tele.HandlerFunc) tele.HandlerFunc {
	return func(c tele.Context) error {
		if isGroupChat(c) {
			return c.Send(
				"Эта команда работает только в личном чате с ботом. " +
					"Команды группового чата: /help",
			)
		}
		return next(c)
	}
}

func (h *Handler) HandleChatSettings(c tele.Context) error {
	return h.showChatSettings(c, c.Callback() != nil)
}

func (h *Handler) showChatSettings(c tele.Context, edit bool) error {
	if !isGroupChat(c) {
		return c.Send(localization.Telegram(c).Text("Эта команда предназначена для групповых чатов."))
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	profile, err := h.ChatProfileService.Get(ctx, strconv.FormatInt(c.Chat().ID, 10))
	if err != nil {
		slog.Error("load chat schedule profile failed", "chat_id", c.Chat().ID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось загрузить настройки этого чата."))
	}
	isAdmin, adminErr := chatAdministrator(c)
	if adminErr != nil {
		slog.Debug("check chat administrator for settings panel failed", "chat_id", c.Chat().ID, "err", adminErr)
	}
	if profile == nil {
		text := localization.Telegram(c).Text("Группа расписания для этого чата ещё не выбрана.\n\n") + h.chatGroupSetupHint(ctx)
		if edit {
			return editOrSend(c, text, keyboards.EmptyChatSettings(isAdmin))
		}
		return c.Send(text, keyboards.EmptyChatSettings(isAdmin))
	}
	text := fmt.Sprintf(
		localization.Telegram(c).Text("Расписание группового чата\n\nВуз: %s\nГруппа: %s\nФормат: %s\n\n")+
			localization.Telegram(c).Text("Доступны /today, /tomorrow, /week, /twoweeks и /date."),
		profile.UniversityName,
		profile.GroupName,
		chatViewLabel(profile.ViewFormat, localization.Telegram(c)),
	)
	if profile.Unavailable {
		text += localization.Telegram(c).Text("\n\nГруппа временно недоступна. Привязка сохранена; её можно изменить или удалить.")
	}
	if edit {
		return editOrSend(c, text, keyboards.ChatSettings(profile.GroupName, isAdmin, profile.ViewFormat))
	}
	return c.Send(text, keyboards.ChatSettings(profile.GroupName, isAdmin, profile.ViewFormat))
}

func (h *Handler) HandleChatChangeGroup(c tele.Context) error {
	if !isGroupChat(c) {
		return respondStaleCallback(c)
	}
	isAdmin, err := chatAdministrator(c)
	if err != nil || !isAdmin {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Изменять группу может только администратор чата"), ShowAlert: true})
	}
	_ = c.Respond()
	ctx, cancel := reqCtx(c)
	defer cancel()
	return editOrSend(c, h.chatGroupSetupHint(ctx), keyboards.BackButton("open_schedule_group"))
}

func (h *Handler) HandleRequestUnsetChatGroup(c tele.Context) error {
	if !isGroupChat(c) {
		return respondStaleCallback(c)
	}
	isAdmin, err := chatAdministrator(c)
	if err != nil || !isAdmin {
		if c.Callback() == nil {
			return c.Send(localization.Telegram(c).Text("Удалить привязку может только администратор чата."))
		}
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Удалить привязку может только администратор чата"), ShowAlert: true})
	}
	state := h.StateManager.Get(c.Sender().ID)
	if state == nil {
		state = &dto.UserState{Step: "done"}
	}
	state.PendingChatUnlinkToken = newFlowNonce()
	state.PendingChatUnlinkChatID = strconv.FormatInt(c.Chat().ID, 10)
	state.PendingChatUnlinkExpiresAt = time.Now().Add(10 * time.Minute)
	h.StateManager.Set(c.Sender().ID, state)
	if c.Callback() == nil {
		return c.Send(localization.Telegram(c).Text("Удалить привязку расписания к этому чату?"), keyboards.UnsetChatConfirmation(state.PendingChatUnlinkToken))
	}
	_ = c.Respond()
	return editOrSend(
		c,
		localization.Telegram(c).Text("Удалить привязку расписания к этому чату?"),
		keyboards.UnsetChatConfirmation(state.PendingChatUnlinkToken),
	)
}

func (h *Handler) HandleConfirmUnsetChatGroup(c tele.Context) error {
	if !isGroupChat(c) {
		return respondStaleCallback(c)
	}
	isAdmin, err := chatAdministrator(c)
	if err != nil || !isAdmin {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Недостаточно прав"), ShowAlert: true})
	}
	token, ok := callbackArgument(c)
	state := h.StateManager.Get(c.Sender().ID)
	chatID := strconv.FormatInt(c.Chat().ID, 10)
	if !ok || !consumeChatUnlinkIntent(state, token, chatID, time.Now()) {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Подтверждение устарело"), ShowAlert: true})
	}
	h.StateManager.Set(c.Sender().ID, state)
	_ = c.Respond()
	ctx, cancel := reqCtx(c)
	defer cancel()
	err = h.ChatProfileService.Delete(ctx, chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return editOrSend(c, localization.Telegram(c).Text("Привязка уже удалена."), keyboards.EmptyChatSettings(true))
	}
	if err != nil {
		slog.Error("delete chat schedule profile failed", "chat_id", c.Chat().ID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось удалить настройку чата."))
	}
	return editOrSend(c, localization.Telegram(c).Text("Привязка расписания удалена."), keyboards.EmptyChatSettings(true))
}

func (h *Handler) HandleCancelUnsetChatGroup(c tele.Context) error {
	if !isGroupChat(c) {
		return respondStaleCallback(c)
	}
	token, ok := callbackArgument(c)
	state := h.StateManager.Get(c.Sender().ID)
	if !ok || !consumeChatUnlinkIntent(
		state,
		token,
		strconv.FormatInt(c.Chat().ID, 10),
		time.Now(),
	) {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Подтверждение уже недействительно")})
	}
	h.StateManager.Set(c.Sender().ID, state)
	_ = c.Respond()
	return h.HandleChatSettings(c)
}

func consumeChatUnlinkIntent(state *dto.UserState, token, chatID string, now time.Time) bool {
	if state == nil || token == "" || state.PendingChatUnlinkToken != token ||
		state.PendingChatUnlinkChatID != chatID || !state.PendingChatUnlinkExpiresAt.After(now) {
		return false
	}
	state.PendingChatUnlinkToken = ""
	state.PendingChatUnlinkChatID = ""
	state.PendingChatUnlinkExpiresAt = time.Time{}
	return true
}

func (h *Handler) HandleSetChatGroup(c tele.Context) error {
	if !isGroupChat(c) {
		return c.Send(localization.Telegram(c).Text("Настроить расписание группового чата можно только внутри него."))
	}
	isAdmin, err := chatAdministrator(c)
	if err != nil {
		slog.Error("check Telegram chat administrator failed", "chat_id", c.Chat().ID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось проверить права администратора чата. Попробуйте позже."))
	}
	if !isAdmin {
		return c.Send(localization.Telegram(c).Text("Изменять группу расписания может только администратор этого чата."))
	}

	universityID, groupName, ok := chatGroupArguments(c.Args())
	if !ok {
		ctx, cancel := reqCtx(c)
		defer cancel()
		return c.Send(h.chatGroupSetupHint(ctx))
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	if universityID != "" {
		university, loadErr := h.UniversityService.GetByID(ctx, universityID)
		if loadErr != nil {
			return c.Send(localization.Telegram(c).Text("Не удалось проверить вуз. Попробуйте позже."))
		}
		if university == nil || !university.IsActive {
			return c.Send(localization.Telegram(c).Text("Такого активного вуза нет.\n\n") + h.chatGroupSetupHint(ctx))
		}
	}
	groups, err := h.GroupService.FindActiveByName(ctx, universityID, groupName)
	if err != nil {
		slog.Error(
			"find group for chat failed",
			"university_id", universityID,
			"group_name", groupName,
			"err", err,
		)
		return c.Send(localization.Telegram(c).Text("Не удалось найти группу. Попробуйте позже."))
	}
	if len(groups) == 0 {
		return c.Send(localization.Telegram(c).Text("Группа не найдена в актуальном расписании. Проверьте вуз и написание."))
	}
	if groups[0].Suggested {
		var names []string
		for _, group := range groups {
			names = append(names, group.Name)
		}
		return c.Send(localization.Telegram(c).Text("Возможно, вы имели в виду: ") + strings.Join(names, ", ") + localization.Telegram(c).Text(". Повторите /set_chat_group с точным названием; настройка чата не изменена."))
	}
	if len(groups) > 1 {
		return c.Send(
			localization.Telegram(c).Text("Найдено несколько похожих групп. Укажите полное название и ID вуза.\n\n") + h.chatGroupSetupHint(ctx),
		)
	}
	group := groups[0]
	university, err := h.UniversityService.GetByID(ctx, group.UniversityID)
	if err != nil || university == nil {
		return c.Send(localization.Telegram(c).Text("Не удалось загрузить сведения о вузе."))
	}
	if !university.IsActive {
		return c.Send(localization.Telegram(c).Text("Вуз этой группы временно недоступен. Выберите другой источник расписания."))
	}
	if err = h.ChatProfileService.Set(
		ctx,
		strconv.FormatInt(c.Chat().ID, 10),
		c.Chat().Title,
		group.ID,
		strconv.FormatInt(c.Sender().ID, 10),
	); err != nil {
		slog.Error("save chat schedule profile failed", "chat_id", c.Chat().ID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось сохранить группу этого чата."))
	}
	return c.Send(fmt.Sprintf(
		localization.Telegram(c).Text("Расписание чата настроено.\n\nВуз: %s\nГруппа: %s\n\n")+
			localization.Telegram(c).Text("Теперь участники могут использовать /today, /tomorrow, /week и /date."),
		university.Name,
		group.Name,
	), keyboards.ChatSettings(group.Name, true, domain.ScheduleViewCompact))
}

func (h *Handler) HandleSetChatScheduleView(c tele.Context) error {
	if !isGroupChat(c) {
		return respondStaleCallback(c)
	}
	isAdmin, err := chatAdministrator(c)
	if err != nil || !isAdmin {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Изменять формат может только администратор чата"), ShowAlert: true})
	}
	value, ok := callbackArgument(c)
	if !ok {
		return respondStaleCallback(c)
	}
	format := domain.ScheduleViewFormat(value)
	if format != domain.ScheduleViewCompact && format != domain.ScheduleViewVisual {
		return respondStaleCallback(c)
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	if err = h.ChatProfileService.SetScheduleView(ctx, strconv.FormatInt(c.Chat().ID, 10), format); err != nil {
		slog.Error("set chat schedule view failed", "chat_id", c.Chat().ID, "err", err)
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Не удалось сохранить формат"), ShowAlert: true})
	}
	_ = c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Формат сохранён")})
	return h.HandleChatSettings(c)
}

func chatViewLabel(format domain.ScheduleViewFormat, languages ...localization.Language) string {
	if format == domain.ScheduleViewVisual {
		return localization.First(languages).Text("визуальная таблица")
	}
	return localization.First(languages).Text("компактный текст")
}

func (h *Handler) HandleUnsetChatGroup(c tele.Context) error {
	if !isGroupChat(c) {
		return c.Send(localization.Telegram(c).Text("Эта команда предназначена для групповых чатов."))
	}
	return h.HandleRequestUnsetChatGroup(c)
}

func (h *Handler) scheduleTarget(
	requestContext context.Context,
	telegramContext tele.Context,
) *scheduleTarget {
	if isGroupChat(telegramContext) {
		profile, err := h.ChatProfileService.Get(
			requestContext,
			strconv.FormatInt(telegramContext.Chat().ID, 10),
		)
		if err != nil {
			slog.Error(
				"load chat schedule target failed",
				"chat_id", telegramContext.Chat().ID,
				"err", err,
			)
			_ = telegramContext.Send(localization.Telegram(telegramContext).Text("Не удалось загрузить группу этого чата."))
			return nil
		}
		if profile == nil {
			_ = telegramContext.Send(
				localization.Telegram(telegramContext).Text("Для этого чата расписание ещё не настроено. ") +
					localization.Telegram(telegramContext).Text("Администратор может использовать /set_chat_group."),
			)
			return nil
		}
		if profile.Unavailable {
			_ = telegramContext.Send(localization.Telegram(telegramContext).Text("Группа ") + profile.GroupName + localization.Telegram(telegramContext).Text(" временно недоступна. Привязка чата сохранена; администратор может выбрать другую группу через /chat_settings."))
			return nil
		}
		return &scheduleTarget{
			GroupID:      profile.DefaultGroupID,
			GroupName:    profile.GroupName,
			UniversityID: profile.UniversityID,
			University:   profile.UniversityName,
			ViewFormat:   profile.ViewFormat,
		}
	}

	state, err := h.readyState(requestContext, telegramContext.Sender().ID)
	if err != nil {
		slog.Error(
			"restore schedule target failed",
			"user_id", telegramContext.Sender().ID,
			"err", err,
		)
		_ = telegramContext.Send(localization.Telegram(telegramContext).Text("Не удалось загрузить сохранённую группу. Попробуйте позже."))
		return nil
	}
	if state == nil {
		_ = telegramContext.Send(localization.Telegram(telegramContext).Text("Для начала работы используйте /start"))
		return nil
	}
	if !state.GroupActive {
		_ = telegramContext.Send(localization.Telegram(telegramContext).Text("Ваше расписание временно недоступно. Привязка сохранена; её можно заменить в настройках."))
		return nil
	}
	if state.Role == domain.RoleTeacher {
		user, loadErr := h.UserService.GetUser(requestContext, fmt.Sprint(telegramContext.Sender().ID))
		if loadErr != nil || user == nil {
			_ = telegramContext.Send(localization.Telegram(telegramContext).Text("Не удалось загрузить профиль."))
			return nil
		}
		return &scheduleTarget{UserID: fmt.Sprint(telegramContext.Sender().ID), TeacherName: state.TeacherName, GroupName: state.TeacherName, UniversityID: state.UniversityID, University: state.University, ViewFormat: user.TeacherScheduleView}
	}
	viewFormat := domain.ScheduleViewVisual
	subgroup := 0
	if subscriptions, loadErr := h.SubscriptionService.GetGroupSubscriptions(
		requestContext,
		fmt.Sprint(telegramContext.Sender().ID),
	); loadErr != nil {
		slog.Warn("load schedule view preference failed", "user_id", telegramContext.Sender().ID, "err", loadErr)
	} else {
		for _, subscription := range subscriptions {
			if subscription.GroupID == state.GroupID {
				viewFormat = subscription.ScheduleViewFormat
				subgroup = subscription.Subgroup
				break
			}
		}
	}
	return &scheduleTarget{
		UserID:       fmt.Sprint(telegramContext.Sender().ID),
		GroupID:      state.GroupID,
		GroupName:    state.Query,
		UniversityID: state.UniversityID,
		University:   state.University,
		ViewFormat:   viewFormat,
		Subgroup:     subgroup,
	}
}

func chatAdministrator(c tele.Context) (bool, error) {
	member, err := c.Bot().ChatMemberOf(c.Chat(), c.Sender())
	if err != nil {
		return false, err
	}
	return member.Role == tele.Creator || member.Role == tele.Administrator, nil
}

func chatGroupArguments(args []string) (string, string, bool) {
	if len(args) == 0 {
		return "", "", false
	}
	if len(args) == 1 {
		if universityID, groupName, found := strings.Cut(args[0], ":"); found {
			universityID = strings.ToLower(strings.TrimSpace(universityID))
			groupName = strings.TrimSpace(groupName)
			return universityID, groupName, universityID != "" && groupName != ""
		}
		groupName := strings.TrimSpace(args[0])
		return "", groupName, groupName != ""
	}
	universityID := strings.ToLower(strings.TrimSpace(args[0]))
	groupName := strings.TrimSpace(strings.Join(args[1:], " "))
	return universityID, groupName, universityID != "" && groupName != ""
}

func (h *Handler) chatGroupSetupHint(ctx context.Context) string {
	text := localization.From(ctx).Text("Администратор чата может выбрать расписание командой:\n/set_chat_group <ID вуза> <название группы>")
	universities, err := h.UniversityService.GetAll(ctx)
	if err != nil || len(universities) == 0 {
		return text
	}
	ids := make([]string, 0, len(universities))
	for _, university := range universities {
		if university.IsActive {
			ids = append(ids, university.ID)
		}
	}
	if len(ids) == 0 {
		return text
	}
	return text + localization.From(ctx).Text("\n\nДоступные ID вузов: ") + strings.Join(ids, ", ")
}
