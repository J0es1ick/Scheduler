package handlers

import (
	"context"
	"fmt"
	"strings"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type serviceUpdatesService interface {
	SetServiceUpdates(context.Context, string, bool, string) (bool, error)
	MarkServiceUpdatesPrompt(context.Context, string) error
}

func (h *Handler) showUpdatesPrompt(c tele.Context, user *domain.User) error {
	if err := c.Send(domain.ServiceUpdatesPrompt, keyboards.ServiceUpdatesPrompt(user.ServiceUpdatesPromptKey)); err != nil {
		return err
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	return h.UpdatesService.MarkServiceUpdatesPrompt(ctx, user.ID)
}

func (h *Handler) HandleUpdates(c tele.Context) error {
	if c.Callback() != nil {
		_ = c.Respond()
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	user, err := h.UserService.GetUser(ctx, fmt.Sprint(c.Sender().ID))
	if err != nil || user == nil || h.UpdatesService == nil {
		return c.Send(localization.Telegram(c).Text("Сначала запустите бота: /start."))
	}
	value := strings.TrimSpace(strings.Join(c.Args(), " "))
	if c.Callback() != nil {
		args := callbackArguments(c)
		if len(args) == 1 {
			value = args[0]
		}
	}
	if value != "" {
		if value != "on" && value != "off" {
			return c.Send(localization.Telegram(c).Text("Используйте /updates on или /updates off."))
		}
		if _, err = h.UpdatesService.SetServiceUpdates(ctx, user.ID, value == "on", ""); err != nil {
			return c.Send(localization.Telegram(c).Text("Не удалось сохранить ответ. Попробуйте ещё раз."))
		}
		enabled := value == "on"
		user.ServiceUpdatesConsent = &enabled
	}
	status := localization.Telegram(c).Text("выключены")
	if user.ServiceUpdatesConsent != nil && *user.ServiceUpdatesConsent {
		status = localization.Telegram(c).Text("включены")
	}
	menu := &tele.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data(localization.Telegram(c).Text("Включить"), "updates_settings", "on"), menu.Data(localization.Telegram(c).Text("Выключить"), "updates_settings", "off")), menu.Row(menu.Data(localization.Telegram(c).Text("Главное меню"), "open_main_menu")))
	return c.Send(localization.Telegram(c).Text("Сообщения об обновлениях сервиса: ")+status+localization.Telegram(c).Text(".\nЭто авторские сообщения о новых возможностях и изменениях бота. Настройки расписания от них не зависят. Важные объявления о техработах и запуске сервиса могут приходить независимо от этой настройки."), menu)
}

func (h *Handler) HandleUpdatesChoice(c tele.Context) error {
	args := callbackArguments(c)
	if len(args) != 2 || (args[0] != "on" && args[0] != "off") || h.UpdatesService == nil {
		return respondStaleCallback(c)
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	user, err := h.UserService.GetUser(ctx, fmt.Sprint(c.Sender().ID))
	if err != nil || user == nil {
		return respondStaleCallback(c)
	}
	changed, err := h.UpdatesService.SetServiceUpdates(ctx, user.ID, args[0] == "on", args[1])
	if err != nil {
		return c.Send(localization.Telegram(c).Text("Не удалось сохранить ответ. Попробуйте ещё раз."))
	}
	if !changed {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Ответ уже сохранён. Изменить его можно в /updates.")})
	}
	_ = c.Respond()
	text := localization.Telegram(c).Text("Рассылка обновлений выключена. Изменить решение можно в /updates.")
	if args[0] == "on" {
		text = localization.Telegram(c).Text("Буду присылать сообщения об обновлениях сервиса. Отключить их можно в /updates.")
	}
	if err = c.Send(text); err != nil {
		return err
	}
	if !user.ServiceUpdatesBackfill && user.DailySetup == "done" && (user.DefaultGroupID != "" || user.TeacherID != "") {
		return h.finishProfileSetup(c)
	}
	return nil
}
