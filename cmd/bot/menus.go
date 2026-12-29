package main

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/miniapp"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/accounts"
)

func keepAdminMenusConfigured(
	ctx context.Context,
	bot *tgbotapi.Bot,
	users *accounts.UserRepository,
	publicURL string,
	limiter *telegramlimit.Limiter,
	scope messenger.Scope,
) {
	const syncInterval = 30 * time.Second
	if _, err := miniapp.EditorURL(publicURL); err != nil {
		slog.Warn("Mini App menu is disabled until ADMIN_PUBLIC_URL is a public HTTPS URL")
		return
	}
	firstSync := true
	for {
		enabled, err := scope.Enabled(ctx)
		if err != nil {
			slog.Warn("Telegram menu settings unavailable")
		} else if enabled && configureAdminMenus(ctx, bot, users, publicURL, limiter) {
			if firstSync {
				slog.Info("Mini App menu configured for administrators")
				firstSync = false
			}
		} else if enabled {
			slog.Warn("Telegram API is unavailable; Mini App menu configuration will be retried")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(syncInterval):
		}
	}
}

func configureAdminMenus(
	parent context.Context,
	bot *tgbotapi.Bot,
	users *accounts.UserRepository,
	publicURL string,
	limiter *telegramlimit.Limiter,
) bool {
	const pageSize = 200
	regularFingerprint := miniapp.MenuFingerprint(publicURL, false)
	adminFingerprint := miniapp.MenuFingerprint(publicURL, true)
	afterID := ""
	for {
		pageCtx, cancel := context.WithTimeout(parent, 5*time.Second)
		items, err := users.GetUsersPendingMenuSync(
			pageCtx, afterID, pageSize, adminFingerprint, regularFingerprint,
		)
		cancel()
		if err != nil {
			slog.Warn("load users page for Mini App menu failed", "after_user_id", afterID, "err", err)
			return false
		}
		for _, user := range items {
			telegramID, parseErr := strconv.ParseInt(user.ID, 10, 64)
			if parseErr != nil {
				continue
			}
			if err = limiter.Wait(parent, user.ID); err != nil {
				return false
			}
			configureErr := miniapp.ConfigureMenu(
				bot,
				&tgbotapi.User{ID: telegramID},
				publicURL,
				user.IsAdmin,
				localization.Language(user.Language),
			)
			if _, limited := limiter.Observe(configureErr); limited {
				if err = limiter.Wait(parent, user.ID); err != nil {
					return false
				}
				configureErr = miniapp.ConfigureMenu(
					bot,
					&tgbotapi.User{ID: telegramID},
					publicURL,
					user.IsAdmin,
					localization.Language(user.Language),
				)
				limiter.Observe(configureErr)
			}
			if configureErr != nil {
				if !permanentTelegramMenuError(configureErr) {
					slog.Warn("Mini App menu configuration temporarily failed", "user_id", user.ID, "err", configureErr)
					return false
				}
				slog.Debug("Mini App menu cannot be configured for user", "user_id", user.ID, "err", configureErr)
			}
			fingerprint := regularFingerprint
			if user.IsAdmin {
				fingerprint = adminFingerprint
			}
			markCtx, markCancel := context.WithTimeout(parent, 5*time.Second)
			markErr := users.MarkMenuConfigured(markCtx, user.ID, fingerprint)
			markCancel()
			if markErr != nil {
				slog.Warn("save Mini App menu state failed", "user_id", user.ID, "err", markErr)
				return false
			}
		}
		if len(items) < pageSize {
			return true
		}
		afterID = items[len(items)-1].ID
	}
}

func permanentTelegramMenuError(err error) bool {
	if err == nil {
		return false
	}
	var telegramError *tgbotapi.Error
	if errors.As(err, &telegramError) {
		return telegramError.Code == 400 || telegramError.Code == 403 || telegramError.Code == 404
	}
	message := err.Error()
	return strings.HasSuffix(message, "(400)") ||
		strings.HasSuffix(message, "(403)") ||
		strings.HasSuffix(message, "(404)")
}
