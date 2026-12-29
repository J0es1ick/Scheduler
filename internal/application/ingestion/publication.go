package ingestion

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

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
		return nil, domain.ErrNotFound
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
	extraHook PublicationHook,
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

func combinePublicationHooks(hooks ...PublicationHook) PublicationHook {
	return func(ctx context.Context, publication Publication) error {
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
) (PublicationHook, error) {
	var hook PublicationHook
	if s.notificationRepo != nil {
		hook = func(ctx context.Context, publication Publication) error {
			beforeLessons := publication.PreviousEffectiveLessons()
			afterLessons, err := publication.EffectiveLessonsByUniversity(
				ctx, candidate.Payload.UniversityID,
			)
			if err != nil {
				return err
			}
			if err = publication.EnqueueTeacherChanges(ctx, candidate.Payload.UniversityID, scheduling.TeacherChanges(beforeLessons, afterLessons), beforeLessons, afterLessons); err != nil {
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
				diff := scheduling.CompareLessonSnapshots(before[groupID], after[groupID])
				if !diff.Changed() {
					continue
				}
				if err = publication.EnqueueScheduleChange(
					ctx, uuid.NewString(), groupID, "parser", scheduling.ChangeSummary(diff), before[groupID], after[groupID],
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
