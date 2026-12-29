package ingestion

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
)

const scheduleFetchConcurrency = 3
const scheduleFetchAttempts = 3
const scheduleCircuitThreshold = 3
const parserDiagnosticRetention = 30 * 24 * time.Hour
const activeSourceConcurrency = 3
const activeSourceTimeout = 30 * time.Minute

var (
	ErrDataSourceBusy       = errors.New("parser: data source is already running")
	ErrDataSourceDisabled   = errors.New("parser: data source is disabled")
	ErrSnapshotQuarantine   = errors.New("parser: candidate snapshot quarantined")
	ErrSourceDegraded       = errors.New("parser: external source degraded")
	ErrParserInfrastructure = errors.New("parser: infrastructure failure")
)

type ParserService struct {
	dataSourceRepo   DataSourceStore
	parseLogRepo     ParseLogStore
	groupRepo        GroupStore
	snapshotRepo     ParserSnapshotStore
	notificationRepo NotificationStore
	diagnosticRepo   ParserDiagnosticStore
	adapters         map[string]source.Adapter
	adapterFactories map[string]func(config string) (source.Adapter, error)
}

func NewParserService(
	dataSourceRepo DataSourceStore,
	parseLogRepo ParseLogStore,
	groupRepo GroupStore,
	snapshotRepo ParserSnapshotStore,
	notificationRepo NotificationStore,
	diagnosticRepo ParserDiagnosticStore,
) *ParserService {
	return &ParserService{
		dataSourceRepo:   dataSourceRepo,
		parseLogRepo:     parseLogRepo,
		groupRepo:        groupRepo,
		snapshotRepo:     snapshotRepo,
		notificationRepo: notificationRepo,
		diagnosticRepo:   diagnosticRepo,
		adapters:         make(map[string]source.Adapter),
		adapterFactories: make(map[string]func(string) (source.Adapter, error)),
	}
}

func (s *ParserService) RegisterAdapter(adapterType string, adapter source.Adapter) {
	s.adapters[adapterType] = adapter
}

func (s *ParserService) RegisterAdapterFactory(
	adapterType string,
	factory func(config string) (source.Adapter, error),
) {
	s.adapterFactories[adapterType] = factory
}

func (s *ParserService) CleanupInterruptedRuns(ctx context.Context, olderThan time.Duration) error {
	count, err := s.parseLogRepo.FailInterrupted(ctx, olderThan)
	if err != nil {
		return err
	}
	if count > 0 {
		slog.Warn("parser: interrupted runs marked failed", "count", count)
	}
	retentionRan, err := s.parseLogRepo.RunParserRetention(ctx)
	if err != nil {
		return err
	}
	if retentionRan {
		slog.Info("parser: operational retention completed")
	}
	return nil
}

func truncate(value string, maximum int) string {
	if len(value) <= maximum {
		return value
	}
	return value[:maximum] + "…"
}
