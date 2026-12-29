package scheduletext

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/academicdate"
)

var weekdayNames = []string{"", "Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота", "Воскресенье"}

func Period(from time.Time, daysCount int) string {
	if daysCount == 1 {
		return "Дата: " + from.Format("02.01.2006")
	}
	to := from.AddDate(0, 0, daysCount-1)
	label := "Период"
	if daysCount == 7 {
		label = "Неделя"
	} else if daysCount == 14 {
		label = "Две недели"
	}
	return fmt.Sprintf("%s: %s–%s", label, from.Format("02.01.2006"), to.Format("02.01.2006"))
}

func PeriodHTML(from time.Time, daysCount int) string {
	return "<b>" + html.EscapeString(Period(from, daysCount)) + "</b>"
}

func Day(day dto.DaySchedule, showGroupNames bool) string {
	wd := academicdate.Weekday(day.Date)
	header := fmt.Sprintf("<i>%s, %s</i>\n", weekdayNames[wd], day.Date.Format("02.01.2006"))

	if len(day.Lessons) == 0 {
		return header + "Занятий нет.\n"
	}

	var sb strings.Builder
	sb.WriteString(header)
	for _, l := range day.Lessons {
		subgroup := ""
		if l.Subgroup > 0 {
			subgroup = fmt.Sprintf(", подгруппа %d", l.Subgroup)
		}
		details := make([]string, 0, 3)
		if showGroupNames && strings.TrimSpace(l.GroupName) != "" {
			details = append(details, "группа "+html.EscapeString(l.GroupName))
		}
		if strings.TrimSpace(l.Teacher) != "" {
			details = append(details, html.EscapeString(l.Teacher))
		}
		if strings.TrimSpace(l.Room) != "" {
			details = append(details, html.EscapeString(l.Room))
		}
		sb.WriteString(fmt.Sprintf(
			"%s–%s · <b>%s</b>\n<i>%s%s</i>\n",
			l.TimeStart, l.TimeEnd,
			html.EscapeString(l.Subject), lessonTypeLabel(l.Type), html.EscapeString(subgroup),
		))
		if len(details) > 0 {
			sb.WriteString("  " + strings.Join(details, " · ") + "\n")
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func lessonTypeLabel(lessonType domain.LessonType) string {
	switch lessonType {
	case domain.LessonTypeLecture:
		return "лекция"
	case domain.LessonTypePractice:
		return "практика"
	case domain.LessonTypeLab:
		return "лабораторная"
	case domain.LessonTypeExam:
		return "экзамен"
	case domain.LessonTypeCredit:
		return "зачёт"
	case domain.LessonTypeConsultation:
		return "консультация"
	case domain.LessonTypeOther:
		return "занятие"
	default:
		return "семинар"
	}
}

func Days(
	days []dto.DaySchedule,
	showGroupNames bool,
	from time.Time,
	daysCount int,
) string {
	if daysCount == 14 {
		boundary := from.AddDate(0, 0, 7)
		return formatScheduleWeekSection("Первая неделя", days, showGroupNames, func(day dto.DaySchedule) bool {
			return day.Date.Before(boundary)
		}) + formatScheduleWeekSection("Вторая неделя", days, showGroupNames, func(day dto.DaySchedule) bool {
			return !day.Date.Before(boundary)
		})
	}
	var full strings.Builder
	for _, day := range days {
		full.WriteString(Day(day, showGroupNames))
		full.WriteString("\n")
	}
	return full.String()
}

func formatScheduleWeekSection(
	title string,
	days []dto.DaySchedule,
	showGroupNames bool,
	include func(dto.DaySchedule) bool,
) string {
	var section strings.Builder
	section.WriteString("<b>" + title + "</b>\n\n")
	written := false
	for _, day := range days {
		if !include(day) {
			continue
		}
		written = true
		section.WriteString(Day(day, showGroupNames))
		section.WriteString("\n")
	}
	if !written {
		section.WriteString("Занятий нет.\n\n")
	}
	return section.String()
}
