package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	connector "github.com/SchedulerTeam/Scheduler/connector/v1"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/repository"
	operationsrepo "github.com/SchedulerTeam/Scheduler/internal/repository/operations"
	"github.com/SchedulerTeam/Scheduler/internal/scraper"
	"github.com/SchedulerTeam/Scheduler/internal/snapshotconvert"
	"github.com/google/uuid"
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
	dataSourceRepo   *repository.DataSourceRepository
	parseLogRepo     *operationsrepo.ParseLogRepository
	groupRepo        *repository.GroupRepository
	scheduleSvc      *ScheduleService
	snapshotRepo     *repository.ParserSnapshotRepository
	notificationRepo *repository.NotificationRepository
	diagnosticRepo   *operationsrepo.ParserDiagnosticRepository
	adapters         map[string]scraper.SourceAdapter
	adapterFactories map[string]func(config string) (scraper.SourceAdapter, error)
}

func NewParserService(
	dataSourceRepo *repository.DataSourceRepository,
	parseLogRepo *operationsrepo.ParseLogRepository,
	groupRepo *repository.GroupRepository,
	scheduleSvc *ScheduleService,
	snapshotRepo *repository.ParserSnapshotRepository,
	notificationRepo *repository.NotificationRepository,
	diagnosticRepo *operationsrepo.ParserDiagnosticRepository,
) *ParserService {
	return &ParserService{
		dataSourceRepo:   dataSourceRepo,
		parseLogRepo:     parseLogRepo,
		groupRepo:        groupRepo,
		scheduleSvc:      scheduleSvc,
		snapshotRepo:     snapshotRepo,
		notificationRepo: notificationRepo,
		diagnosticRepo:   diagnosticRepo,
		adapters:         make(map[string]scraper.SourceAdapter),
		adapterFactories: make(map[string]func(string) (scraper.SourceAdapter, error)),
	}
}

func (s *ParserService) RegisterAdapter(adapterType string, adapter scraper.SourceAdapter) {
	s.adapters[adapterType] = adapter
}

