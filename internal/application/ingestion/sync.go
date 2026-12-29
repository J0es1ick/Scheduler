package ingestion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/groupidentity"
)

func (s *ParserService) RunDataSource(ctx context.Context, dataSourceID string) (int, error) {
	return s.runDataSource(ctx, dataSourceID, false)
}

func (s *ParserService) RunDataSourceManual(ctx context.Context, dataSourceID string) (int, error) {
	return s.runDataSource(ctx, dataSourceID, true)
}

func (s *ParserService) runDataSource(ctx context.Context, dataSourceID string, manual bool) (int, error) {
	release, acquired, err := s.dataSourceRepo.TryAcquireRunLock(ctx, dataSourceID)
	if err != nil {
		return 0, err
	}
	if !acquired {
		return 0, fmt.Errorf("%w: %s", ErrDataSourceBusy, dataSourceID)
	}
	defer func() {
		if releaseErr := release(); releaseErr != nil {
			slog.Error("parser: release data source lock failed", "dataSourceID", dataSourceID, "err", releaseErr)
		}
	}()

	ds, err := s.dataSourceRepo.GetDataSourceByID(ctx, dataSourceID)
	if err != nil {
		return 0, fmt.Errorf("parser: get data source: %w", err)
	}
	if ds == nil {
		return 0, fmt.Errorf("parser: data source %s not found", dataSourceID)
	}
	if !ds.IsEnabled && !manual {
		return 0, fmt.Errorf("%w: %s", ErrDataSourceDisabled, dataSourceID)
	}
	if manual && (ds.LifecycleStatus == domain.ConnectorStatusArchived || ds.LifecycleStatus == domain.ConnectorStatusSuspended) {
		return 0, fmt.Errorf("parser: data source %s is %s", dataSourceID, ds.LifecycleStatus)
	}
	adapter, ok := s.adapters[ds.AdapterType]
	if factory, factoryOK := s.adapterFactories[ds.AdapterType]; factoryOK {
		adapter, err = factory(ds.Config)
		if err != nil {
			return 0, fmt.Errorf("parser: create adapter type=%q: %w", ds.AdapterType, err)
		}
		ok = true
	}
	if !ok || adapter == nil {
		return 0, fmt.Errorf("parser: no adapter registered for type=%q", ds.AdapterType)
	}

	semesterID := adapter.UniversityID() + "-current"
	adapter.SetSemesterID(semesterID)
	logID := uuid.NewString()
	if _, err = s.parseLogRepo.CreateParseLog(ctx, logID, ds.ID, "running", 0, ""); err != nil {
		return 0, fmt.Errorf("parser: create parse log: %w", err)
	}
	startedAt := time.Now()
	slog.Info("parser: source run started", "module", "parser", "source_id", ds.ID, "adapter", ds.AdapterType, "parse_log_id", logID)
	fail := func(records int, runErr error) (int, error) {
		slog.Error("parser: source run failed", "module", "parser", "source_id", ds.ID, "adapter", ds.AdapterType, "parse_log_id", logID, "records", records, "err", runErr)
		message := truncate(runErr.Error(), 4000)
		failures, nextRetryAt, recordErr := s.parseLogRepo.FinalizeFailure(
			ctx, logID, ds.ID, records, message,
		)
		if recordErr != nil {
			slog.Error("parser: finalize source failure failed", "source", ds.ID, "err", recordErr)
		}
		if recordErr == nil && (failures == 1 || failures%3 == 0) {
			s.enqueueAdminAlert(ctx, "parser-failure:"+logID, fmt.Sprintf(
				"⚠️ Ошибка обновления расписания\n\nИсточник: %s\n"+
					"Попытка подряд: %d\nСледующая попытка: %s\nОшибка: %s",
				adapter.Name(),
				failures,
				nextRetryAt.In(time.Local).Format("02.01.2006 15:04"),
				truncate(message, 1200),
			))
		}
		if recordErr != nil {
			return records, errors.Join(
				runErr,
				fmt.Errorf("%w: finalize parser failure: %w", ErrParserInfrastructure, recordErr),
			)
		}
		return records, runErr
	}

	groups, err := adapter.FetchGroups(ctx)
	if err != nil {
		return fail(0, sourceDegradedError(
			fmt.Errorf("parser: FetchGroups [%s]: %w", adapter.Name(), err),
		))
	}
	if len(groups) == 0 {
		return fail(0, sourceDegradedError(
			fmt.Errorf("parser: FetchGroups [%s] returned no groups", adapter.Name()),
		))
	}

	fetchReport := s.fetchSchedules(ctx, adapter, groups)
	if diagnosticErr := s.saveScheduleDiagnostics(ctx, logID, ds.ID, fetchReport); diagnosticErr != nil {
		return fail(0, fmt.Errorf(
			"%w: persist parser diagnostics: %w", ErrParserInfrastructure, diagnosticErr,
		))
	}
	if fetchReport.Failed > 0 {
		return fail(0, sourceDegradedError(fetchReport.Error(len(groups))))
	}
	results := fetchReport.Results

	payload, lessonCount := buildScheduleSnapshot(adapter.UniversityID(), semesterID, ds.ID, results)
	var imported *domain.ScheduleSnapshot
	if provider, ok := adapter.(source.SnapshotProvider); ok {
		imported, err = provider.ScheduleSnapshot(ds.ID)
		if err != nil {
			return fail(lessonCount, err)
		}
	}
	if imported != nil {
		payload = *imported
	} else if provider, ok := adapter.(interface {
		InstitutionMetadata() domain.SnapshotInstitutionMetadata
	}); ok {
		payload.Metadata = &domain.SnapshotMetadata{Institution: provider.InstitutionMetadata(), Term: domain.SnapshotTermMetadata{ExternalID: semesterID, Name: "Актуальный снимок"}}
	}

	existingGroups, err := s.groupRepo.GetAllGroupsByUniversityID(ctx, adapter.UniversityID())
	if err != nil {
		return fail(lessonCount, fmt.Errorf("parser: load existing group identities: %w", err))
	}
	mappings, err := s.groupRepo.GroupSourceIdentityMappings(ctx, ds.ID)
	if err != nil {
		return fail(lessonCount, fmt.Errorf("parser: load group identity mappings: %w", err))
	}
	payload, remappedGroups, err := groupidentity.CanonicalizeSnapshotGroupIDsWithMappings(
		payload, existingGroups, mappings,
	)
	if err != nil {
		var conflict *groupidentity.ConflictError
		if errors.As(err, &conflict) {
			if recordErr := s.groupRepo.RecordIdentityConflict(
				ctx, ds.ID, adapter.UniversityID(), conflict,
			); recordErr != nil {
				return fail(lessonCount, fmt.Errorf(
					"%w: persist group identity conflict: %w", ErrParserInfrastructure, recordErr,
				))
			}
		}
		return fail(lessonCount, sourceDegradedError(
			fmt.Errorf("parser: reconcile group identities: %w", err),
		))
	}
	if err = s.groupRepo.ClearPendingIdentityConflicts(ctx, ds.ID); err != nil {
		return fail(lessonCount, fmt.Errorf("%w: %w", ErrParserInfrastructure, err))
	}
	if remappedGroups > 0 {
		slog.Info(
			"parser: source group identifiers reconciled",
			"adapter", adapter.Name(),
			"groups", remappedGroups,
		)
	}
	baseline, err := s.snapshotRepo.Baseline(ctx, adapter.UniversityID(), ds.ID)
	if err != nil {
		return fail(lessonCount, fmt.Errorf("parser: load baseline: %w", err))
	}
	anomalies, publishable := evaluateSnapshot(payload, lessonCount, baseline, ds.QualityPolicy)
	status := domain.SnapshotStatusStaged
	if len(anomalies) > 0 {
		status = domain.SnapshotStatusQuarantined
	}
	snapshot := &domain.ParserSnapshot{
		ID:             uuid.NewString(),
		DataSourceID:   ds.ID,
		ParseLogID:     logID,
		Status:         status,
		Publishable:    publishable,
		GroupCount:     len(payload.Groups),
		LessonCount:    lessonCount,
		AnomalyReasons: anomalies,
		Payload:        payload,
	}
	if err = s.snapshotRepo.Create(ctx, snapshot); err != nil {
		return fail(lessonCount, fmt.Errorf("parser: stage snapshot: %w", err))
	}
	if status == domain.SnapshotStatusQuarantined {
		summary := anomalySummary(anomalies)
		slog.Warn("parser: snapshot quarantined", "module", "parser", "source_id", ds.ID, "parse_log_id", logID, "snapshot_id", snapshot.ID, "lessons", lessonCount, "reason", summary)
		if finalizeErr := s.parseLogRepo.FinalizeQuarantine(
			ctx, logID, ds.ID, lessonCount, summary,
			fmt.Sprintf("Снимок %s помещён в карантин: %s", snapshot.ID, summary),
		); finalizeErr != nil {
			return lessonCount, errors.Join(
				sourceDegradedError(fmt.Errorf("%w: snapshot=%s: %s", ErrSnapshotQuarantine, snapshot.ID, summary)),
				fmt.Errorf("%w: finalize quarantine: %w", ErrParserInfrastructure, finalizeErr),
			)
		}
		s.enqueueAdminAlert(ctx, "parser-quarantine:"+snapshot.ID, fmt.Sprintf(
			"🛡 Снимок расписания помещён в карантин\n\nИсточник: %s\nГрупп: %d\nЗанятий: %d\nПричины: %s\n\nПроверьте снимок в админ-панели.",
			adapter.Name(), snapshot.GroupCount, snapshot.LessonCount, truncate(summary, 1800),
		))
		return lessonCount, sourceDegradedError(
			fmt.Errorf("%w: snapshot=%s: %s", ErrSnapshotQuarantine, snapshot.ID, summary),
		)
	}
	if ds.LifecycleStatus != domain.ConnectorStatusActive {
		if finalizeErr := s.parseLogRepo.FinalizeAcceptedCandidate(ctx, logID, ds.ID, lessonCount); finalizeErr != nil {
			return lessonCount, fmt.Errorf("%w: finalize staged candidate: %w", ErrParserInfrastructure, finalizeErr)
		}
		slog.Info("parser: test snapshot staged",
			"adapter", adapter.Name(), "source", ds.ID, "snapshot", snapshot.ID,
			"groups", len(payload.Groups), "lessons", lessonCount,
		)
		return lessonCount, nil
	}

	if _, err = s.publishSnapshot(ctx, snapshot.ID, "", "Автоматическая публикация"); err != nil {
		return fail(lessonCount, fmt.Errorf("parser: publish snapshot %s: %w", snapshot.ID, err))
	}
	if pruneErr := s.snapshotRepo.Prune(ctx, ds.ID, snapshot.ID); pruneErr != nil {
		slog.Error("parser: prune snapshot history failed", "source", ds.ID, "err", pruneErr)
	}
	slog.Info("parser: data source run complete",
		"source_id", ds.ID,
		"parse_log_id", logID,
		"adapter", adapter.Name(),
		"groups", len(payload.Groups),
		"lessons", lessonCount,
		"snapshot", snapshot.ID,
		"elapsed", time.Since(startedAt),
	)
	return lessonCount, nil
}
