package keyboards

import (
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func ChatSettings(groupName string, isAdmin bool, format domain.ScheduleViewFormat) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	rows := []tgbotapi.Row{
		menu.Row(menu.Data("Расписание на сегодня", "schedule_date", time.Now().Format("2006-01-02"))),
	}
	if isAdmin {
		formatLabel := "Формат: текст"
		nextFormat := string(domain.ScheduleViewVisual)
		if format == domain.ScheduleViewVisual {
			formatLabel = "Формат: таблица"
			nextFormat = string(domain.ScheduleViewCompact)
		}
		rows = append(rows,
			menu.Row(menu.Data(formatLabel, "set_chat_schedule_view", nextFormat)),
			menu.Row(menu.Data("Сменить группу", "chat_change_group")),
			menu.Row(menu.Data("Удалить привязку", "request_unset_chat_group")),
		)
	}
	rows = append(rows, menu.Row(menu.Data("Закрыть", "close_inline")))
	menu.Inline(rows...)
	return menu
}

func EmptyChatSettings(isAdmin bool) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	rows := make([]tgbotapi.Row, 0, 2)
	if isAdmin {
		rows = append(rows, menu.Row(menu.Data("Настроить группу", "chat_change_group")))
	}
	rows = append(rows, menu.Row(menu.Data("Закрыть", "close_inline")))
	menu.Inline(rows...)
	return menu
}

func UnsetChatConfirmation(intentToken string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data("Да, удалить привязку", "confirm_unset_chat_group", intentToken)),
		menu.Row(menu.Data("Отмена", "cancel_unset_chat_group", intentToken)),
	)
	return menu
}
