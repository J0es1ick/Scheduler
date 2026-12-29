package ingestion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/groupidentity"
)

func (s *ParserService) IngestExternalSnapshot(
	ctx context.Context,
	dataSourceID string,
	payload domain.ScheduleSnapshot,
) (*domain.ParserSnapshot, error) {
	return s.ingestExternalSnapshot(ctx, dataSourceID, payload, "", "")
}

func (s *ParserService) IngestClaimedExternalSnapshot(
	ctx context.Context,
	dataSourceID string,
	payload domain.ScheduleSnapshot,
	runID, claimToken string,
) (*domain.ParserSnapshot, error) {
	if runID == "" || claimToken == "" {
		return nil, domain.ErrConnectorClaimLost
	}
	return s.ingestExternalSnapshot(ctx, dataSourceID, payload, runID, claimToken)
}

func (s *ParserService) ingestExternalSnapshot(
	ctx context.Context,
	dataSourceID string,
	payload domain.ScheduleSnapshot,
	runID, claimToken string,
) (*domain.ParserSnapshot, error) {
	release, acquired, err := s.dataSourceRepo.TryAcquireRunLock(ctx, dataSourceID)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("%w: %s", ErrDataSourceBusy, dataSourceID)
	}
	defer func() { _ = release() }()

	ds, err := s.dataSourceRepo.GetDataSourceByID(ctx, dataSourceID)
	if err != nil {
		return nil, err
	}
	if ds == nil || ds.AdapterType != "external_push" {
		return nil, fmt.Errorf("parser: external data source %s not found", dataSourceID)
	}
	if ds.LifecycleStatus == domain.ConnectorStatusArchived ||
		ds.LifecycleStatus == domain.ConnectorStatusSuspended {
		return nil, fmt.Errorf("parser: external data source %s is %s", dataSourceID, ds.LifecycleStatus)
	}
	logID := uuid.NewString()
	if _, err = s.parseLogRepo.CreateParseLog(ctx, logID, ds.ID, "running", 0, ""); err != nil {
		return nil, err
	}
	recordsFetched := 0
	fail := func(runErr error) (*domain.ParserSnapshot, error) {
		message := truncate(runErr.Error(), 4000)
		if _, _, finalizeErr := s.parseLogRepo.FinalizeFailure(
			ctx, logID, ds.ID, recordsFetched, message,
		); finalizeErr != nil {
			return nil, errors.Join(runErr,
				fmt.Errorf("%w: finalize connector failure: %w", ErrParserInfrastructure, finalizeErr))
		}
		return nil, runErr
	}
	if payload.UniversityID != ds.UniversityID {
		return fail(fmt.Errorf(
			"parser: connector university %s does not match source university %s",
			payload.UniversityID, ds.UniversityID,
		))
	}
	lessonCount := 0
	for groupIndex := range payload.Groups {
		group := &payload.Groups[groupIndex]
		group.UniversityID = payload.UniversityID
		for lessonIndex := range group.Lessons {
			lesson := &group.Lessons[lessonIndex]
			lesson.UniversityID = payload.UniversityID
			lesson.SemesterID = payload.SemesterID
			lesson.GroupID = group.ID
			lesson.SourceID = ds.ID
			lessonCount++
		}
	}
	recordsFetched = lessonCount
	existingGroups, err := s.groupRepo.GetAllGroupsByUniversityID(ctx, payload.UniversityID)
	if err != nil {
		return fail(fmt.Errorf("parser: load existing group identities: %w", err))
	}
	mappings, err := s.groupRepo.GroupSourceIdentityMappings(ctx, ds.ID)
	if err != nil {
		return fail(fmt.Errorf("parser: load group identity mappings: %w", err))
	}
	payload, _, err = groupidentity.CanonicalizeSnapshotGroupIDsWithMappings(payload, existingGroups, mappings)
	if err != nil {
		var conflict *groupidentity.ConflictError
		if errors.As(err, &conflict) {
			if recordErr := s.groupRepo.RecordIdentityConflict(
				ctx, ds.ID, payload.UniversityID, conflict,
			); recordErr != nil {
				return fail(fmt.Errorf(
					"%w: persist group identity conflict: %w", ErrParserInfrastructure, recordErr,
				))
			}
		}
		return fail(fmt.Errorf("parser: reconcile group identities: %w", err))
	}
	if err = s.groupRepo.ClearPendingIdentityConflicts(ctx, ds.ID); err != nil {
		return fail(fmt.Errorf("%w: %w", ErrParserInfrastructure, err))
	}
	baseline, err := s.snapshotRepo.Baseline(ctx, payload.UniversityID, ds.ID)
	if err != nil {
		return fail(fmt.Errorf("parser: load baseline: %w", err))
	}
	anomalies, publishable := evaluateSnapshot(payload, lessonCount, baseline, ds.QualityPolicy)
	status := domain.SnapshotStatusStaged
	if len(anomalies) > 0 {
		status = domain.SnapshotStatusQuarantined
	}
	snapshot := &domain.ParserSnapshot{
		ID: uuid.NewString(), DataSourceID: ds.ID, ParseLogID: logID,
		Status: status, Publishable: publishable,
		GroupCount: len(payload.Groups), LessonCount: lessonCount,
		AnomalyReasons: anomalies, Payload: payload,
	}
	if err = s.snapshotRepo.Create(ctx, snapshot); err != nil {
		return fail(fmt.Errorf("parser: stage connector snapshot: %w", err))
	}
	if status == domain.SnapshotStatusQuarantined {
		summary := anomalySummary(anomalies)
		if finalizeErr := s.parseLogRepo.FinalizeQuarantine(
			ctx, logID, ds.ID, lessonCount, summary,
			"Внешний снимок помещён в карантин: "+summary,
		); finalizeErr != nil {
			return nil, fmt.Errorf("%w: finalize connector quarantine: %w", ErrParserInfrastructure, finalizeErr)
		}
		return snapshot, nil
	}
	if ds.LifecycleStatus != domain.ConnectorStatusActive {
		if finalizeErr := s.parseLogRepo.FinalizeAcceptedCandidate(ctx, logID, ds.ID, lessonCount); finalizeErr != nil {
			return nil, fmt.Errorf("%w: finalize connector candidate: %w", ErrParserInfrastructure, finalizeErr)
		}
		return snapshot, nil
	}
	var fencingHook PublicationHook
	if runID != "" {
		fencingHook = func(ctx context.Context, publication Publication) error {
			return publication.CompleteConnectorIngestion(
				ctx, runID, claimToken, domain.IngestionStatusPublished,
				snapshot.ID, snapshot.GroupCount, snapshot.LessonCount,
			)
		}
	}
	published, err := s.publishSnapshotWithHook(
		ctx, snapshot.ID, "connector:"+dataSourceID,
		"Автоматическая публикация внешнего коннектора", fencingHook,
	)
	if errors.Is(err, domain.ErrConnectorSuperseded) {
		if finishErr := s.parseLogRepo.FinalizeAcceptedCandidate(ctx, logID, ds.ID, lessonCount); finishErr != nil {
			return nil, finishErr
		}
		return nil, err
	}
	if err != nil {
		return fail(fmt.Errorf("parser: publish connector snapshot: %w", err))
	}
	if pruneErr := s.snapshotRepo.Prune(ctx, ds.ID, snapshot.ID); pruneErr != nil {
		slog.Error("parser: prune snapshot history failed", "source", ds.ID, "err", pruneErr)
	}
	return published, nil
}
