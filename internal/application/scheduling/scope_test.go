package scheduling_test

import (
	"context"
	"testing"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type groups struct{}

func (groups) GetActiveGroupByID(ctx context.Context, id string) (*domain.Group, error) {
	return (groups{}).GetGroupByID(ctx, id)
}
func (groups) GetGroupByID(_ context.Context, id string) (*domain.Group, error) {
	return &domain.Group{ID: id, UniversityID: "first"}, nil
}

type semesters struct{}

func (semesters) GetSemestersByIDs(context.Context, []string) ([]domain.Semester, error) {
	return nil, nil
}

type catalogAccess struct {
	messenger.Reader
}

func (catalogAccess) Allows(_ context.Context, channel, university string) (bool, error) {
	return channel == messenger.Telegram && university == "first", nil
}

type lessonReader struct {
	scheduling.LessonStore
	reads int
}

func (r *lessonReader) GetLessonsByGroupID(context.Context, string) ([]domain.Lesson, error) {
	r.reads++
	return nil, nil
}

func TestChannelAccessIsCheckedBeforeReadingLessons(t *testing.T) {
	store := &lessonReader{}
	scope := messenger.Scope{Reader: catalogAccess{}, Channel: messenger.Max}
	restricted := scheduling.NewScheduleService(scope, store, semesters{}, groups{}, nil)
	scope.Channel = messenger.Telegram
	allowed := scheduling.NewScheduleService(scope, store, semesters{}, groups{}, nil)

	day := time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		schedule  *scheduling.ScheduleService
		wantReads int
	}{{restricted, 0}, {allowed, 1}, {restricted, 1}} {
		_, err := tc.schedule.GetScheduleForGroup(t.Context(), "test", day)
		if err != nil || store.reads != tc.wantReads {
			t.Fatalf("reads %d, want %d, error %v", store.reads, tc.wantReads, err)
		}
	}
}
