package scheduling

import (
	"context"
	"fmt"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type ScheduleService struct {
	scope        messenger.Scope
	personalRepo PersonalScheduleStore
	lessonRepo   LessonStore
	semesterRepo SemesterStore
	groupRepo    GroupStore
}

func NewScheduleService(
	scope messenger.Scope,
	lessonRepo LessonStore,
	semesterRepo SemesterStore,
	groupRepo GroupStore,
	personalRepo PersonalScheduleStore,
) *ScheduleService {
	return &ScheduleService{
		scope:        scope,
		personalRepo: personalRepo,
		lessonRepo:   lessonRepo,
		semesterRepo: semesterRepo,
		groupRepo:    groupRepo,
	}
}

func (s *ScheduleService) DisciplineNames(ctx context.Context, universityID string) ([]string, error) {
	if ok, err := s.scope.Allows(ctx, universityID); err != nil || !ok {
		return nil, err
	}
	return s.lessonRepo.GetDisciplineNames(ctx, universityID)
}

func (s *ScheduleService) GetScheduleForGroup(ctx context.Context, groupID string, date time.Time) ([]domain.Lesson, error) {
	group, err := s.groupRepo.GetActiveGroupByID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, fmt.Errorf("group not found")
	}
	if ok, err := s.scope.Allows(ctx, group.UniversityID); err != nil || !ok {
		return nil, err
	}
	lessons, err := s.lessonRepo.GetLessonsByGroupID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	return s.lessonsForDate(ctx, lessons, date)
}

func (s *ScheduleService) GetScheduleForGroupRange(ctx context.Context, groupID string, from, to time.Time) (map[time.Time][]domain.Lesson, error) {
	group, err := s.groupRepo.GetActiveGroupByID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, fmt.Errorf("group not found")
	}
	if ok, err := s.scope.Allows(ctx, group.UniversityID); err != nil || !ok {
		return nil, err
	}
	lessons, err := s.lessonRepo.GetLessonsByGroupID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	return s.lessonsForRange(ctx, lessons, from, to)
}

func (s *ScheduleService) GetScheduleForTeacher(ctx context.Context, universityID, teacherName string, date time.Time) ([]domain.Lesson, error) {
	if ok, err := s.scope.Allows(ctx, universityID); err != nil || !ok {
		return nil, err
	}
	lessons, err := s.lessonRepo.GetLessonsByTeacher(ctx, universityID, teacherName)
	if err != nil {
		return nil, err
	}
	return s.lessonsForDate(ctx, lessons, date)
}

func (s *ScheduleService) GetScheduleForTeacherRange(ctx context.Context, universityID, teacherName string, from, to time.Time) (map[time.Time][]domain.Lesson, error) {
	if ok, err := s.scope.Allows(ctx, universityID); err != nil || !ok {
		return nil, err
	}
	lessons, err := s.lessonRepo.GetLessonsByTeacher(ctx, universityID, teacherName)
	if err != nil {
		return nil, err
	}
	return s.lessonsForRange(ctx, lessons, from, to)
}

func (s *ScheduleService) GetScheduleForRoom(ctx context.Context, universityID, room string, date time.Time) ([]domain.Lesson, error) {
	if ok, err := s.scope.Allows(ctx, universityID); err != nil || !ok {
		return nil, err
	}
	lessons, err := s.lessonRepo.GetLessonsByRoom(ctx, universityID, room)
	if err != nil {
		return nil, err
	}
	return s.lessonsForDate(ctx, lessons, date)
}

func (s *ScheduleService) GetScheduleForRoomRange(ctx context.Context, universityID, room string, from, to time.Time) (map[time.Time][]domain.Lesson, error) {
	if ok, err := s.scope.Allows(ctx, universityID); err != nil || !ok {
		return nil, err
	}
	lessons, err := s.lessonRepo.GetLessonsByRoom(ctx, universityID, room)
	if err != nil {
		return nil, err
	}
	return s.lessonsForRange(ctx, lessons, from, to)
}

func (s *ScheduleService) GetAllLessonsForGroup(ctx context.Context, groupID string) ([]domain.Lesson, error) {
	if s.scope.Channel != "" {
		group, err := s.groupRepo.GetGroupByID(ctx, groupID)
		if err != nil || group == nil {
			return nil, err
		}
		if ok, err := s.scope.Allows(ctx, group.UniversityID); err != nil || !ok {
			return nil, err
		}
	}
	return s.lessonRepo.GetLessonsByGroupID(ctx, groupID)
}

func (s *ScheduleService) GetAllLessonsForUniversity(
	ctx context.Context,
	universityID string,
) ([]domain.Lesson, error) {
	if ok, err := s.scope.Allows(ctx, universityID); err != nil || !ok {
		return nil, err
	}
	return s.lessonRepo.GetLessonsByUniversityID(ctx, universityID)
}
