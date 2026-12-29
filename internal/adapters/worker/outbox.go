package worker

import (
	"context"
	"errors"
	"strconv"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/delivery"
)

func (w *NotificationWorker) deliverBotOutbox(ctx context.Context, item domain.BotOutboxDelivery, guard *notificationClaimGuard) error {
	if err := w.waitForTelegram(ctx, item.UserID); err != nil {
		return context.Cause(ctx)
	}
	decision, err := w.repository.BotOutboxDecision(ctx, item.ID, item.ClaimToken)
	if err != nil {
		return err
	}
	switch decision {
	case delivery.NotificationQueueGone:
		return guard.discard(item.ID)
	case delivery.NotificationQueueCancel:
		return guard.finish(item.ID, func(markCtx context.Context) error {
			return w.repository.MarkBotOutboxCancelled(markCtx, item.ID, item.ClaimToken)
		})
	case delivery.NotificationQueueDefer:
		return guard.finish(item.ID, func(markCtx context.Context) error {
			return w.repository.MarkBotOutboxDeferred(markCtx, item.ID, item.ClaimToken)
		})
	}
	if err = context.Cause(ctx); err != nil {
		return err
	}

	if item.Kind == "lesson_reminder" {
		body, valid, refreshErr := w.refreshReminder(ctx, item, time.Now())
		if refreshErr != nil {
			return guard.finish(item.ID, func(markCtx context.Context) error { return w.recordBotOutboxFailure(markCtx, item, refreshErr) })
		}
		if !valid || item.ExpiresAt == nil || !time.Now().Before(*item.ExpiresAt) {
			return guard.finish(item.ID, func(markCtx context.Context) error {
				return w.repository.MarkBotOutboxCancelled(markCtx, item.ID, item.ClaimToken)
			})
		}
		item.Body = body
	}
	var changeButtons *tele.ReplyMarkup
	lang := localization.Russian
	if item.Kind == "teacher_change" || item.Kind == "service_updates_prompt" {
		var languageErr error
		lang, languageErr = w.deliveryLanguage(ctx, item.UserID)
		if languageErr != nil {
			return languageErr
		}
	}

	if item.Kind == "teacher_change" && w.describeChanges != nil && len(item.ScheduleContext) > 2 {
		described, describeErr := w.describeChanges(ctx, item.UserID, []domain.NotificationDelivery{{Summary: item.Body, ChangeContext: item.ScheduleContext}})
		if describeErr != nil {
			return guard.finish(item.ID, func(markCtx context.Context) error { return w.recordBotOutboxFailure(markCtx, item, describeErr) })
		}
		item.Body = described[0].Summary
		if body := []rune(item.Body); len(body) > 3800 {
			item.Body = string(body[:3800]) + "…\nОткройте расписание для подробностей."
		}
		changeButtons = changeNavigation(described, lang)
		if item.Body == "" {
			return guard.finish(item.ID, func(markCtx context.Context) error {
				return w.repository.MarkBotOutboxDelivered(markCtx, item.ID, item.ClaimToken)
			})
		}
	} else if item.Kind == "teacher_change" {
		body, personalErr := w.personalNotification(ctx, item.UserID, "", item.Body)
		if personalErr != nil {
			return guard.finish(item.ID, func(markCtx context.Context) error { return w.recordBotOutboxFailure(markCtx, item, personalErr) })
		}
		item.Body = body
	}
	telegramID, err := strconv.ParseInt(item.UserID, 10, 64)
	if err == nil && item.Kind == "daily_schedule" {
		err = w.sendDailySchedule(ctx, item)
	} else if err == nil && item.Kind == "service_update" {
		err = w.sendBroadcast(ctx, item)
	} else if err == nil {
		var options []any
		if changeButtons != nil {
			options = append(options, changeButtons)
		}
		body := item.Body
		if item.Kind == "service_updates_prompt" {
			body = lang.Text(domain.ServiceUpdatesPrompt)
			options = []any{keyboards.ServiceUpdatesPrompt(item.Body)}
		}
		_, err = w.bot.Send(&tele.User{ID: telegramID}, body, lang.Options(options)...)
		w.limiter.Observe(err)
	}
	rateLimited := false
	_, rateLimited = telegramlimit.FloodRetryAfter(err)
	if finishErr := guard.finish(item.ID, func(markCtx context.Context) error {
		if errors.Is(err, errDailyCancelled) {
			return w.repository.MarkBotOutboxCancelled(markCtx, item.ID, item.ClaimToken)
		}
		if err == nil {
			return w.repository.MarkBotOutboxDelivered(markCtx, item.ID, item.ClaimToken)
		}
		return w.recordBotOutboxFailure(markCtx, item, err)
	}); finishErr != nil {
		return finishErr
	}
	if rateLimited {
		return err
	}
	return nil
}
