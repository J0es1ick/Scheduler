package keyboards

import (
	"fmt"
	"time"

	tgbotapi "gopkg.in/telebot.v3"
)

func ScheduleCalendar(month time.Time, groupToken ...string) *tgbotapi.ReplyMarkup {
	return scheduleCalendar(month, "", time.Time{}, "", firstArgument(groupToken))
}

func ScheduleCalendarWithBack(
	month time.Time,
	backAction string,
	backDate time.Time,
	backArgument ...string,
) *tgbotapi.ReplyMarkup {
	if backAction != "schedule_date" && backAction != "schedule_week" {
		return ScheduleCalendar(month)
	}
	extra := ""
	if len(backArgument) > 0 {
		extra = backArgument[0]
	}
	groupToken := ""
	if len(backArgument) > 1 {
		groupToken = backArgument[1]
	}
	return scheduleCalendar(month, backAction, backDate, extra, groupToken)
}

func scheduleCalendar(
	month time.Time,
	backAction string,
	backDate time.Time,
	backArgument string,
	groupToken string,
) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	month = time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, month.Location())
	rows := []tgbotapi.Row{
		menu.Row(
			menu.Data("Пн", "calendar_noop"),
			menu.Data("Вт", "calendar_noop"),
			menu.Data("Ср", "calendar_noop"),
			menu.Data("Чт", "calendar_noop"),
			menu.Data("Пт", "calendar_noop"),
			menu.Data("Сб", "calendar_noop"),
			menu.Data("Вс", "calendar_noop"),
		),
	}

	weekday := int(month.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	days := time.Date(
		month.Year(),
		month.Month()+1,
		0,
		0,
		0,
		0,
		0,
		month.Location(),
	).Day()
	cells := make([]tgbotapi.Btn, 0, 42)
	for i := 1; i < weekday; i++ {
		cells = append(cells, menu.Data("·", "calendar_noop"))
	}
	today := time.Now().In(month.Location())
	for day := 1; day <= days; day++ {
		date := time.Date(
			month.Year(),
			month.Month(),
			day,
			0,
			0,
			0,
			0,
			month.Location(),
		)
		label := fmt.Sprint(day)
		if sameCalendarDate(date, today) {
			label = "•" + label
		}
		if backAction == "schedule_week" {
			daysCount := backArgument
			if daysCount == "" {
				daysCount = "7"
			}
			cells = append(cells, menu.Data(
				label,
				"schedule_period_date",
				date.Format("2006-01-02"),
				backDate.Format("2006-01-02"),
				daysCount,
				groupToken,
			))
		} else {
			cells = append(cells, menu.Data(label, "schedule_date", date.Format("2006-01-02"), groupToken))
		}
	}
	for len(cells)%7 != 0 {
		cells = append(cells, menu.Data("·", "calendar_noop"))
	}
	for index := 0; index < len(cells); index += 7 {
		rows = append(rows, menu.Row(cells[index:index+7]...))
	}

	previous := month.AddDate(0, -1, 0).Format("2006-01")
	next := month.AddDate(0, 1, 0).Format("2006-01")
	action := ""
	if backAction == "schedule_date" {
		action = "d"
	} else if backAction == "schedule_week" {
		action = "w"
	}
	backValue := ""
	if action != "" {
		backValue = backDate.Format("2006-01-02")
	}
	previousButton := menu.Data("‹", "calendar_month", previous, action, backValue, backArgument, groupToken)
	nextButton := menu.Data("›", "calendar_month", next, action, backValue, backArgument, groupToken)
	todayButton := menu.Data("Сегодня", "schedule_date", today.Format("2006-01-02"), groupToken)
	if backAction == "schedule_week" {
		daysCount := backArgument
		if daysCount == "" {
			daysCount = "7"
		}
		todayButton = menu.Data(
			"Сегодня",
			"schedule_period_date",
			today.Format("2006-01-02"),
			backDate.Format("2006-01-02"),
			daysCount,
			groupToken,
		)
	}
	rows = append(rows, menu.Row(previousButton, todayButton, nextButton))
	if backAction == "" {
		rows = append(rows, menu.Row(menu.Data("Закрыть", "close_inline")))
	} else {
		if backAction == "schedule_date" {
			rows = append(rows, menu.Row(menu.Data("Назад", backAction, backDate.Format("2006-01-02"), groupToken)))
		} else {
			rows = append(rows, menu.Row(menu.Data("Назад", backAction, backDate.Format("2006-01-02"), backArgument, groupToken)))
		}
	}
	menu.Inline(rows...)
	return menu
}

func sameCalendarDate(first, second time.Time) bool {
	firstYear, firstMonth, firstDay := first.Date()
	secondYear, secondMonth, secondDay := second.Date()
	return firstYear == secondYear &&
		firstMonth == secondMonth &&
		firstDay == secondDay
}

func WeekDaySelector(from time.Time, daysCount int, groupToken ...string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	periodStart := from.Format("2006-01-02")
	if daysCount != 14 {
		daysCount = 7
	}
	labels := []string{"Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"}
	rows := make([]tgbotapi.Row, 0, daysCount/2+1)
	for offset := 0; offset < daysCount; offset += 2 {
		row := make(tgbotapi.Row, 0, 2)
		for index := offset; index < min(offset+2, daysCount); index++ {
			date := from.AddDate(0, 0, index)
			weekday := int(date.Weekday())
			if weekday == 0 {
				weekday = 7
			}
			row = append(row, menu.Data(
				fmt.Sprintf("%s %s", labels[weekday-1], date.Format("02.01")),
				"schedule_period_date",
				date.Format("2006-01-02"),
				periodStart,
				fmt.Sprint(daysCount),
				firstArgument(groupToken),
			))
		}
		rows = append(rows, row)
	}
	rows = append(rows, menu.Row(menu.Data("Назад", "schedule_week", periodStart, fmt.Sprint(daysCount), firstArgument(groupToken))))
	menu.Inline(rows...)

	return menu
}

func SchedulePeriodDateBack(from time.Time, daysCount int, groupToken ...string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	label := "Назад к неделе"
	if daysCount == 14 {
		label = "Назад к двум неделям"
	}
	menu.Inline(menu.Row(menu.Data(label, "schedule_week", from.Format("2006-01-02"), fmt.Sprint(daysCount), firstArgument(groupToken))))
	return menu
}
