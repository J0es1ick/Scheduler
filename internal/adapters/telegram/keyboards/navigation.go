package keyboards

import (
	"fmt"
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/domain/scheduleid"
)

func ScheduleDayNavigation(date time.Time, groupName string, groupChat bool, groupID string, reference ...string) *tgbotapi.ReplyMarkup {
	token := firstArgument(reference)
	if token == "" {
		token = scheduleGroupToken(groupID)
	}
	return scheduleDayNavigation(date, "Группа: "+groupName, "open_schedule_group", groupChat, groupID != "", token)
}

func TeacherScheduleDayNavigation(date time.Time, teacherName, reference string) *tgbotapi.ReplyMarkup {
	return scheduleDayNavigation(date, "Преподаватель: "+teacherName, "search_teacher_again", false, true, reference)
}

func scheduleDayNavigation(
	date time.Time,
	targetLabel string,
	targetAction string,
	groupChat bool,
	canExport bool,
	token string,
) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	today := time.Now().In(date.Location())
	if groupChat {
		targetLabel = "Настройки чата"
	}
	rows := []tgbotapi.Row{
		menu.Row(
			menu.Data("←", "schedule_date", date.AddDate(0, 0, -1).Format("2006-01-02"), token),
			menu.Data("Сегодня", "schedule_date", today.Format("2006-01-02"), token),
			menu.Data("→", "schedule_date", date.AddDate(0, 0, 1).Format("2006-01-02"), token),
		),
		menu.Row(
			menu.Data("Неделя", "schedule_week", date.Format("2006-01-02"), "7", token),
			menu.Data(
				"Выбрать дату",
				"open_calendar",
				date.Format("2006-01"),
				"d",
				date.Format("2006-01-02"),
				"1",
				token,
			),
		),
	}
	if canExport {
		rows = append(rows, menu.Row(menu.Data(
			"Скачать расписание",
			"open_schedule_exports",
			token,
			date.Format("2006-01-02"),
			"1",
		)))
	}
	if groupChat {
		rows = append(rows, menu.Row(menu.Data(targetLabel, "open_schedule_group")))
	} else {
		rows = append(rows, menu.Row(
			menu.Data(targetLabel, targetAction, token),
			menu.Data("Главное меню", "open_main_menu"),
		))
	}
	menu.Inline(rows...)
	return menu
}

func ScheduleWeekNavigation(from time.Time, groupName string, groupChat bool, groupID string, daysCount int, reference ...string) *tgbotapi.ReplyMarkup {
	token := firstArgument(reference)
	if token == "" {
		token = scheduleGroupToken(groupID)
	}
	return scheduleWeekNavigation(from, "Группа: "+groupName, "open_schedule_group", groupChat, groupID != "", daysCount, token)
}

func TeacherScheduleWeekNavigation(from time.Time, teacherName string, daysCount int, reference string) *tgbotapi.ReplyMarkup {
	return scheduleWeekNavigation(from, "Преподаватель: "+teacherName, "search_teacher_again", false, true, daysCount, reference)
}

func scheduleWeekNavigation(
	from time.Time,
	targetLabel string,
	targetAction string,
	groupChat bool,
	canExport bool,
	daysCount int,
	token string,
) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	step := 7
	periodLabel := "Неделя"
	currentLabel := "Текущая"
	if daysCount == 14 {
		step = 14
		periodLabel = "2 недели"
		currentLabel = "Текущие"
	}
	if groupChat {
		targetLabel = "Настройки чата"
	}
	rows := []tgbotapi.Row{
		menu.Row(
			menu.Data("← "+periodLabel, "schedule_week", from.AddDate(0, 0, -step).Format("2006-01-02"), fmt.Sprint(daysCount), token),
			menu.Data(currentLabel, "schedule_week", time.Now().In(from.Location()).Format("2006-01-02"), fmt.Sprint(daysCount), token),
			menu.Data(periodLabel+" →", "schedule_week", from.AddDate(0, 0, step).Format("2006-01-02"), fmt.Sprint(daysCount), token),
		),
		menu.Row(
			menu.Data(
				"Выбрать дату",
				"open_calendar",
				from.Format("2006-01"),
				"w",
				from.Format("2006-01-02"),
				fmt.Sprint(daysCount),
				token,
			),
		),
	}
	periodText, periodDays := "Две недели", "14"
	if daysCount == 14 {
		periodText, periodDays = "Одна неделя", "7"
	}
	periodRow := menu.Row(menu.Data(periodText, "schedule_week", from.Format("2006-01-02"), periodDays, token))
	if canExport {
		periodRow = append(periodRow, menu.Data("Скачать расписание", "open_schedule_exports", token, from.Format("2006-01-02"), fmt.Sprint(daysCount)))
	}
	rows = append(rows, periodRow)
	if groupChat {
		rows = append(rows, menu.Row(menu.Data(targetLabel, "open_schedule_group")))
	} else {
		rows = append(rows, menu.Row(
			menu.Data(targetLabel, targetAction, token),
			menu.Data("Главное меню", "open_main_menu"),
		))
	}
	menu.Inline(rows...)
	return menu
}

func ScheduleExportFormats(groupToken, from string, daysCount int) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	days := fmt.Sprint(daysCount)
	menu.Inline(
		menu.Row(menu.Data("Изображение PNG", "download_schedule", "png", groupToken, from, days)),
		menu.Row(menu.Data("Данные JSON", "download_schedule", "json", groupToken, from, days)),
		menu.Row(menu.Data("Таблица CSV", "download_schedule", "csv", groupToken, from, days)),
		menu.Row(menu.Data("Календарь ICS", "download_schedule", "ics", groupToken, from, days)),
		menu.Row(menu.Data("Назад к расписанию", "back_to_schedule", groupToken, from, days)),
	)
	return menu
}

func ScheduleExportResultNavigation(groupToken, from string, daysCount int) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data(
		"Назад к форматам",
		"open_schedule_exports",
		groupToken,
		from,
		fmt.Sprint(daysCount),
	)))
	return menu
}

func scheduleGroupToken(groupID string) string {
	if groupID == "" {
		return ""
	}
	return scheduleid.GroupToken(groupID)
}

func firstArgument(arguments []string) string {
	if len(arguments) == 0 {
		return ""
	}
	return arguments[0]
}
