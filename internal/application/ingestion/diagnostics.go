package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func diagnosticKey(diagnostic source.ResponseDiagnostic) string {
	return strings.Join(
		[]string{
			diagnostic.Category,
			fmt.Sprint(diagnostic.HTTPStatus),
			diagnostic.ResponseSHA256,
		},
		"|",
	)
}

func (s *ParserService) saveScheduleDiagnostics(
	ctx context.Context,
	logID string,
	dataSourceID string,
	report scheduleFetchReport,
) error {
	if s.diagnosticRepo == nil || len(report.Diagnostics) == 0 {
		return nil
	}
	var persistenceErrors []error
	keys := make([]string, 0, len(report.Diagnostics))
	for key := range report.Diagnostics {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) > 10 {
		keys = keys[:10]
	}
	for _, key := range keys {
		aggregate := report.Diagnostics[key]
		metadata, _ := json.Marshal(map[string]any{
			"attempted_groups": report.Attempted,
			"failed_groups":    report.Failed,
			"skipped_groups":   report.Skipped,
			"circuit_open":     report.Circuit == aggregate,
		})
		diagnostic := aggregate.Diagnostic
		item := &domain.ParserDiagnostic{
			ID:              uuid.NewString(),
			ParseLogID:      logID,
			DataSourceID:    dataSourceID,
			Stage:           "schedule_fetch",
			Category:        diagnostic.Category,
			Summary:         diagnostic.Summary,
			GroupID:         aggregate.FirstGroupID,
			HTTPStatus:      diagnostic.HTTPStatus,
			ContentType:     diagnostic.ContentType,
			ResponseSize:    diagnostic.ResponseSize,
			ResponseSHA256:  diagnostic.ResponseSHA256,
			ResponsePreview: diagnostic.ResponsePreview,
			Occurrences:     aggregate.Occurrences,
			Metadata:        metadata,
		}
		if err := s.diagnosticRepo.Create(ctx, item); err != nil {
			slog.Error(
				"parser: save response diagnostic failed",
				"source", dataSourceID,
				"category", diagnostic.Category,
				"err", err,
			)
			persistenceErrors = append(persistenceErrors, err)
		}
	}
	if err := s.diagnosticRepo.Prune(ctx, parserDiagnosticRetention); err != nil {
		slog.Error("parser: prune response diagnostics failed", "err", err)
		persistenceErrors = append(persistenceErrors, err)
	}
	return errors.Join(persistenceErrors...)
}
