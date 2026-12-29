package ispu

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func mergeSubgroupPages(pages [][]domain.Lesson) []domain.Lesson {
	if len(pages) <= 1 {
		if len(pages) == 0 {
			return nil
		}
		return pages[0]
	}

	type occurrence struct {
		lesson    domain.Lesson
		subgroups map[int]bool
	}
	byKey := make(map[string]*occurrence)
	for subgroupIndex, lessons := range pages {
		seenOnPage := make(map[string]bool)
		for _, lesson := range lessons {
			key := lessonCoreKey(lesson)
			if seenOnPage[key] {
				continue
			}
			seenOnPage[key] = true
			item := byKey[key]
			if item == nil {
				item = &occurrence{lesson: lesson, subgroups: make(map[int]bool)}
				byKey[key] = item
			}
			item.subgroups[subgroupIndex+1] = true
		}
	}

	result := make([]domain.Lesson, 0, len(byKey))
	for _, item := range byKey {
		if len(item.subgroups) == len(pages) {
			item.lesson.Subgroup = 0
			result = append(result, item.lesson)
			continue
		}
		for subgroup := range item.subgroups {
			lesson := item.lesson
			lesson.Subgroup = subgroup
			result = append(result, lesson)
		}
	}
	return result
}

func deduplicateLessons(lessons []domain.Lesson) []domain.Lesson {
	seen := make(map[string]bool, len(lessons))
	result := make([]domain.Lesson, 0, len(lessons))
	for _, lesson := range lessons {
		key := lessonCoreKey(lesson) + "|" + strconv.Itoa(lesson.Subgroup)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, lesson)
	}
	return result
}

func lessonCoreKey(lesson domain.Lesson) string {
	specialDate := ""
	if lesson.SpecialDate != nil {
		specialDate = lesson.SpecialDate.Format("2006-01-02")
	}
	validFrom, validTo := "", ""
	if lesson.ValidFrom != nil {
		validFrom = lesson.ValidFrom.Format("2006-01-02")
	}
	if lesson.ValidTo != nil {
		validTo = lesson.ValidTo.Format("2006-01-02")
	}
	return strings.Join([]string{
		lesson.GroupID, strconv.Itoa(lesson.DayOfWeek), specialDate,
		lesson.TimeStart, lesson.TimeEnd, string(lesson.WeekType), lesson.Subject,
		string(lesson.Type), lesson.Teacher, lesson.Room, validFrom, validTo,
	}, "|")
}

func lessonStableID(lesson domain.Lesson) string {
	key := lessonCoreKey(lesson) + "|" + strconv.Itoa(lesson.Subgroup)
	hash := sha256.Sum256([]byte(key))
	return fmt.Sprintf("%x", hash[:12])
}
