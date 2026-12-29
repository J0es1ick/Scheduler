package handlers

import (
	"fmt"
	"log/slog"

	telegram "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/miniapp"
)

func (h *Handler) HandleAdmin(c telegram.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()

	userID := fmt.Sprint(c.Sender().ID)
	isAdmin, err := h.UserService.IsAdmin(ctx, userID)
	if err != nil {
		slog.Error("admin role check failed", "user_id", userID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось проверить права доступа. Попробуйте позже."))
	}
	if !isAdmin {
		return c.Send(localization.Telegram(c).Text("Эта команда доступна только администраторам."))
	}
	miniAppURL, err := miniapp.EditorURL(h.AdminPublicURL)
	if err != nil {
		slog.Warn("mini app URL is not configured", "err", err)
		return c.Send(localization.Telegram(c).Text("Mini App пока не опубликован. Проверьте ADMIN_PUBLIC_URL."))
	}
	if err = h.configureMiniAppMenu(ctx, c.Bot(), c.Sender(), true); err != nil {
		slog.Warn("admin menu button configuration failed", "user_id", userID, "err", err)
	} else if err = h.UserService.MarkTelegramMenuConfigured(
		ctx, userID, miniapp.MenuFingerprint(h.AdminPublicURL, true),
	); err != nil {
		slog.Warn("save admin menu button state failed", "user_id", userID, "err", err)
	}

	menu := &telegram.ReplyMarkup{}
	button := menu.WebApp(localization.Telegram(c).Text("Открыть редактор"), &telegram.WebApp{URL: miniAppURL})
	menu.Inline(menu.Row(button))
	return c.Send(localization.Telegram(c).Text("Админ-панель Scheduler\nМетрики сервиса: /metrics"), menu)
}
