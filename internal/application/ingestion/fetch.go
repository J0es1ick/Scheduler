package ingestion

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type groupScheduleResult struct {
	group   domain.Group
	lessons []domain.Lesson
	err     error
}

type scheduleDiagnosticAggregate struct {
	Diagnostic   source.ResponseDiagnostic
	FirstGroupID string
	Occurrences  int
}

type scheduleFetchReport struct {
	Results     []groupScheduleResult
	Attempted   int
	Failed      int
	Skipped     int
	FirstError  error
	Diagnostics map[string]*scheduleDiagnosticAggregate
	Circuit     *scheduleDiagnosticAggregate
}

func (r scheduleFetchReport) Error(total int) error {
	if r.Circuit != nil {
		return fmt.Errorf(
			"parser: обновление не опубликовано: %s; "+
				"одинаковый ответ получен %d раза, проверено %d из %d групп, "+
				"пропущено %d; рабочее расписание сохранено",
			r.Circuit.Diagnostic.Summary,
			r.Circuit.Occurrences,
			r.Attempted,
			total,
			r.Skipped,
		)
	}
	first := "неизвестная ошибка"
	if r.FirstError != nil {
		first = truncate(r.FirstError.Error(), 500)
	}
	return fmt.Errorf(
		"parser: обновление не опубликовано: ошибки у %d из %d проверенных групп; "+
			"первая ошибка: %s; рабочее расписание сохранено",
		r.Failed,
		r.Attempted,
		first,
	)
}

func (s *ParserService) fetchSchedules(
	ctx context.Context,
	adapter source.Adapter,
	groups []domain.Group,
) scheduleFetchReport {
	report := scheduleFetchReport{
		Results:     make([]groupScheduleResult, len(groups)),
		Diagnostics: make(map[string]*scheduleDiagnosticAggregate),
	}
	for batchStart := 0; batchStart < len(groups); batchStart += scheduleFetchConcurrency {
		batchEnd := min(batchStart+scheduleFetchConcurrency, len(groups))
		var wg sync.WaitGroup
		for index := batchStart; index < batchEnd; index++ {
			index := index
			group := groups[index]
			wg.Add(1)
			go func() {
				defer wg.Done()
				lessons, err := fetchScheduleWithRetry(ctx, adapter, group.ID)
				report.Results[index] = groupScheduleResult{
					group:   group,
					lessons: lessons,
					err:     err,
				}
			}()
		}
		wg.Wait()
		report.Attempted += batchEnd - batchStart

		for index := batchStart; index < batchEnd; index++ {
			result := report.Results[index]
			if result.err == nil {
				continue
			}
			report.Failed++
			if report.FirstError == nil {
				report.FirstError = fmt.Errorf(
					"group %s: %w",
					result.group.Name,
					result.err,
				)
			}
			diagnostic, ok := source.ExtractResponseDiagnostic(result.err)
			if !ok {
				continue
			}
			key := diagnosticKey(diagnostic)
			aggregate := report.Diagnostics[key]
			if aggregate == nil {
				aggregate = &scheduleDiagnosticAggregate{
					Diagnostic:   diagnostic,
					FirstGroupID: result.group.ID,
				}
				report.Diagnostics[key] = aggregate
			}
			aggregate.Occurrences++
			if diagnostic.StopBatch &&
				aggregate.Occurrences >= scheduleCircuitThreshold &&
				report.Circuit == nil {
				report.Circuit = aggregate
			}
		}
		if report.Circuit != nil || ctx.Err() != nil {
			break
		}
	}
	report.Skipped = len(groups) - report.Attempted
	return report
}

func fetchScheduleWithRetry(
	ctx context.Context,
	adapter source.Adapter,
	groupID string,
) ([]domain.Lesson, error) {
	var lastErr error
	for attempt := 1; attempt <= scheduleFetchAttempts; attempt++ {
		lessons, err := adapter.FetchSchedule(ctx, groupID)
		if err == nil {
			return lessons, nil
		}
		lastErr = err
		if diagnostic, ok := source.ExtractResponseDiagnostic(err); ok &&
			!diagnostic.Retryable {
			break
		}
		if attempt == scheduleFetchAttempts || ctx.Err() != nil {
			break
		}
		timer := time.NewTimer(time.Duration(attempt) * 500 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return nil, lastErr
}