func (s *ParserService) RegisterAdapterFactory(
	adapterType string,
	factory func(config string) (scraper.SourceAdapter, error),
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
	if provider, ok := adapter.(interface{ FullSnapshot() *connector.Snapshot }); ok && provider.FullSnapshot() != nil {
		payload, err = snapshotconvert.Convert(ds.ID, adapter.UniversityID(), *provider.FullSnapshot())
		if err != nil {
			return fail(lessonCount, err)
		}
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
	payload, remappedGroups, err := repository.CanonicalizeSnapshotGroupIDsWithMappings(
		payload, existingGroups, mappings,
	)
	if err != nil {
		var conflict *repository.GroupIdentityConflictError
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
		return nil, repository.ErrConnectorClaimLost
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
	payload, _, err = repository.CanonicalizeSnapshotGroupIDsWithMappings(payload, existingGroups, mappings)
	if err != nil {
		var conflict *repository.GroupIdentityConflictError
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
	var fencingHook repository.SnapshotPublicationHook
	if runID != "" {
		fencingHook = func(ctx context.Context, publication *repository.SnapshotPublication) error {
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
	if errors.Is(err, repository.ErrConnectorSuperseded) {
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

func (s *ParserService) PublishSnapshot(
	ctx context.Context,
	snapshotID, actorID, reviewNote string,
) (*domain.ParserSnapshot, error) {
	candidate, err := s.snapshotRepo.Get(ctx, snapshotID)
	if err != nil || candidate == nil {
		return candidate, err
	}
	release, acquired, err := s.dataSourceRepo.TryAcquireRunLock(ctx, candidate.DataSourceID)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("%w: %s", ErrDataSourceBusy, candidate.DataSourceID)
	}
	defer func() { _ = release() }()
	dataSource, err := s.dataSourceRepo.GetDataSourceByID(ctx, candidate.DataSourceID)
	if err != nil {
		return nil, err
	}
	if dataSource == nil {
		return nil, sql.ErrNoRows
	}
	if dataSource.LifecycleStatus != domain.ConnectorStatusActive {
		return s.snapshotRepo.Approve(ctx, snapshotID, actorID, reviewNote)
	}
	return s.publishSnapshot(ctx, snapshotID, actorID, reviewNote)
}

func (s *ParserService) ActivateConnector(
	ctx context.Context,
	connectorID, snapshotID, actorID, reviewNote string,
	expectedCurrentSnapshot ...string,
) (*domain.ParserSnapshot, error) {
	candidate, err := s.snapshotRepo.Get(ctx, snapshotID)
	if err != nil || candidate == nil {
		return candidate, err
	}
	release, acquired, err := s.dataSourceRepo.TryAcquireRunLock(ctx, candidate.DataSourceID)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("%w: %s", ErrDataSourceBusy, candidate.DataSourceID)
	}
	defer func() { _ = release() }()
	hook, err := s.snapshotPublicationHook(ctx, candidate)
	if err != nil {
		return nil, err
	}
	return s.snapshotRepo.ActivateConnectorWithSnapshot(
		ctx, connectorID, snapshotID, actorID, reviewNote, hook, expectedCurrentSnapshot...,
	)
}

func (s *ParserService) RejectSnapshot(
	ctx context.Context,
	snapshotID, actorID, reviewNote string,
) error {
	return s.snapshotRepo.Reject(ctx, snapshotID, actorID, reviewNote)
}

func (s *ParserService) RollbackSource(
	ctx context.Context,
	sourceID, actorID, reviewNote string,
) (*domain.ParserSnapshot, error) {
	release, acquired, err := s.dataSourceRepo.TryAcquireRunLock(ctx, sourceID)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, fmt.Errorf("%w: %s", ErrDataSourceBusy, sourceID)
	}
	defer func() { _ = release() }()
	previous, err := s.snapshotRepo.PreviousPublished(ctx, sourceID)
	if err != nil || previous == nil {
		return previous, err
	}
	return s.publishSnapshot(ctx, previous.ID, actorID, reviewNote)
}

func (s *ParserService) publishSnapshot(
	ctx context.Context,
	snapshotID, actorID, reviewNote string,
) (*domain.ParserSnapshot, error) {
	return s.publishSnapshotWithHook(ctx, snapshotID, actorID, reviewNote, nil)
}

func (s *ParserService) publishSnapshotWithHook(
	ctx context.Context,
	snapshotID, actorID, reviewNote string,
	extraHook repository.SnapshotPublicationHook,
) (*domain.ParserSnapshot, error) {
	candidate, err := s.snapshotRepo.Get(ctx, snapshotID)
	if err != nil || candidate == nil {
		return candidate, err
	}
	hook, err := s.snapshotPublicationHook(ctx, candidate)
	if err != nil {
		return nil, err
	}
	return s.snapshotRepo.PublishWithHook(
		ctx, snapshotID, actorID, reviewNote, combinePublicationHooks(hook, extraHook),
	)
}

func combinePublicationHooks(hooks ...repository.SnapshotPublicationHook) repository.SnapshotPublicationHook {
	return func(ctx context.Context, publication *repository.SnapshotPublication) error {
		for _, hook := range hooks {
			if hook == nil {
				continue
			}
			if err := hook(ctx, publication); err != nil {
				return err
			}
		}
		return nil
	}
}

func (s *ParserService) snapshotPublicationHook(
	_ context.Context,
	candidate *domain.ParserSnapshot,
) (repository.SnapshotPublicationHook, error) {
	var hook repository.SnapshotPublicationHook
	if s.notificationRepo != nil {
		hook = func(ctx context.Context, publication *repository.SnapshotPublication) error {
			beforeLessons := publication.PreviousEffectiveLessons()
			afterLessons, err := publication.EffectiveLessonsByUniversity(
				ctx, candidate.Payload.UniversityID,
			)
			if err != nil {
				return err
			}
			if err = publication.EnqueueTeacherChanges(ctx, candidate.Payload.UniversityID, TeacherChanges(beforeLessons, afterLessons), beforeLessons, afterLessons); err != nil {
				return err
			}
			groupIDs := make(map[string]struct{})
			for _, lesson := range beforeLessons {
				groupIDs[lesson.GroupID] = struct{}{}
			}
			for _, lesson := range afterLessons {
				groupIDs[lesson.GroupID] = struct{}{}
			}
			before := schedulesByGroup(groupIDs, beforeLessons)
			after := schedulesByGroup(groupIDs, afterLessons)
			for groupID := range groupIDs {
				diff := CompareLessonSnapshots(before[groupID], after[groupID])
				if !diff.Changed() {
					continue
				}
				if err = publication.EnqueueScheduleChange(
					ctx, uuid.NewString(), groupID, "parser", scheduleChangeSummary(diff), before[groupID], after[groupID],
				); err != nil {
					return err
				}
			}
			return nil
		}
	}
	return hook, nil
}

func schedulesByGroup(
	groupIDs map[string]struct{},
	lessons []domain.Lesson,
) map[string][]domain.Lesson {
	result := make(map[string][]domain.Lesson, len(groupIDs))
	for groupID := range groupIDs {
		result[groupID] = []domain.Lesson{}
	}
	for _, lesson := range lessons {
		result[lesson.GroupID] = append(result[lesson.GroupID], lesson)
	}
	return result
}

func (s *ParserService) enqueueAdminAlert(ctx context.Context, id, body string) {
	if s.notificationRepo == nil {
		return
	}
	if err := s.notificationRepo.EnqueueAdminAlert(ctx, id, body); err != nil {
		slog.Error("parser: enqueue admin alert failed", "id", id, "err", err)
	}
}

func buildScheduleSnapshot(
	universityID, semesterID, sourceID string,
	results []groupScheduleResult,
) (domain.ScheduleSnapshot, int) {
	payload := domain.ScheduleSnapshot{
		UniversityID: universityID,
		SemesterID:   semesterID,
		Groups:       make([]domain.SnapshotGroup, 0, len(results)),
	}
	total := 0
	for _, result := range results {
		externalID := strings.TrimSpace(result.group.ExternalID)
		if externalID == "" {
			externalID = result.group.ID
		}
		group := domain.SnapshotGroup{
			ID:           result.group.ID,
			ExternalID:   externalID,
			UniversityID: universityID,
			Name:         strings.TrimSpace(result.group.Name),
			Lessons:      result.lessons,
		}
		sort.Slice(group.Lessons, func(i, j int) bool {
			return sourceLessonOrderingKey(group.Lessons[i]) < sourceLessonOrderingKey(group.Lessons[j])
		})
		identityOccurrences := make(map[string]int)
		for i := range group.Lessons {
			lesson := &group.Lessons[i]
			lesson.UniversityID = universityID
			lesson.SemesterID = semesterID
			lesson.GroupID = group.ID
			lesson.SourceID = sourceID
			if lesson.ExternalID == "" {
				base := sourceLessonIdentityBase(*lesson)
				ordinal := identityOccurrences[base]
				identityOccurrences[base] = ordinal + 1
				digest := sha256.Sum256([]byte(fmt.Sprintf("%s#%d", base, ordinal)))
				lesson.ExternalID = "slot:" + hex.EncodeToString(digest[:16])
			}
			if lesson.ValidFrom != nil && (payload.StartDate.IsZero() || lesson.ValidFrom.Before(payload.StartDate)) {
				payload.StartDate = *lesson.ValidFrom
			}
			if lesson.ValidTo != nil && (payload.EndDate.IsZero() || lesson.ValidTo.After(payload.EndDate)) {
				payload.EndDate = *lesson.ValidTo
			}
		}
		total += len(group.Lessons)
		payload.Groups = append(payload.Groups, group)
	}
	now := time.Now()
	if payload.StartDate.IsZero() {
		payload.StartDate = now
	}
	if payload.EndDate.IsZero() {
		payload.EndDate = payload.StartDate
	}
	return payload, total
}

func sourceLessonOrderingKey(lesson domain.Lesson) string {
	validFrom := ""
	if lesson.ValidFrom != nil {
		validFrom = lesson.ValidFrom.Format(time.DateOnly)
	}
	validTo := ""
	if lesson.ValidTo != nil {
		validTo = lesson.ValidTo.Format(time.DateOnly)
	}
	return strings.Join([]string{
		sourceLessonIdentityBase(lesson), lesson.ExternalID, lesson.TimeEnd,
		string(lesson.Type), lesson.Subject, lesson.Teacher, lesson.Room,
		validFrom, validTo, lesson.ID,
	}, "\x00")
}

func sourceLessonIdentityBase(lesson domain.Lesson) string {
	specialDate := ""
	if lesson.SpecialDate != nil {
		specialDate = lesson.SpecialDate.Format(time.DateOnly)
	}
	recurrence, _ := json.Marshal(lesson.Recurrence)
	return fmt.Sprintf("%s|%s|%d|%s|%s|%s|%d|%s",
		lesson.SemesterID, lesson.GroupID, lesson.DayOfWeek, specialDate,
		lesson.TimeStart, lesson.WeekType, lesson.Subgroup, recurrence)
}

func evaluateSnapshot(
	payload domain.ScheduleSnapshot,
	lessonCount int,
	baseline *domain.SnapshotBaseline,
	policy domain.SourceQualityPolicy,
) ([]domain.SnapshotAnomaly, bool) {
	if policy == (domain.SourceQualityPolicy{}) {
		policy = domain.DefaultSourceQualityPolicy()
	}
	anomalies := make([]domain.SnapshotAnomaly, 0)
	publishable := true
	groupIDs := make(map[string]struct{}, len(payload.Groups))
	groupNames := make(map[string]struct{}, len(payload.Groups))
	lessonIDs := make(map[string]struct{}, lessonCount)
	emptyPreviouslyPopulated := 0

	for _, group := range payload.Groups {
		switch {
		case strings.TrimSpace(group.ID) == "":
			anomalies = append(anomalies, structuralAnomaly("group_id_empty", "У группы отсутствует идентификатор"))
			publishable = false
		case group.UniversityID != payload.UniversityID:
			anomalies = append(anomalies, structuralAnomaly("group_university_mismatch", "Группа относится к другому учебному заведению"))
			publishable = false
		}
		if _, exists := groupIDs[group.ID]; exists {
			anomalies = append(anomalies, structuralAnomaly("group_id_duplicate", "В снимке повторяется идентификатор группы "+group.ID))
			publishable = false
		}
		groupIDs[group.ID] = struct{}{}
		normalizedName := strings.ToLower(strings.TrimSpace(group.Name))
		if normalizedName == "" {
			anomalies = append(anomalies, structuralAnomaly("group_name_empty", "У группы отсутствует название"))
			publishable = false
		} else if _, exists := groupNames[normalizedName]; exists {
			anomalies = append(anomalies, structuralAnomaly("group_name_duplicate", "В снимке повторяется название группы "+group.Name))
			publishable = false
		}
		groupNames[normalizedName] = struct{}{}
		if baseline.LessonsByGroup[group.ID] > 0 && len(group.Lessons) == 0 {
			emptyPreviouslyPopulated++
		}
		for _, lesson := range group.Lessons {
			if reason := validateSnapshotLesson(lesson, group.ID, payload); reason != "" {
				anomalies = append(anomalies, structuralAnomaly("lesson_invalid", reason))
				publishable = false
			}
			if _, exists := lessonIDs[lesson.ID]; exists {
				anomalies = append(anomalies, structuralAnomaly("lesson_id_duplicate", "Повторяется идентификатор занятия "+lesson.ID))
				publishable = false
			}
			lessonIDs[lesson.ID] = struct{}{}
		}
	}

	if baseline.TrustedSnapshot != nil &&
		scheduleSnapshotsEquivalent(payload, *baseline.TrustedSnapshot) {
		return uniqueAnomalies(anomalies), publishable
	}

	if lessonCount == 0 && !policy.AllowEmpty {
		anomalies = append(anomalies, domain.SnapshotAnomaly{
			Code: "all_lessons_empty", Message: "Источник вернул пустое расписание для всех групп",
		})
	}
	if len(payload.Groups) < policy.MinimumGroups {
		anomalies = append(anomalies, domain.SnapshotAnomaly{
			Code: "minimum_groups", Message: fmt.Sprintf(
				"Количество групп %d меньше настроенного минимума %d", len(payload.Groups), policy.MinimumGroups,
			), Candidate: len(payload.Groups), Current: policy.MinimumGroups,
		})
	}
	if lessonCount < policy.MinimumLessons {
		anomalies = append(anomalies, domain.SnapshotAnomaly{
			Code: "minimum_lessons", Message: fmt.Sprintf(
				"Количество занятий %d меньше настроенного минимума %d", lessonCount, policy.MinimumLessons,
			), Candidate: lessonCount, Current: policy.MinimumLessons,
		})
	}
	if !baseline.HasExistingState {
		return uniqueAnomalies(anomalies), publishable
	}
	groupRatio := safeRatio(len(payload.Groups), baseline.GroupCount)
	lessonRatio := safeRatio(lessonCount, baseline.LessonCount)
	if baseline.GroupCount >= 10 && groupRatio < 1-policy.MaximumGroupDropRatio {
		anomalies = append(anomalies, ratioAnomaly(
			"group_count_drop", "Количество групп уменьшилось более чем на 30%",
			baseline.GroupCount, len(payload.Groups), groupRatio,
		))
	}
	if baseline.GroupCount >= 20 && groupRatio > 1+policy.MaximumGroupGrowthRatio {
		anomalies = append(anomalies, ratioAnomaly(
			"group_count_spike", "Количество групп выросло более чем на 80%",
			baseline.GroupCount, len(payload.Groups), groupRatio,
		))
	}
	if baseline.LessonCount >= 20 && lessonRatio < 1-policy.MaximumLessonDropRatio {
		anomalies = append(anomalies, ratioAnomaly(
			"lesson_count_drop", "Количество занятий уменьшилось более чем на 40%",
			baseline.LessonCount, lessonCount, lessonRatio,
		))
	}
	if baseline.LessonCount >= 20 && lessonRatio > 1+policy.MaximumLessonGrowthRatio {
		anomalies = append(anomalies, ratioAnomaly(
			"lesson_count_spike", "Количество занятий выросло более чем в два раза",
			baseline.LessonCount, lessonCount, lessonRatio,
		))
	}
	emptyLimit := int(math.Max(3, math.Ceil(float64(baseline.GroupCount)*0.10)))
	if emptyPreviouslyPopulated >= emptyLimit {
		anomalies = append(anomalies, domain.SnapshotAnomaly{
			Code:      "many_groups_became_empty",
			Message:   fmt.Sprintf("У %d ранее заполненных групп исчезло всё расписание", emptyPreviouslyPopulated),
			Current:   baseline.GroupCount,
			Candidate: emptyPreviouslyPopulated,
		})
	}
	return uniqueAnomalies(anomalies), publishable
}

func validateSnapshotLesson(
	lesson domain.Lesson,
	groupID string,
	payload domain.ScheduleSnapshot,
) string {
	switch {
	case strings.TrimSpace(lesson.ID) == "":
		return "У занятия отсутствует идентификатор"
	case lesson.GroupID != groupID:
		return "Занятие " + lesson.ID + " привязано к другой группе"
	case lesson.UniversityID != payload.UniversityID:
		return "Занятие " + lesson.ID + " относится к другому учебному заведению"
	case strings.TrimSpace(lesson.Subject) == "":
		return "У занятия " + lesson.ID + " отсутствует дисциплина"
	case strings.TrimSpace(lesson.TimeStart) == "" || strings.TrimSpace(lesson.TimeEnd) == "":
		return "У занятия " + lesson.ID + " не указано время"
	case lesson.ValidFrom != nil && lesson.ValidTo != nil && lesson.ValidFrom.After(*lesson.ValidTo):
		return "У занятия " + lesson.ID + " некорректный период действия"
	}
	switch lesson.WeekType {
	case domain.WeekTypeDate:
		if lesson.SpecialDate == nil {
			return "У разового занятия " + lesson.ID + " отсутствует дата"
		}
	case domain.WeekTypeEvery, domain.WeekTypeOdd, domain.WeekTypeEven:
		if lesson.DayOfWeek < 1 || lesson.DayOfWeek > 7 {
			return "У занятия " + lesson.ID + " некорректный день недели"
		}
	default:
		return "У занятия " + lesson.ID + " неизвестный тип недели"
	}
	return ""
}

func structuralAnomaly(code, message string) domain.SnapshotAnomaly {
	return domain.SnapshotAnomaly{Code: code, Message: message}
}

func ratioAnomaly(code, message string, current, candidate int, ratio float64) domain.SnapshotAnomaly {
	return domain.SnapshotAnomaly{
		Code: code, Message: message, Current: current, Candidate: candidate, Ratio: ratio,
	}
}

func safeRatio(candidate, current int) float64 {
	if current == 0 {
		if candidate == 0 {
			return 1
		}
		return math.Inf(1)
	}
	return float64(candidate) / float64(current)
}

func uniqueAnomalies(items []domain.SnapshotAnomaly) []domain.SnapshotAnomaly {
	seen := make(map[string]bool, len(items))
	result := make([]domain.SnapshotAnomaly, 0, len(items))
	for _, item := range items {
		key := item.Code + "\x00" + item.Message
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, item)
	}
	return result
}

func anomalySummary(items []domain.SnapshotAnomaly) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, item.Message)
	}
	return strings.Join(parts, "; ")
}

