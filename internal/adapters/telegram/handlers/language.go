package handlers

import (
	"context"
	"fmt"
	"strings"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/miniapp"
)

func (h *Handler) HandleLanguage(c tele.Context) error {
	value := ""
	if args := c.Args(); len(args) == 1 {
		value = strings.ToLower(args[0])
	}
	if cb := c.Callback(); cb != nil {
		if args := callbackArguments(c); len(args) == 1 {
			value = args[0]
		}
	}
	if value != "en" && value != "ru" {
		if c.Callback() != nil {
			_ = c.Respond()
		}
		menu := &tele.ReplyMarkup{}
		menu.Inline(menu.Row(menu.Data("Русский", "set_language", "ru"), menu.Data("English", "set_language", "en")))
		return c.Send("Язык интерфейса / Interface language", menu)
	}
	ctx, cancel := context.WithTimeout(context.Background(), handlerTimeout)
	defer cancel()
	id := fmt.Sprint(c.Sender().ID)
	user, err := h.UserService.RegisterOrGetUser(ctx, id, c.Sender().Username)
	if err != nil {
		return err
	}
	if err := h.Languages.SetLanguage(ctx, id, value); err != nil {
		return err
	}
	lang := localization.Language(value)
	if current, ok := c.(interface{ SetUILanguage(localization.Language) }); ok {
		current.SetUILanguage(lang)
	}
	if user != nil && h.AdminPublicURL != "" {
		menuCtx := localization.WithLanguage(ctx, value)
		if err := h.configureMiniAppMenu(menuCtx, c.Bot(), c.Sender(), user.IsAdmin); err == nil {
			_ = h.UserService.MarkTelegramMenuConfigured(menuCtx, id, miniapp.MenuFingerprint(h.AdminPublicURL, user.IsAdmin))
		}
	}
	if h.StateManager != nil {
		if state := h.StateManager.Get(c.Sender().ID); state != nil && state.Step == "choosing_role" {
			return h.HandleRole(c)
		}
	}
	if c.Callback() != nil {
		_ = c.Respond()
	}
	return c.Send(lang.Text("Язык изменён. Продолжить — /start"), lang.Markup(h.mainMenu(c)))
}
