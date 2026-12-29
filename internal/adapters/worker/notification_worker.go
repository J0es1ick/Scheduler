package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/delivery"
)

const notificationBatchSize = 250
const notificationRetention = 90 * 24 * time.Hour

var errTelegramRateLimited = errors.New("telegram delivery rate limited")

type notificationDeliveryRepository interface {
	ClaimPending(context.Context, int) ([]domain.NotificationDelivery, error)
	ClaimBotOutbox(context.Context, int) ([]domain.BotOutboxDelivery, error)
	RenewDeliveryClaims(context.Context, string, []string) error
	RenewBotOutboxClaims(context.Context, string, []string) error
	DeliveryDecision(context.Context, string, string) (delivery.NotificationQueueDecision, error)
	BotOutboxDecision(context.Context, string, string) (delivery.NotificationQueueDecision, error)
	MarkDelivered(context.Context, string, string) error
	MarkCancelled(context.Context, string, string) error
	MarkDeferred(context.Context, string, string) error
	MarkFailed(context.Context, string, string, int, time.Duration, error) error
	MarkRateLimited(context.Context, string, string, time.Duration, error) error
	MarkPermanentFailure(context.Context, string, string, error) error
	MarkBotOutboxDelivered(context.Context, string, string) error
	MarkBotOutboxCancelled(context.Context, string, string) error
	MarkBotOutboxDeferred(context.Context, string, string) error
	MarkBotOutboxFailed(context.Context, string, string, int, time.Duration, error) error
	MarkBotOutboxRateLimited(context.Context, string, string, time.Duration, error) error
	MarkBotOutboxPermanentFailure(context.Context, string, string, error) error
	PruneCompleted(context.Context, time.Duration) (int64, error)
}

type notificationSender interface {
	Send(tele.Recipient, interface{}, ...interface{}) (*tele.Message, error)
}

type NotificationWorker struct {
	describeChanges    func(context.Context, string, []domain.NotificationDelivery) ([]domain.NotificationDelivery, error)
	dailySchedule      dailyScheduleProvider
	reminderSchedule   reminderScheduleProvider
	reminderRecipient  func(context.Context, string, string) (*domain.ReminderRecipient, error)
	backgroundLimiter  *telegramlimit.Limiter
	batchSize          int
	maxBatches         int
	waitSend           func(context.Context, string) error
	repository         notificationDeliveryRepository
	bot                notificationSender
	interval           time.Duration
	wake               chan struct{}
	promptsQueued      bool
	claimRenewInterval time.Duration
	limiter            *telegramlimit.Limiter
}

type NotificationOptions struct {
	DescribeChanges func(context.Context, string, []domain.NotificationDelivery) ([]domain.NotificationDelivery, error)
	DailySchedule   dailyScheduleProvider
	Schedule        reminderScheduleProvider
	BatchSize       int
	MaxBatches      int
	Limiter         *telegramlimit.Limiter
}

func NewNotificationWorker(
	repository *delivery.NotificationRepository,
	bot *tele.Bot,
	interval time.Duration,
	options ...NotificationOptions,
) *NotificationWorker {
	settings := NotificationOptions{BatchSize: notificationBatchSize, MaxBatches: 4}
	if len(options) > 0 {
		settings = options[0]
	}
	if interval <= 0 {
		interval = time.Second
	}
	limiter := settings.Limiter
	if limiter == nil {
		limiter = telegramlimit.New(
			telegramlimit.DefaultGlobalInterval,
			telegramlimit.DefaultRecipientInterval,
		)
	}
	return &NotificationWorker{
		wake:             make(chan struct{}, 1),
		describeChanges:  settings.DescribeChanges,
		dailySchedule:    settings.DailySchedule,
		reminderSchedule: settings.Schedule, reminderRecipient: repository.ReminderRecipient,
		backgroundLimiter:  telegramlimit.New(time.Second/15, 0),
		batchSize:          min(1000, max(1, settings.BatchSize)),
		maxBatches:         min(20, max(1, settings.MaxBatches)),
		repository:         repository,
		bot:                bot,
		interval:           interval,
		claimRenewInterval: notificationClaimRenewInterval,
		limiter:            limiter,
	}
}

func (w *NotificationWorker) Start(ctx context.Context, monitors ...*Monitor) <-chan struct{} {
	done := make(chan struct{})
	var monitor *Monitor
	if len(monitors) > 0 {
		monitor = monitors[0]
	}
	go func() {
		defer close(done)
		monitor.Started(NotificationWorkerName)
		defer monitor.Stopped(NotificationWorkerName)
		w.run(ctx, monitor)
	}()
	return done
}

