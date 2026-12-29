package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	botpkg "github.com/SchedulerTeam/Scheduler/internal/adapters/telegram"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
)

func newTelegramHTTPClient(limiter *telegramlimit.Limiter) *http.Client {
	return &http.Client{
		Timeout:   25 * time.Second,
		Transport: telegramlimit.NewTransport(http.DefaultTransport, limiter),
	}
}

func telegramErrorHandler(limiter *telegramlimit.Limiter, guards ...tgbotapi.MiddlewareFunc) func(error, tgbotapi.Context) {
	return func(err error, ctx tgbotapi.Context) {
		limiter.Observe(err)
		handler := func(current tgbotapi.Context) error {
			botpkg.HandleError(err, current, limiter)
			return nil
		}
		for i := len(guards) - 1; i >= 0; i-- {
			handler = guards[i](handler)
		}
		if guardErr := handler(ctx); guardErr != nil {
			slog.Error("telegram error response suppressed", "err", guardErr)
		}
	}
}

func requireTelegram(parent context.Context, scope messenger.Scope) tgbotapi.MiddlewareFunc {
	return func(next tgbotapi.HandlerFunc) tgbotapi.HandlerFunc {
		return func(current tgbotapi.Context) error {
			ctx, cancel := context.WithTimeout(parent, 3*time.Second)
			enabled, err := scope.Enabled(ctx)
			cancel()
			if err != nil || !enabled {
				return err
			}
			return next(current)
		}
	}
}
