package scheduleview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func drawTitle(canvas *image.RGBA, request Request, from, to time.Time, faces *faces) {
	title := strings.TrimSpace(request.University + " · " + request.Group)
	title = strings.Trim(title, " ·")
	drawText(canvas, faces.title, textColor, 38, 53, title)
	period := from.Format("02.01.2006")
	if !sameDate(from, to) {
		period += " — " + to.Format("02.01.2006")
	}
	drawText(canvas, faces.body, mutedColor, 38, 91, period)
	drawLegend(canvas, faces, 38, 124)
}

func drawLegend(canvas *image.RGBA, faces *faces, x, y int) {
	items := []struct {
		label string
		type_ domain.LessonType
	}{
		{"Лекция", domain.LessonTypeLecture},
		{"Практика", domain.LessonTypePractice},
		{"Лабораторная", domain.LessonTypeLab},
		{"Семинар", domain.LessonTypeSeminar},
		{"Другое", domain.LessonTypeOther},
	}
	for _, item := range items {
		fillRect(canvas, image.Rect(x, y-18, x+18, y), lessonTypeColor(item.type_))
		strokeRect(canvas, image.Rect(x, y-18, x+18, y), lineColor, 1)
		drawText(canvas, faces.small, mutedColor, x+26, y-3, item.label)
		x += 42 + textWidth(faces.small, item.label)
	}
}

func lessonDetailsWithOptions(lesson domain.Lesson, showGroupNames bool, languages ...localization.Language) string {
	parts := make([]string, 0, 4)
	if showGroupNames && strings.TrimSpace(lesson.GroupName) != "" {
		parts = append(parts, localization.First(languages).Text("группа ")+lesson.GroupName)
	} else if strings.TrimSpace(lesson.Teacher) != "" {
		parts = append(parts, lesson.Teacher)
	}
	if strings.TrimSpace(lesson.Room) != "" {
		parts = append(parts, lesson.Room)
	}
	if lesson.Subgroup > 0 {
		parts = append(parts, fmt.Sprintf(localization.First(languages).Text("подгруппа %d"), lesson.Subgroup))
	}
	return strings.Join(parts, " · ")
}

func visualLessonDetails(lesson domain.Lesson, slot timeSlot) string {
	return visualLessonDetailsWithOptions(lesson, slot, false)
}

func visualLessonDetailsWithOptions(lesson domain.Lesson, slot timeSlot, showGroupNames bool, languages ...localization.Language) string {
	details := lessonDetailsWithOptions(lesson, showGroupNames, languages...)
	if visualTimeSlot(lesson, false) != slot {
		return strings.TrimSuffix(lesson.TimeStart+"–"+lesson.TimeEnd+" · "+details, " · ")
	}
	return details
}

func lessonTypeName(value domain.LessonType) string {
	switch value {
	case domain.LessonTypeLecture:
		return "лекция"
	case domain.LessonTypePractice:
		return "практика"
	case domain.LessonTypeLab:
		return "лабораторная"
	case domain.LessonTypeSeminar:
		return "семинар"
	case domain.LessonTypeExam:
		return "экзамен"
	case domain.LessonTypeCredit:
		return "зачёт"
	case domain.LessonTypeConsultation:
		return "консультация"
	default:
		return "занятие"
	}
}

func lessonTypeColor(value domain.LessonType) color.RGBA {
	switch value {
	case domain.LessonTypeLecture:
		return hex("eef7df")
	case domain.LessonTypePractice:
		return hex("faeaf2")
	case domain.LessonTypeLab:
		return hex("def4f5")
	case domain.LessonTypeSeminar:
		return hex("fff7d8")
	case domain.LessonTypeExam, domain.LessonTypeCredit:
		return hex("f9dfda")
	case domain.LessonTypeConsultation:
		return hex("eee8f8")
	default:
		return hex("eceae4")
	}
}
