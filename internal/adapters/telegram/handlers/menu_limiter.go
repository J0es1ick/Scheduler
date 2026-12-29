package handlers

import (
	"context"
	"strconv"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/miniapp"
)

func (h *Handler) configureMiniAppMenu(
	ctx context.Context,
	bot *tele.Bot,
	user *tele.User,
	isAdmin bool,
) error {
	if h.TelegramLimiter == nil {
		return miniapp.ConfigureMenu(bot, user, h.AdminPublicURL, isAdmin, localization.From(ctx))
	}
	recipient := strconv.FormatInt(user.ID, 10)
	if err := h.TelegramLimiter.Wait(ctx, recipient); err != nil {
		return err
	}
	err := miniapp.ConfigureMenu(bot, user, h.AdminPublicURL, isAdmin, localization.From(ctx))
	if _, limited := h.TelegramLimiter.Observe(err); !limited {
		return err
	}
	if err = h.TelegramLimiter.Wait(ctx, recipient); err != nil {
		return err
	}
	err = miniapp.ConfigureMenu(bot, user, h.AdminPublicURL, isAdmin, localization.From(ctx))
	h.TelegramLimiter.Observe(err)
	return err
}
