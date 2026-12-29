package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/ingestion"
)

// ParserWorker периодически запускает парсинг всех активных источников данных.
type ParserWorker struct {
	parserSvc    parserService
	tickInterval time.Duration
}

type parserService interface {
	CleanupInterruptedRuns(context.Context, time.Duration) error
	RunAllActiveSources(context.Context) error
}

// NewParserWorker создаёт воркер.
//
// tickInterval — интервал между проверками активных источников.
// Рекомендуется 1–5 минут; каждый источник всё равно не запустится чаще,
// чем его собственный update_interval.
func NewParserWorker(parserSvc parserService, tickInterval time.Duration) *ParserWorker {
	return &ParserWorker{
		parserSvc:    parserSvc,
		tickInterval: tickInterval,
	}
}

// Start запускает воркер в отдельной горутине и возвращает управление немедленно.
// Горутина завершается при отмене ctx.
func (w *ParserWorker) Start(ctx context.Context, monitors ...*Monitor) <-chan struct{} {
	done := make(chan struct{})
	var monitor *Monitor
	if len(monitors) > 0 {
		monitor = monitors[0]
	}
	go func() {
		defer close(done)
		monitor.Started(ParserWorkerName)
		defer monitor.Stopped(ParserWorkerName)
		w.run(ctx, monitor)
	}()
	return done
}

func (w *ParserWorker) run(ctx context.Context, monitor *Monitor) {
	slog.Info("parser worker started", "tick_interval", w.tickInterval)

	// Первый запуск — сразу при старте, не ждать первого тика.
	w.tick(ctx, monitor)

	ticker := time.NewTicker(w.tickInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("parser worker stopped")
			return
		case <-ticker.C:
			w.tick(ctx, monitor)
		}
	}
}

// tick — один проход: находим источники, которым пришло время обновиться, и запускаем.
func (w *ParserWorker) tick(ctx context.Context, monitor *Monitor) {
	monitor.Heartbeat(ParserWorkerName)
	defer monitor.Heartbeat(ParserWorkerName)
	cleanupCtx, cleanupCancel := context.WithTimeout(ctx, time.Minute)
	cleanupErr := w.parserSvc.CleanupInterruptedRuns(cleanupCtx, 35*time.Minute)
	if cleanupErr != nil {
		slog.Error("parser worker: stale run cleanup failed", "err", cleanupErr)
	}
	cleanupCancel()

	runDone := make(chan error, 1)
	go func() {
		runDone <- w.parserSvc.RunAllActiveSources(ctx)
	}()
	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case err := <-runDone:
			w.recordRunResult(monitor, cleanupErr, err)
			return
		case <-heartbeat.C:
			monitor.Heartbeat(ParserWorkerName)
		case <-ctx.Done():
			monitor.Record(ParserWorkerName, ctx.Err())
			err := <-runDone
			w.recordRunResult(monitor, cleanupErr, err)
			return
		}
	}
}

func (w *ParserWorker) recordRunResult(monitor *Monitor, cleanupErr, err error) {
	if err != nil {
		slog.Error("parser worker: run active sources failed", "err", err)
	}
	switch {
	case cleanupErr != nil || errors.Is(err, ingestion.ErrParserInfrastructure):
		monitor.Record(ParserWorkerName, errors.Join(cleanupErr, err))
	case errors.Is(err, ingestion.ErrSourceDegraded):
		monitor.Degraded(ParserWorkerName, err)
	case err != nil:
		monitor.Record(ParserWorkerName, err)
	default:
		monitor.Succeeded(ParserWorkerName)
	}
}
