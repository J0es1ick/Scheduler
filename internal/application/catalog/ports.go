package catalog

import (
	"context"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type GroupStore interface {
	FindActiveByName(ctx context.Context, universityID string, name string) ([]domain.Group, error)
	GetActiveGroupByToken(ctx context.Context, token string) (*domain.Group, error)
	GetGroupByID(ctx context.Context, id string) (*domain.Group, error)
	GetGroupByName(ctx context.Context, universityID string, name string) (*domain.Group, error)
	GetGroupsByUniversityID(ctx context.Context, universityID string) ([]domain.Group, error)
}

type SemesterStore interface {
	CreateSemester(ctx context.Context, id, universityID, name string, startDate, endDate time.Time) (string, error)
	GetSemesterByDate(ctx context.Context, universityID string, date time.Time) (*domain.Semester, error)
	UpsertSemester(ctx context.Context, id, universityID, name string, startDate, endDate time.Time) error
}

type UniversityStore interface {
	GetAllUniversities(ctx context.Context) ([]domain.University, error)
	GetSourceFreshness(ctx context.Context, universityID string) (*domain.SourceFreshness, error)
	GetUniversityByID(ctx context.Context, id string) (*domain.University, error)
}