func scheduleChangeSummary(diff ScheduleDiff) string {
	modified := min(diff.Added, diff.Removed)
	added := diff.Added - modified
	removed := diff.Removed - modified
	parts := make([]string, 0, 3)
	if modified > 0 {
		parts = append(parts, fmt.Sprintf("изменено: %d", modified))
	}
	if added > 0 {
		parts = append(parts, fmt.Sprintf("добавлено: %d", added))
	}
	if removed > 0 {
		parts = append(parts, fmt.Sprintf("удалено: %d", removed))
	}
	summary := "Расписание обновлено — " + strings.Join(parts, ", ") + "."
	for _, lesson := range diff.AddedItems[:min(3, len(diff.AddedItems))] {
		summary += "\n+ " + lessonChangeLabel(lesson)
	}
	for _, lesson := range diff.RemovedItems[:min(3, len(diff.RemovedItems))] {
		summary += "\n− " + lessonChangeLabel(lesson)
	}
	if len(diff.AddedItems)+len(diff.RemovedItems) > 6 {
		summary += "\nОстальные изменения видны в актуальном расписании."
	}
	return summary
}

func lessonChangeLabel(lesson domain.Lesson) string {
	day := map[int]string{1: "Пн", 2: "Вт", 3: "Ср", 4: "Чт", 5: "Пт", 6: "Сб", 7: "Вс"}[lesson.DayOfWeek]
	if lesson.SpecialDate != nil {
		day = lesson.SpecialDate.Format("02.01")
	}
	return fmt.Sprintf("%s %s–%s · %s", day, lesson.TimeStart, lesson.TimeEnd, lesson.Subject)
}

type groupScheduleResult struct {
	group   domain.Group
	lessons []domain.Lesson
	err     error
}

type scheduleDiagnosticAggregate struct {
	Diagnostic   scraper.ResponseDiagnostic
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
	adapter scraper.SourceAdapter,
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
			diagnostic, ok := scraper.ExtractResponseDiagnostic(result.err)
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
	adapter scraper.SourceAdapter,
	groupID string,
) ([]domain.Lesson, error) {
	var lastErr error
	for attempt := 1; attempt <= scheduleFetchAttempts; attempt++ {
		lessons, err := adapter.FetchSchedule(ctx, groupID)
		if err == nil {
			return lessons, nil
		}
		lastErr = err
		if diagnostic, ok := scraper.ExtractResponseDiagnostic(err); ok &&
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

func diagnosticKey(diagnostic scraper.ResponseDiagnostic) string {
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

func truncate(value string, maximum int) string {
	if len(value) <= maximum {
		return value
	}
	return value[:maximum] + "…"
}
