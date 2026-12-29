package ingestion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (s *ParserService) RunAllActiveSources(ctx context.Context) error {
	sources, err := s.dataSourceRepo.ListActiveDataSources(ctx)
	if err != nil {
		return fmt.Errorf("%w: list active sources: %w", ErrParserInfrastructure, err)
	}
	runErr := runActiveSources(ctx, sources, activeSourceConcurrency, activeSourceTimeout,
		func(sourceCtx context.Context, dataSource *domain.DataSource) error {
			_, runErr := s.RunDataSource(sourceCtx, dataSource.ID)
			if runErr != nil {
				slog.Error("parser: source run failed", "dataSourceID", dataSource.ID, "err", runErr)
			}
			if errors.Is(runErr, ErrDataSourceBusy) || errors.Is(runErr, ErrDataSourceDisabled) {
				return nil
			}
			if runErr != nil && !errors.Is(runErr, ErrSourceDegraded) {
				return fmt.Errorf("%w: %w", ErrParserInfrastructure, runErr)
			}
			return runErr
		},
	)
	degradedCount, degradationErr := s.dataSourceRepo.ActiveDegradationCount(ctx)
	if degradationErr != nil {
		runErr = errors.Join(runErr,
			fmt.Errorf("%w: load persisted source health: %w", ErrParserInfrastructure, degradationErr))
	} else if degradedCount > 0 {
		runErr = errors.Join(runErr, sourceDegradedError(
			fmt.Errorf("%d active schedule source(s) remain degraded", degradedCount),
		))
	}
	return classifyActiveSourceRunError(ctx, runErr)
}

func sourceDegradedError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", ErrSourceDegraded, err)
}

func classifyActiveSourceRunError(ctx context.Context, runErr error) error {
	if runErr == nil || errors.Is(runErr, ErrParserInfrastructure) {
		return runErr
	}
	if ctx.Err() != nil || !errors.Is(runErr, ErrSourceDegraded) {
		return fmt.Errorf("%w: %w", ErrParserInfrastructure, runErr)
	}
	return runErr
}

func runActiveSources(
	ctx context.Context,
	sources []*domain.DataSource,
	concurrency int,
	timeout time.Duration,
	run func(context.Context, *domain.DataSource) error,
) error {
	if len(sources) == 0 {
		return nil
	}
	if concurrency <= 0 {
		concurrency = 1
	}
	if concurrency > len(sources) {
		concurrency = len(sources)
	}
	jobs := make(chan *domain.DataSource)
	runErrors := make(chan error, len(sources)+1)
	var workers sync.WaitGroup
	workers.Add(concurrency)
	for range concurrency {
		go func() {
			defer workers.Done()
			for source := range jobs {
				sourceCtx := ctx
				cancel := func() {}
				if timeout > 0 {
					sourceCtx, cancel = context.WithTimeout(ctx, timeout)
				}
				runErr := run(sourceCtx, source)
				cancel()
				if runErr != nil {
					runErrors <- fmt.Errorf("source %s: %w", source.ID, runErr)
				}
			}
		}()
	}
	var enqueueErr error
enqueue:
	for _, source := range sources {
		select {
		case jobs <- source:
		case <-ctx.Done():
			enqueueErr = ctx.Err()
			break enqueue
		}
	}
	close(jobs)
	workers.Wait()
	close(runErrors)
	errorsList := make([]error, 0, len(runErrors)+1)
	if enqueueErr != nil {
		errorsList = append(errorsList, enqueueErr)
	}
	for runErr := range runErrors {
		errorsList = append(errorsList, runErr)
	}
	return errors.Join(errorsList...)
}
