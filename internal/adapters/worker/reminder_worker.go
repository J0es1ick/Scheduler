package worker

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/delivery"
	operationsrepo "github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/operations"
)

const (
	reminderLookaheadDays = 1
	reminderBatchSize     = 250
	reminderRunTimeout    = 45 * time.Second
	workerStatusTimeout   = 3 * time.Second
)

type reminderRecipientRepository interface {
	ActiveRecipientsPage(context.Context, string, int) ([]domain.ReminderRecipient, error)
	Enqueue(context.Context, string, string, string, string, domain.ReminderContext) error
}

type reminderScheduleProvider interface {
	GetScheduleForGroup(context.Context, string, time.Time) ([]domain.Lesson, error)
}

type workerStatusRepository interface {
	Get(context.Context, string) (*domain.WorkerStatus, error)
	RecordRun(context.Context, domain.WorkerRunResult) error
}

type ReminderWorker struct {
	repository       reminderRecipientRepository
	statusRepository workerStatusRepository
	scheduleService  reminderScheduleProvider
	interval         time.Duration
	runTimeout       time.Duration
	now              func() time.Time
	locations        map[string]*time.Location
}

type reminderSlot struct {
	TimeStart string
	TimeEnd   string
	Lessons   []domain.Lesson
}

type reminderScheduleCache map[string]map[string][]domain.Lesson

func NewReminderWorker(
	repository *delivery.ReminderRepository,
	statusRepository *operationsrepo.WorkerStatusRepository,
	scheduleService *scheduling.ScheduleService,
	interval time.Duration,
) *ReminderWorker {
	return &ReminderWorker{
		repository:       repository,
		statusRepository: statusRepository,
		scheduleService:  scheduleService,
		interval:         interval,
		runTimeout:       reminderRunTimeout,
		now:              time.Now,
		locations:        make(map[string]*time.Location),
	}
}

func (w *ReminderWorker) Start(ctx context.Context, monitors ...*Monitor) <-chan struct{} {
	done := make(chan struct{})
	var monitor *Monitor
	if len(monitors) > 0 {
		monitor = monitors[0]
	}
	go func() {
		defer close(done)
		monitor.Started(ReminderWorkerName)
		defer monitor.Stopped(ReminderWorkerName)
		w.run(ctx, monitor)
	}()
	return done
}

func (w *ReminderWorker) run(ctx context.Context, monitor *Monitor) {
	slog.Info("lesson reminder worker started", "interval", w.interval)
	monitor.Record(ReminderWorkerName, w.tick(ctx))
	monitor.Heartbeat(ReminderWorkerName)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Info("lesson reminder worker stopped")
			return
		case <-ticker.C:
			monitor.Record(ReminderWorkerName, w.tick(ctx))
			monitor.Heartbeat(ReminderWorkerName)
		}
	}
}

func (w *ReminderWorker) tick(parent context.Context) error {
	startedAt := w.now()
	ctx, cancel := context.WithTimeout(parent, w.runTimeout)
	defer cancel()

	status, err := w.statusRepository.Get(ctx, domain.LessonReminderWorker)
	if err != nil {
		slog.Error("lesson reminder worker: load cursor failed", "err", err)
		return err
	}

	schedules := make(reminderScheduleCache)
	afterUserID := status.Cursor
	processed := 0
	failures := 0
	fullCycle := false
	var runErr error

scan:
	for {
		recipients, pageErr := w.repository.ActiveRecipientsPage(
			ctx,
			afterUserID,
			reminderBatchSize,
		)
		if pageErr != nil {
			runErr = fmt.Errorf("load recipients after %q: %w", afterUserID, pageErr)
			break
		}
		if len(recipients) == 0 {
			afterUserID = ""
			fullCycle = true
			break
		}
		for _, recipient := range recipients {
			if ctx.Err() != nil {
				runErr = ctx.Err()
				break scan
			}
			recipientErr := w.enqueueRecipientReminders(ctx, recipient, startedAt, schedules)
			if ctx.Err() != nil {
				runErr = ctx.Err()
				break scan
			}
			processed++
			afterUserID = recipient.UserID
			if recipientErr != nil {
				failures++
				if runErr == nil {
					runErr = recipientErr
				}
			}
		}
		if len(recipients) < reminderBatchSize {
			afterUserID = ""
			fullCycle = true
			break
		}
	}

	if runErr != nil && failures == 0 {
		failures = 1
	}
	finishedAt := w.now()
	recordErr := w.recordRun(parent, domain.WorkerRunResult{
		Name:            domain.LessonReminderWorker,
		Cursor:          afterUserID,
		StartedAt:       startedAt,
		FinishedAt:      finishedAt,
		LastFullCycleAt: fullCycleTimestamp(fullCycle, finishedAt),
		Processed:       processed,
		Failures:        failures,
		LastError:       compactWorkerError(runErr),
	})
	if runErr != nil {
		return runErr
	}
	return recordErr
}

func (w *ReminderWorker) recordRun(parent context.Context, result domain.WorkerRunResult) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), workerStatusTimeout)
	defer cancel()
	if err := w.statusRepository.RecordRun(ctx, result); err != nil {
		slog.Error("lesson reminder worker: record run failed", "err", err)
		return err
	}
	return nil
}

func fullCycleTimestamp(completed bool, finishedAt time.Time) *time.Time {
	if !completed {
		return nil
	}
	return &finishedAt
}

func compactWorkerError(err error) string {
	if err == nil {
		return ""
	}
	message := strings.Join(strings.Fields(err.Error()), " ")
	if len(message) > 500 {
		message = message[:500]
	}
	return message
}