func (w *NotificationWorker) run(ctx context.Context, monitor *Monitor) {
	slog.Info("notification worker started", "interval", w.interval)
	if listener, ok := w.repository.(interface {
		ListenOutbox(context.Context, chan<- struct{}) error
	}); ok {
		listenCtx, stopListener := context.WithCancel(ctx)
		listenerDone := make(chan struct{})
		defer func() { stopListener(); <-listenerDone }()
		go func() {
			defer close(listenerDone)
			for listenCtx.Err() == nil {
				if err := listener.ListenOutbox(listenCtx, w.wake); err != nil && listenCtx.Err() == nil {
					slog.Warn("outbox listener disconnected", "err", err)
				}
				select {
				case <-listenCtx.Done():
					return
				case <-time.After(time.Second):
				}
			}
		}()
	}
	w.prune(ctx)
	monitor.Record(NotificationWorkerName, w.tick(ctx, monitor))
	monitor.Heartbeat(NotificationWorkerName)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	pruneTicker := time.NewTicker(24 * time.Hour)
	defer pruneTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Info("notification worker stopped")
			return
		case <-w.wake:
			monitor.Record(NotificationWorkerName, w.tick(ctx, monitor))
		case <-ticker.C:
			monitor.Record(NotificationWorkerName, w.tick(ctx, monitor))
			monitor.Heartbeat(NotificationWorkerName)
		case <-pruneTicker.C:
			w.prune(ctx)
			monitor.Heartbeat(NotificationWorkerName)
		}
	}
}

func (w *NotificationWorker) prune(ctx context.Context) {
	deleted, err := w.repository.PruneCompleted(ctx, notificationRetention)
	if err != nil {
		slog.Error("notification worker: cleanup failed", "err", err)
		return
	}
	if deleted > 0 {
		slog.Info("notification history pruned", "events", deleted)
	}
}

func (w *NotificationWorker) tick(ctx context.Context, monitors ...*Monitor) error {
	var monitor *Monitor
	if len(monitors) > 0 {
		monitor = monitors[0]
	}
	if repo, ok := w.repository.(interface {
		EnqueueServiceUpdatesPrompts(context.Context) error
		CompleteBroadcasts(context.Context) error
	}); ok {
		if !w.promptsQueued {
			if err := repo.EnqueueServiceUpdatesPrompts(ctx); err != nil {
				return err
			}
			w.promptsQueued = true
		}
		if err := repo.CompleteBroadcasts(ctx); err != nil {
			return err
		}
	}
	batchSize := w.batchSize
	if batchSize <= 0 {
		batchSize = notificationBatchSize
	}
	maxBatches := w.maxBatches
	if maxBatches <= 0 {
		maxBatches = 4
	}
	started := time.Now()
	for range maxBatches {
		if err := ctx.Err(); err != nil {
			return err
		}
		full, err := w.drainBatch(ctx, monitor, batchSize)
		if err != nil {
			return err
		}
		monitor.Heartbeat(NotificationWorkerName)
		if !full || time.Since(started) >= 20*time.Second {
			break
		}
	}
	return nil
}

func (w *NotificationWorker) drainBatch(ctx context.Context, monitor *Monitor, batchSize int) (bool, error) {
	scheduleLimit := min(batchSize, 30)
	items, err := w.repository.ClaimPending(ctx, scheduleLimit)
	if err != nil {
		slog.Error("notification worker: claim failed", "err", err)
		return false, err
	}
	if len(items) > 0 {
		ids := make([]string, len(items))
		for index, item := range items {
			ids[index] = item.ID
		}
		if err = w.withClaims(ctx, items[0].ClaimToken, ids, w.repository.RenewDeliveryClaims,
			monitor, func(guard *notificationClaimGuard) error {
				return w.deliverScheduleBatch(guard.ctx, items, guard)
			}); err != nil {
			if errors.Is(err, errTelegramRateLimited) {
				return false, nil
			}
			return false, err
		}
	}

	outbox, err := w.repository.ClaimBotOutbox(ctx, batchSize)
	if err != nil {
		slog.Error("notification worker: claim bot outbox failed", "err", err)
		return false, err
	}
	if len(outbox) == 0 {
		return len(items) >= scheduleLimit, nil
	}
	ids := make([]string, len(outbox))
	for index, item := range outbox {
		ids[index] = item.ID
	}
	err = w.withClaims(ctx, outbox[0].ClaimToken, ids, w.repository.RenewBotOutboxClaims,
		monitor, func(guard *notificationClaimGuard) error {
			for index, item := range outbox {
				deliveryErr := w.deliverBotOutbox(guard.ctx, item, guard)
				if _, limited := telegramlimit.FloodRetryAfter(deliveryErr); limited {
					for _, pending := range outbox[index+1:] {
						if markErr := guard.finish(pending.ID, func(markCtx context.Context) error {
							return w.recordBotOutboxFailure(markCtx, pending, deliveryErr)
						}); markErr != nil {
							return markErr
						}
					}
					return errTelegramRateLimited
				}
				if deliveryErr != nil {
					return deliveryErr
				}
			}
			return nil
		})
	if errors.Is(err, errTelegramRateLimited) {
		return false, nil
	}
	return len(items) >= scheduleLimit || len(outbox) >= batchSize, err
}

func (w *NotificationWorker) withClaims(
	ctx context.Context,
	token string,
	ids []string,
	renew func(context.Context, string, []string) error,
	monitor *Monitor,
	deliver func(*notificationClaimGuard) error,
) error {
	renewInterval := w.claimRenewInterval
	if renewInterval <= 0 {
		renewInterval = notificationClaimRenewInterval
	}
	guard, err := startNotificationClaimGuard(ctx, token, ids, renew,
		func() { monitor.Heartbeat(NotificationWorkerName) }, renewInterval)
	if err != nil {
		return err
	}
	defer guard.stop()
	if err = deliver(guard); err != nil {
		return err
	}
	return context.Cause(guard.ctx)
}
