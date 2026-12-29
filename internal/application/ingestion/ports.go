package ingestion

import (
	"context"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/groupidentity"
)

type Publication interface {
	PreviousEffectiveLessons() []domain.Lesson
	CompleteConnectorIngestion(ctx context.Context, runID, claimToken, status, parserSnapshotID string, groupCount, lessonCount int) error
	EffectiveLessonsByUniversity(ctx context.Context, universityID string) ([]domain.Lesson, error)
	EnqueueScheduleChange(ctx context.Context, eventID, groupID, source, summary string, lessons ...[]domain.Lesson) error
	EnqueueTeacherChanges(ctx context.Context, universityID string, changes map[string]string, lessons ...[]domain.Lesson) error
}

type PublicationHook func(context.Context, Publication) error

type DataSourceStore interface {
	ActiveDegradationCount(ctx context.Context) (int, error)
	GetDataSourceByID(ctx context.Context, id string) (*domain.DataSource, error)
	ListActiveDataSources(ctx context.Context) ([]*domain.DataSource, error)
	TryAcquireRunLock(ctx context.Context, dataSourceID string) (release func() error, acquired bool, err error)
}

type ParseLogStore interface {
	CreateParseLog(ctx context.Context, id string, dataSourceID string, status string, recordsFetched int, errorMessage string) (string, error)
	FailInterrupted(ctx context.Context, olderThan time.Duration) (int64, error)
	FinalizeAcceptedCandidate(ctx context.Context, logID, dataSourceID string, recordsFetched int) error
	FinalizeFailure(ctx context.Context, logID, dataSourceID string, recordsFetched int, errorMessage string) (int, time.Time, error)
	FinalizeQuarantine(ctx context.Context, logID, dataSourceID string, recordsFetched int, summary, sourceMessage string) error
	RunParserRetention(ctx context.Context) (bool, error)
}

type GroupStore interface {
	ClearPendingIdentityConflicts(ctx context.Context, dataSourceID string) error
	GetAllGroupsByUniversityID(ctx context.Context, universityID string) ([]domain.Group, error)
	GroupSourceIdentityMappings(ctx context.Context, dataSourceID string) (map[string]domain.GroupSourceIdentityMapping, error)
	RecordIdentityConflict(ctx context.Context, dataSourceID string, universityID string, conflict *groupidentity.ConflictError) error
}

type ParserSnapshotStore interface {
	ActivateConnectorWithSnapshot(ctx context.Context, connectorID, snapshotID, actorID, reviewNote string, hook PublicationHook, expectedCurrentSnapshot ...string) (*domain.ParserSnapshot, error)
	Approve(ctx context.Context, snapshotID, actorID, reviewNote string) (*domain.ParserSnapshot, error)
	Baseline(ctx context.Context, universityID, sourceID string) (*domain.SnapshotBaseline, error)
	Create(ctx context.Context, snapshot *domain.ParserSnapshot) error
	Get(ctx context.Context, id string) (*domain.ParserSnapshot, error)
	PreviousPublished(ctx context.Context, sourceID string) (*domain.ParserSnapshot, error)
	Prune(ctx context.Context, sourceID, keepID string) error
	PublishWithHook(ctx context.Context, snapshotID, actorID, reviewNote string, hook PublicationHook) (*domain.ParserSnapshot, error)
	Reject(ctx context.Context, id, actorID, note string) error
}

type NotificationStore interface {
	EnqueueAdminAlert(ctx context.Context, alertID, body string) error
}

type ParserDiagnosticStore interface {
	Create(ctx context.Context, diagnostic *domain.ParserDiagnostic) error
	Prune(ctx context.Context, retention time.Duration) error
}
