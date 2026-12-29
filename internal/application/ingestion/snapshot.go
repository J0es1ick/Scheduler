package ingestion

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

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
