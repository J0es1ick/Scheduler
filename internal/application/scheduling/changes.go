package scheduling

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type ScheduleDiff struct {
	Added        int
	Removed      int
	AddedItems   []domain.Lesson
	RemovedItems []domain.Lesson
}

func (d ScheduleDiff) Changed() bool {
	return d.Added > 0 || d.Removed > 0
}

func CompareLessonSnapshots(before, after []domain.Lesson) ScheduleDiff {
	beforeSet := lessonFingerprintCounts(before)
	afterSet := lessonFingerprintCounts(after)
	var diff ScheduleDiff
	for fingerprint, count := range afterSet {
		if delta := count - beforeSet[fingerprint]; delta > 0 {
			diff.Added += delta
		}
	}
	for fingerprint, count := range beforeSet {
		if delta := count - afterSet[fingerprint]; delta > 0 {
			diff.Removed += delta
		}
	}
	remainingBefore := lessonFingerprintCounts(before)
	for _, lesson := range after {
		fingerprint := lessonFingerprint(lesson)
		if remainingBefore[fingerprint] > 0 {
			remainingBefore[fingerprint]--
			continue
		}
		diff.AddedItems = append(diff.AddedItems, lesson)
	}
	remainingAfter := lessonFingerprintCounts(after)
	for _, lesson := range before {
		fingerprint := lessonFingerprint(lesson)
		if remainingAfter[fingerprint] > 0 {
			remainingAfter[fingerprint]--
			continue
		}
		diff.RemovedItems = append(diff.RemovedItems, lesson)
	}
	return diff
}

func lessonFingerprintCounts(lessons []domain.Lesson) map[string]int {
	result := make(map[string]int, len(lessons))
	for _, lesson := range lessons {
		result[lessonFingerprint(lesson)]++
	}
	return result
}

func lessonFingerprint(lesson domain.Lesson) string {
	payload := struct {
		UniversityID string
		SemesterID   string
		DayOfWeek    int
		SpecialDate  string
		TimeStart    string
		TimeEnd      string
		WeekType     domain.WeekType
		Subject      string
		Type         domain.LessonType
		Teacher      string
		Room         string
		GroupID      string
		Subgroup     int
		ValidFrom    string
		ValidTo      string
		Recurrence   domain.RecurrenceRule
	}{
		UniversityID: lesson.UniversityID,
		SemesterID:   lesson.SemesterID,
		DayOfWeek:    lesson.DayOfWeek,
		SpecialDate:  fingerprintDate(lesson.SpecialDate),
		TimeStart:    lesson.TimeStart,
		TimeEnd:      lesson.TimeEnd,
		WeekType:     lesson.WeekType,
		Subject:      lesson.Subject,
		Type:         lesson.Type,
		Teacher:      lesson.Teacher,
		Room:         lesson.Room,
		GroupID:      lesson.GroupID,
		Subgroup:     lesson.Subgroup,
		ValidFrom:    fingerprintDate(lesson.ValidFrom),
		ValidTo:      fingerprintDate(lesson.ValidTo),
		Recurrence:   lesson.Recurrence,
	}
	encoded, _ := json.Marshal(payload)
	return string(encoded)
}

func fingerprintDate(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func ChangeSummary(diff ScheduleDiff) string {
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
