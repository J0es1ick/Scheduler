package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (w *NotificationWorker) recordBotOutboxFailure(
	ctx context.Context,
	item domain.BotOutboxDelivery,
	deliveryErr error,
) error {
	if retryAfter, limited := telegramlimit.FloodRetryAfter(deliveryErr); limited {
		markErr := w.repository.MarkBotOutboxRateLimited(
			ctx, item.ID, item.ClaimToken, retryAfter, deliveryErr,
		)
		if markErr != nil {
			slog.Error("notification worker: record bot outbox rate limit failed", "delivery_id", item.ID, "err", markErr)
			return markErr
		}
		slog.Warn("bot outbox delivery rate limited",
			"delivery_id", item.ID,
			"kind", item.Kind,
			"retry_after", retryAfter,
		)
		return nil
	}
	retryAfter, permanent := telegramRetryPolicy(deliveryErr, item.Attempts)
	var markErr error
	if permanent {
		markErr = w.repository.MarkBotOutboxPermanentFailure(ctx, item.ID, item.ClaimToken, deliveryErr)
	} else {
		markErr = w.repository.MarkBotOutboxFailed(ctx, item.ID, item.ClaimToken, item.Attempts, retryAfter, deliveryErr)
	}
	if markErr != nil {
		slog.Error("notification worker: record bot outbox failure failed", "delivery_id", item.ID, "err", markErr)
		return markErr
	}
	slog.Warn("bot outbox delivery failed",
		"delivery_id", item.ID,
		"kind", item.Kind,
		"attempt", item.Attempts,
		"permanent", permanent,
		"retry_after", retryAfter,
		"err", deliveryErr,
	)
	return nil
}

func (w *NotificationWorker) recordFailure(ctx context.Context, item domain.NotificationDelivery, deliveryErr error) error {
	if retryAfter, limited := telegramlimit.FloodRetryAfter(deliveryErr); limited {
		markErr := w.repository.MarkRateLimited(
			ctx, item.ID, item.ClaimToken, retryAfter, deliveryErr,
		)
		if markErr != nil {
			slog.Error("notification worker: record rate limit failed", "delivery_id", item.ID, "err", markErr)
			return markErr
		}
		slog.Warn("notification delivery rate limited",
			"delivery_id", item.ID,
			"retry_after", retryAfter,
		)
		return nil
	}
	retryAfter, permanent := telegramRetryPolicy(deliveryErr, item.Attempts)
	var markErr error
	if permanent {
		markErr = w.repository.MarkPermanentFailure(ctx, item.ID, item.ClaimToken, deliveryErr)
	} else {
		markErr = w.repository.MarkFailed(ctx, item.ID, item.ClaimToken, item.Attempts, retryAfter, deliveryErr)
	}
	if markErr != nil {
		slog.Error("notification worker: record failure failed", "delivery_id", item.ID, "err", markErr)
		return markErr
	}
	slog.Warn("notification delivery failed",
		"delivery_id", item.ID,
		"attempt", item.Attempts,
		"permanent", permanent,
		"retry_after", retryAfter,
		"err", deliveryErr,
	)
	return nil
}

func notificationRetryDelay(attempt int) time.Duration {
	delay, _ := telegramRetryPolicy(nil, attempt)
	return delay
}

func telegramRetryPolicy(deliveryErr error, attempt int) (time.Duration, bool) {
	if retryAfter, limited := telegramlimit.FloodRetryAfter(deliveryErr); limited {
		return retryAfter, false
	}
	var apiErr *tele.Error
	if errors.As(deliveryErr, &apiErr) &&
		(apiErr.Code == 400 || apiErr.Code == 401 || apiErr.Code == 403 || apiErr.Code == 404) {
		return 0, true
	}
	switch attempt {
	case 1:
		return time.Minute, false
	case 2:
		return 5 * time.Minute, false
	case 3:
		return 30 * time.Minute, false
	default:
		return 2 * time.Hour, false
	}
}

func (w *NotificationWorker) waitForTelegram(ctx context.Context, recipient string) error {
	if w.backgroundLimiter != nil {
		if err := w.backgroundLimiter.WaitGlobal(ctx); err != nil {
			return err
		}
	}
	if w.waitSend != nil {
		return w.waitSend(ctx, recipient)
	}
	return w.limiter.Wait(ctx, recipient)
}
