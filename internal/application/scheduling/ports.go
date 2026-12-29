package scheduling

import (
	"context"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type PersonalScheduleStore interface {
	ChannelTargets(ctx context.Context, userID string, includeInactive bool, channel string) ([]domain.PersonalTarget, error)
	Freshness(ctx context.Context, universityID string) (*domain.SourceFreshness, error)
	List(ctx context.Context, userID string) ([]domain.PersonalOverride, error)
	Notes(ctx context.Context, userID string) ([]domain.PersonalNote, error)
	NotificationTargets(ctx context.Context, userID string) ([]domain.PersonalTarget, error)
	PublicationRevision(ctx context.Context, universityID string) (string, error)
	ResolveReview(ctx context.Context, userID string, target domain.PersonalTarget, revision string, items []domain.PersonalOverride) error
	Save(ctx context.Context, item domain.PersonalOverride, expected int64, publication ...string) (*domain.PersonalOverride, error)
	SaveNote(ctx context.Context, item domain.PersonalNote, expected int64, rebind bool) (*domain.PersonalNote, error)
	Semester(ctx context.Context, id string) (*domain.Semester, error)
	Targets(ctx context.Context, userID string) ([]domain.PersonalTarget, error)
}

type LessonStore interface {
	GetDisciplineNames(ctx context.Context, universityID string) ([]string, error)
	GetLessonsByGroupID(ctx context.Context, groupID string) ([]domain.Lesson, error)
	GetLessonsByRoom(ctx context.Context, universityID string, room string) ([]domain.Lesson, error)
	GetLessonsByTeacher(ctx context.Context, universityID string, teacher string) ([]domain.Lesson, error)
	GetLessonsByUniversityID(ctx context.Context, universityID string) ([]domain.Lesson, error)
	GetTeacherNames(ctx context.Context, universityID string) ([]string, error)
	GetTimeSlots(ctx context.Context, universityID string, from, to time.Time) ([]domain.LessonTimeSlot, error)
}

type SemesterStore interface {
	GetSemestersByIDs(ctx context.Context, ids []string) ([]domain.Semester, error)
}

type GroupStore interface {
	GetActiveGroupByID(ctx context.Context, id string) (*domain.Group, error)
	GetGroupByID(ctx context.Context, id string) (*domain.Group, error)
}
