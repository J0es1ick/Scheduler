package worker

import (
	"context"
	"strconv"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/delivery"
)

func (w *NotificationWorker) deliverScheduleBatch(
	ctx context.Context,
	items []domain.NotificationDelivery,
	guard *notificationClaimGuard,
) error {
	byUser := make(map[string][]domain.NotificationDelivery)
	order := make([]string, 0)
	for _, item := range items {
		if _, exists := byUser[item.UserID]; !exists {
			order = append(order, item.UserID)
		}
		byUser[item.UserID] = append(byUser[item.UserID], item)
	}

	for userIndex, userID := range order {
		if err := context.Cause(ctx); err != nil {
			return err
		}
		lang, languageErr := w.deliveryLanguage(ctx, userID)
		if languageErr != nil {
			return languageErr
		}
		group := byUser[userID]
		for i := range group {
			if w.describeChanges != nil && len(group[i].ChangeContext) > 2 {
				continue
			}
			summary, personalErr := w.personalNotification(ctx, userID, group[i].GroupID, group[i].Summary)
			if personalErr != nil {
				return personalErr
			}
			group[i].Summary = summary
		}
		if w.describeChanges != nil {
			var err error
			group, err = w.describeChanges(ctx, userID, group)
			if err != nil {
				return err
			}
		}
		batches := notificationDigestBatches(group, lang)
		telegramID, err := strconv.ParseInt(userID, 10, 64)
		for batchIndex := 0; batchIndex < len(batches); batchIndex++ {
			batch := batches[batchIndex]
			if err == nil {
				if waitErr := w.waitForTelegram(ctx, userID); waitErr != nil {
					return context.Cause(ctx)
				}
				activeItems := make([]domain.NotificationDelivery, 0, len(batch.Items))
				for _, item := range batch.Items {
					decision, checkErr := w.repository.DeliveryDecision(ctx, item.ID, item.ClaimToken)
					if checkErr != nil {
						return checkErr
					}
					switch decision {
					case delivery.NotificationQueueGone:
						if discardErr := guard.discard(item.ID); discardErr != nil {
							return discardErr
						}
						continue
					case delivery.NotificationQueueCancel:
						if cancelErr := guard.finish(item.ID, func(markCtx context.Context) error {
							return w.repository.MarkCancelled(markCtx, item.ID, item.ClaimToken)
						}); cancelErr != nil {
							return cancelErr
						}
						continue
					case delivery.NotificationQueueDefer:
						if deferErr := guard.finish(item.ID, func(markCtx context.Context) error {
							return w.repository.MarkDeferred(markCtx, item.ID, item.ClaimToken)
						}); deferErr != nil {
							return deferErr
						}
						continue
					}
					activeItems = append(activeItems, item)
				}
				batch.Items = activeItems
				if len(activeItems) == 0 {
					continue
				}
				if leaseErr := context.Cause(ctx); leaseErr != nil {
					return leaseErr
				}
				if w.describeChanges != nil {
					activeItems, err = w.describeChanges(ctx, userID, activeItems)
					if err != nil {
						return err
					}
				}
				refreshed := notificationDigestBatches(activeItems, lang)
				message := refreshed[0]
				batch.Items = message.Items
				if len(refreshed) > 1 {
					tail := append([]notificationMessage(nil), batches[batchIndex+1:]...)
					batches = append(batches[:batchIndex+1], refreshed[1:]...)
					batches = append(batches, tail...)
				}
				if message.Text != "" {
					_, err = w.bot.Send(&tele.User{ID: telegramID}, message.Text, changeNavigation(message.Items, lang))
				}
				w.limiter.Observe(err)
			}
			for _, item := range batch.Items {
				if markErr := guard.finish(item.ID, func(markCtx context.Context) error {
					if err == nil {
						return w.repository.MarkDelivered(markCtx, item.ID, item.ClaimToken)
					}
					return w.recordFailure(markCtx, item, err)
				}); markErr != nil {
					return markErr
				}
			}
			if err != nil {
				_, rateLimited := telegramlimit.FloodRetryAfter(err)
				for _, unsent := range batches[batchIndex+1:] {
					for _, item := range unsent.Items {
						if markErr := guard.finish(item.ID, func(markCtx context.Context) error {
							return w.recordFailure(markCtx, item, err)
						}); markErr != nil {
							return markErr
						}
					}
				}
				if rateLimited {
					for _, pendingUserID := range order[userIndex+1:] {
						for _, pending := range byUser[pendingUserID] {
							if markErr := guard.finish(pending.ID, func(markCtx context.Context) error {
								return w.recordFailure(markCtx, pending, err)
							}); markErr != nil {
								return markErr
							}
						}
					}
					return errTelegramRateLimited
				}
				break
			}
		}
	}
	return nil
}
