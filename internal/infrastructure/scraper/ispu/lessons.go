package ispu

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func parseScheduleTable(doc *goquery.Document, gid, semesterID, scheduleLabel string) ([]domain.Lesson, error) {
	table := doc.Find("table#sheduleTable").First()
	if table.Length() == 0 {
		pageText := normalizeText(doc.Text())
		lowerText := strings.ToLower(pageText)
		for _, marker := range []string{
			"расписание отсутствует", "расписание не найдено", "занятий нет", "нет расписания",
		} {
			if strings.Contains(lowerText, marker) {
				return []domain.Lesson{}, nil
			}
		}
		digest := sha256.Sum256([]byte(pageText))
		preview := []rune(pageText)
		if len(preview) > 500 {
			preview = preview[:500]
		}
		return nil, source.NewDiagnosticError(
			fmt.Errorf("ispu schedule table #sheduleTable not found for group %s", gid),
			source.ResponseDiagnostic{
				Category: "markup_changed", Summary: "На странице ИГЭУ отсутствует ожидаемая таблица расписания",
				ResponseSize: len(pageText), ResponseSHA256: fmt.Sprintf("%x", digest[:]),
				ResponsePreview: string(preview), Retryable: false, StopBatch: true,
			},
		)
	}

	period, err := parseSchedulePeriod(doc.Text())
	var lessons []domain.Lesson
	if err == nil {
		lessons, err = parseScheduleGrid(table, period, gid, semesterID, isOneOffSchedule(scheduleLabel))
	}
	if err != nil {
		pageText := normalizeText(doc.Text())
		digest := sha256.Sum256([]byte(pageText))
		preview := []rune(pageText)
		if len(preview) > 500 {
			preview = preview[:500]
		}
		return nil, source.NewDiagnosticError(
			fmt.Errorf("ispu schedule table for group %s: %w", gid, err),
			source.ResponseDiagnostic{
				Category: "markup_changed", Summary: "Не удалось распознать таблицу или даты расписания ИГЭУ",
				ResponseSize: len(pageText), ResponseSHA256: fmt.Sprintf("%x", digest[:]),
				ResponsePreview: string(preview), Retryable: false, StopBatch: true,
			},
		)
	}
	return lessons, nil
}

func parseLessonText(text string) (string, domain.LessonType, string, string, bool) {
	text = normalizeText(text)
	if text == "" {
		return "", "", "", "", false
	}

	lessonType := domain.LessonTypeSeminar
	subject := text
	remainder := ""
	matches := reLessonMarker.FindAllStringSubmatchIndex(text, -1)
	if len(matches) > 0 {
		match := matches[len(matches)-1]
		marker := strings.ToLower(strings.ReplaceAll(text[match[2]:match[3]], " ", ""))
		lessonType = lessonTypeForMarker(marker)
		subject = strings.TrimSpace(text[:match[0]])
		remainder = strings.TrimSpace(text[match[1]:])
	}

	teacher, room := "", ""
	if remainder != "" {
		if match := reTeacherPrefix.FindStringSubmatch(remainder); match != nil {
			teacher = normalizeText(match[1])
			room = normalizeText(match[3])
		} else {
			room = remainder
		}
	} else if match := reTeacherTail.FindStringSubmatchIndex(subject); match != nil {
		teacher = normalizeText(subject[match[2]:match[3]])
		if match[6] >= 0 {
			room = normalizeText(subject[match[6]:match[7]])
		}
		subject = strings.TrimSpace(subject[:match[0]])
	}
	return subject, lessonType, teacher, room, subject != ""
}

func lessonTypeForMarker(marker string) domain.LessonType {
	switch marker {
	case "лек.", "лк.":
		return domain.LessonTypeLecture
	case "пр.", "пр.з.", "пз.":
		return domain.LessonTypePractice
	case "лаб.":
		return domain.LessonTypeLab
	case "конс.":
		return domain.LessonTypeConsultation
	case "экз.":
		return domain.LessonTypeExam
	case "зач.":
		return domain.LessonTypeCredit
	default:
		return domain.LessonTypeSeminar
	}
}

func isOneOffSchedule(label string) bool {
	label = strings.ToLower(normalizeText(label))
	for _, keyword := range []string{"экзам", "зач", "фзво", "сесси", "аттест"} {
		if strings.Contains(label, keyword) {
			return true
		}
	}
	return false
}

func parseTimeRange(text string) (string, string, bool) {
	match := reTime.FindStringSubmatch(normalizeText(text))
	if match == nil {
		return "", "", false
	}
	startHour, _ := strconv.Atoi(match[1])
	endHour, _ := strconv.Atoi(match[3])
	startMinute, _ := strconv.Atoi(match[2])
	endMinute, _ := strconv.Atoi(match[4])
	if startHour > 23 || endHour > 23 || startMinute > 59 || endMinute > 59 || startHour*60+startMinute >= endHour*60+endMinute {
		return "", "", false
	}
	return fmt.Sprintf("%02d:%s", startHour, match[2]), fmt.Sprintf("%02d:%s", endHour, match[4]), true
}

func lessonSortDate(lesson domain.Lesson) time.Time {
	if lesson.SpecialDate != nil {
		return *lesson.SpecialDate
	}
	if lesson.ValidFrom != nil {
		return *lesson.ValidFrom
	}
	return time.Time{}
}

func weekdayNumber(date time.Time) int {
	weekday := int(date.Weekday())
	if weekday == 0 {
		return 7
	}
	return weekday
}
