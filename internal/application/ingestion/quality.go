package ingestion

import (
	"fmt"
	"math"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func evaluateSnapshot(
	payload domain.ScheduleSnapshot,
	lessonCount int,
	baseline *domain.SnapshotBaseline,
	policy domain.SourceQualityPolicy,
) ([]domain.SnapshotAnomaly, bool) {
	if policy == (domain.SourceQualityPolicy{}) {
		policy = domain.DefaultSourceQualityPolicy()
	}
	anomalies := make([]domain.SnapshotAnomaly, 0)
	publishable := true
	groupIDs := make(map[string]struct{}, len(payload.Groups))
	groupNames := make(map[string]struct{}, len(payload.Groups))
	lessonIDs := make(map[string]struct{}, lessonCount)
	emptyPreviouslyPopulated := 0

	for _, group := range payload.Groups {
		switch {
		case strings.TrimSpace(group.ID) == "":
			anomalies = append(anomalies, structuralAnomaly("group_id_empty", "У группы отсутствует идентификатор"))
			publishable = false
		case group.UniversityID != payload.UniversityID:
			anomalies = append(anomalies, structuralAnomaly("group_university_mismatch", "Группа относится к другому учебному заведению"))
			publishable = false
		}
		if _, exists := groupIDs[group.ID]; exists {
			anomalies = append(anomalies, structuralAnomaly("group_id_duplicate", "В снимке повторяется идентификатор группы "+group.ID))
			publishable = false
		}
		groupIDs[group.ID] = struct{}{}
		normalizedName := strings.ToLower(strings.TrimSpace(group.Name))
		if normalizedName == "" {
			anomalies = append(anomalies, structuralAnomaly("group_name_empty", "У группы отсутствует название"))
			publishable = false
		} else if _, exists := groupNames[normalizedName]; exists {
			anomalies = append(anomalies, structuralAnomaly("group_name_duplicate", "В снимке повторяется название группы "+group.Name))
			publishable = false
		}
		groupNames[normalizedName] = struct{}{}
		if baseline.LessonsByGroup[group.ID] > 0 && len(group.Lessons) == 0 {
			emptyPreviouslyPopulated++
		}
		for _, lesson := range group.Lessons {
			if reason := validateSnapshotLesson(lesson, group.ID, payload); reason != "" {
				anomalies = append(anomalies, structuralAnomaly("lesson_invalid", reason))
				publishable = false
			}
			if _, exists := lessonIDs[lesson.ID]; exists {
				anomalies = append(anomalies, structuralAnomaly("lesson_id_duplicate", "Повторяется идентификатор занятия "+lesson.ID))
				publishable = false
			}
			lessonIDs[lesson.ID] = struct{}{}
		}
	}

	if baseline.TrustedSnapshot != nil &&
		scheduleSnapshotsEquivalent(payload, *baseline.TrustedSnapshot) {
		return uniqueAnomalies(anomalies), publishable
	}

	if lessonCount == 0 && !policy.AllowEmpty {
		anomalies = append(anomalies, domain.SnapshotAnomaly{
			Code: "all_lessons_empty", Message: "Источник вернул пустое расписание для всех групп",
		})
	}
	if len(payload.Groups) < policy.MinimumGroups {
		anomalies = append(anomalies, domain.SnapshotAnomaly{
			Code: "minimum_groups", Message: fmt.Sprintf(
				"Количество групп %d меньше настроенного минимума %d", len(payload.Groups), policy.MinimumGroups,
			), Candidate: len(payload.Groups), Current: policy.MinimumGroups,
		})
	}
	if lessonCount < policy.MinimumLessons {
		anomalies = append(anomalies, domain.SnapshotAnomaly{
			Code: "minimum_lessons", Message: fmt.Sprintf(
				"Количество занятий %d меньше настроенного минимума %d", lessonCount, policy.MinimumLessons,
			), Candidate: lessonCount, Current: policy.MinimumLessons,
		})
	}
	if !baseline.HasExistingState {
		return uniqueAnomalies(anomalies), publishable
	}
	groupRatio := safeRatio(len(payload.Groups), baseline.GroupCount)
	lessonRatio := safeRatio(lessonCount, baseline.LessonCount)
	if baseline.GroupCount >= 10 && groupRatio < 1-policy.MaximumGroupDropRatio {
		anomalies = append(anomalies, ratioAnomaly(
			"group_count_drop", "Количество групп уменьшилось более чем на 30%",
			baseline.GroupCount, len(payload.Groups), groupRatio,
		))
	}
	if baseline.GroupCount >= 20 && groupRatio > 1+policy.MaximumGroupGrowthRatio {
		anomalies = append(anomalies, ratioAnomaly(
			"group_count_spike", "Количество групп выросло более чем на 80%",
			baseline.GroupCount, len(payload.Groups), groupRatio,
		))
	}
	if baseline.LessonCount >= 20 && lessonRatio < 1-policy.MaximumLessonDropRatio {
		anomalies = append(anomalies, ratioAnomaly(
			"lesson_count_drop", "Количество занятий уменьшилось более чем на 40%",
			baseline.LessonCount, lessonCount, lessonRatio,
		))
	}
	if baseline.LessonCount >= 20 && lessonRatio > 1+policy.MaximumLessonGrowthRatio {
		anomalies = append(anomalies, ratioAnomaly(
			"lesson_count_spike", "Количество занятий выросло более чем в два раза",
			baseline.LessonCount, lessonCount, lessonRatio,
		))
	}
	emptyLimit := int(math.Max(3, math.Ceil(float64(baseline.GroupCount)*0.10)))
	if emptyPreviouslyPopulated >= emptyLimit {
		anomalies = append(anomalies, domain.SnapshotAnomaly{
			Code:      "many_groups_became_empty",
			Message:   fmt.Sprintf("У %d ранее заполненных групп исчезло всё расписание", emptyPreviouslyPopulated),
			Current:   baseline.GroupCount,
			Candidate: emptyPreviouslyPopulated,
		})
	}
	return uniqueAnomalies(anomalies), publishable
}

func validateSnapshotLesson(
	lesson domain.Lesson,
	groupID string,
	payload domain.ScheduleSnapshot,
) string {
	switch {
	case strings.TrimSpace(lesson.ID) == "":
		return "У занятия отсутствует идентификатор"
	case lesson.GroupID != groupID:
		return "Занятие " + lesson.ID + " привязано к другой группе"
	case lesson.UniversityID != payload.UniversityID:
		return "Занятие " + lesson.ID + " относится к другому учебному заведению"
	case strings.TrimSpace(lesson.Subject) == "":
		return "У занятия " + lesson.ID + " отсутствует дисциплина"
	case strings.TrimSpace(lesson.TimeStart) == "" || strings.TrimSpace(lesson.TimeEnd) == "":
		return "У занятия " + lesson.ID + " не указано время"
	case lesson.ValidFrom != nil && lesson.ValidTo != nil && lesson.ValidFrom.After(*lesson.ValidTo):
		return "У занятия " + lesson.ID + " некорректный период действия"
	}
	switch lesson.WeekType {
	case domain.WeekTypeDate:
		if lesson.SpecialDate == nil {
			return "У разового занятия " + lesson.ID + " отсутствует дата"
		}
	case domain.WeekTypeEvery, domain.WeekTypeOdd, domain.WeekTypeEven:
		if lesson.DayOfWeek < 1 || lesson.DayOfWeek > 7 {
			return "У занятия " + lesson.ID + " некорректный день недели"
		}
	default:
		return "У занятия " + lesson.ID + " неизвестный тип недели"
	}
	return ""
}

func structuralAnomaly(code, message string) domain.SnapshotAnomaly {
	return domain.SnapshotAnomaly{Code: code, Message: message}
}

func ratioAnomaly(code, message string, current, candidate int, ratio float64) domain.SnapshotAnomaly {
	return domain.SnapshotAnomaly{
		Code: code, Message: message, Current: current, Candidate: candidate, Ratio: ratio,
	}
}

func safeRatio(candidate, current int) float64 {
	if current == 0 {
		if candidate == 0 {
			return 1
		}
		return math.Inf(1)
	}
	return float64(candidate) / float64(current)
}

func uniqueAnomalies(items []domain.SnapshotAnomaly) []domain.SnapshotAnomaly {
	seen := make(map[string]bool, len(items))
	result := make([]domain.SnapshotAnomaly, 0, len(items))
	for _, item := range items {
		key := item.Code + "\x00" + item.Message
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, item)
	}
	return result
}

func anomalySummary(items []domain.SnapshotAnomaly) string {
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, item.Message)
	}
	return strings.Join(parts, "; ")
}
