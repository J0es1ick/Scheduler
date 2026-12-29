package backoffice

import (
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

var ErrInvalidLesson = errors.New("некорректное правило повторения")

func ResolveRecurrence(lesson *LessonMutation, current *EditorLesson, start time.Time) error {
	if lesson.Recurrence == nil {
		if current != nil {
			if lesson.WeekType != current.WeekType || lesson.SemesterID != current.SemesterID {
				return fmt.Errorf("%w: при смене режима или семестра укажите правило явно", ErrInvalidLesson)
			}
			rule := current.Recurrence
			lesson.Recurrence = &rule
			return nil
		}
		lesson.Recurrence = &domain.RecurrenceRule{}
	}
	if current != nil && lesson.WeekType == current.WeekType && lesson.SemesterID == current.SemesterID && reflect.DeepEqual(*lesson.Recurrence, current.Recurrence) {
		return nil
	}
	rule := lesson.Recurrence
	if lesson.WeekType == "date" && !rule.IsZero() {
		return ErrInvalidLesson
	}
	if rule.IsZero() && (lesson.WeekType == "odd" || lesson.WeekType == "even") {
		week := 1
		if lesson.WeekType == "even" {
			week = 2
		}
		*rule = domain.RecurrenceRule{CycleLength: 2, CycleWeeks: []int{week}, AnchorDate: &start}
	}
	if rule.IsZero() {
		return nil
	}
	if rule.CycleLength < 2 || rule.CycleLength > 16 || len(rule.CycleWeeks) == 0 {
		return ErrInvalidLesson
	}
	if rule.AnchorDate == nil {
		rule.AnchorDate = &start
	}
	seen := map[int]bool{}
	for _, week := range rule.CycleWeeks {
		if week < 1 || week > rule.CycleLength || seen[week] {
			return ErrInvalidLesson
		}
		seen[week] = true
	}
	if lesson.WeekType == "odd" || lesson.WeekType == "even" {
		week := 1
		if lesson.WeekType == "even" {
			week = 2
		}
		if rule.CycleLength != 2 || len(rule.CycleWeeks) != 1 || rule.CycleWeeks[0] != week {
			return ErrInvalidLesson
		}
	}
	return nil
}
