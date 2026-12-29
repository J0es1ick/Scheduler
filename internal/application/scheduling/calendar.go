package scheduling

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/academicdate"
)

func (s *ScheduleService) lessonsForDate(ctx context.Context, lessons []domain.Lesson, date time.Time) ([]domain.Lesson, error) {
	date = academicdate.NormalizeDate(date)
	semesterCache, err := s.buildSemesterCacheForLessons(ctx, lessons)
	if err != nil {
		return nil, err
	}
	result := make([]domain.Lesson, 0)
	for _, lesson := range lessons {
		if lessonMatchesDate(lesson, date, semesterStart(semesterCache, lesson.SemesterID)) {
			result = append(result, lesson)
		}
	}
	sortLessons(result)
	return result, nil
}

func (s *ScheduleService) lessonsForRange(ctx context.Context, lessons []domain.Lesson, from, to time.Time) (map[time.Time][]domain.Lesson, error) {
	from = academicdate.NormalizeDate(from)
	to = academicdate.NormalizeDate(to)
	if to.Before(from) {
		return nil, fmt.Errorf("invalid schedule range")
	}
	semesterCache, err := s.buildSemesterCacheForLessons(ctx, lessons)
	if err != nil {
		return nil, err
	}
	result := make(map[time.Time][]domain.Lesson)
	for date := from; !date.After(to); date = date.AddDate(0, 0, 1) {
		for _, lesson := range lessons {
			if lessonMatchesDate(lesson, date, semesterStart(semesterCache, lesson.SemesterID)) {
				result[date] = append(result[date], lesson)
			}
		}
		sortLessons(result[date])
		if result[date] == nil {
			result[date] = []domain.Lesson{}
		}
	}
	return result, nil
}

func lessonMatchesDate(lesson domain.Lesson, date time.Time, fallbackSemesterStart *time.Time) bool {
	return LessonMatchesDate(lesson, date, fallbackSemesterStart)
}

func LessonMatchesDate(lesson domain.Lesson, date time.Time, fallbackSemesterStart *time.Time) bool {
	date = academicdate.NormalizeDate(date)
	if lesson.SpecialDate != nil {
		return academicdate.NormalizeDate(*lesson.SpecialDate).Equal(date)
	}
	if lesson.DayOfWeek != academicdate.Weekday(date) {
		return false
	}
	if lesson.ValidFrom != nil {
		validFrom := academicdate.NormalizeDate(*lesson.ValidFrom)
		if date.Before(validFrom) {
			return false
		}
	}
	if lesson.ValidTo != nil && date.After(academicdate.NormalizeDate(*lesson.ValidTo)) {
		return false
	}
	if !lesson.Recurrence.IsZero() {
		return lesson.Recurrence.Matches(date, fallbackSemesterStart)
	}

	switch lesson.WeekType {
	case domain.WeekTypeEvery:
		return true
	case domain.WeekTypeOdd, domain.WeekTypeEven:
		if lesson.ValidFrom != nil {
			validFrom := academicdate.NormalizeDate(*lesson.ValidFrom)
			days := int(date.Sub(validFrom).Hours() / 24)
			return days >= 0 && days%14 == 0
		}
		if fallbackSemesterStart != nil {
			weekType := academicdate.DetermineWeekType(date, *fallbackSemesterStart)
			return academicdate.MatchesWeekType(lesson.WeekType, weekType)
		}
		return false
	default:
		return false
	}
}

func semesterStart(cache map[string]*domain.Semester, semesterID string) *time.Time {
	semester := cache[semesterID]
	if semester == nil {
		return nil
	}
	return &semester.StartDate
}

func sortLessons(lessons []domain.Lesson) {
	sort.SliceStable(lessons, func(i, j int) bool {
		if lessons[i].TimeStart == lessons[j].TimeStart {
			return lessons[i].Subject < lessons[j].Subject
		}
		return lessons[i].TimeStart < lessons[j].TimeStart
	})
}

func (s *ScheduleService) buildSemesterCacheForLessons(ctx context.Context, lessons []domain.Lesson) (map[string]*domain.Semester, error) {
	unique := make(map[string]bool, len(lessons))
	for _, lesson := range lessons {
		if lesson.SemesterID != "" {
			unique[lesson.SemesterID] = true
		}
	}
	ids := make([]string, 0, len(unique))
	for id := range unique {
		ids = append(ids, id)
	}
	semesters, err := s.semesterRepo.GetSemestersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	cache := make(map[string]*domain.Semester, len(semesters))
	for i := range semesters {
		cache[semesters[i].ID] = &semesters[i]
	}
	return cache, nil
}
