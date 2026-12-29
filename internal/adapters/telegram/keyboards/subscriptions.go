package keyboards

import (
	"fmt"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/scheduleid"
)

func SubscriptionSettings(
	items []domain.GroupSubscription,
	notificationsEnabled bool,
	reminderEnabled bool,
	reminderMinutes int,
	page int,
) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	const pageSize = 7
	pageCount := max(1, (len(items)+pageSize-1)/pageSize)
	if page < 0 {
		page = 0
	}
	if page >= pageCount {
		page = pageCount - 1
	}
	start := page * pageSize
	end := min(start+pageSize, len(items))
	rows := make([]tgbotapi.Row, 0, pageSize+6)
	for _, item := range items[start:end] {
		label := item.UniversityName + " · " + item.GroupName
		if item.IsDefault {
			label = "● " + label
		}
		if !item.IsActive {
			label += " · неактивна"
		}
		rows = append(rows, menu.Row(menu.Data(label, "open_subscription", scheduleid.GroupToken(item.GroupID), fmt.Sprint(page))))
	}
	if pageCount > 1 {
		previousPage := max(0, page-1)
		nextPage := min(pageCount-1, page+1)
		rows = append(rows, menu.Row(
			menu.Data("‹", "subscription_page", fmt.Sprint(previousPage)),
			menu.Data(fmt.Sprintf("%d/%d", page+1, pageCount), "subscription_page", fmt.Sprint(page)),
			menu.Data("›", "subscription_page", fmt.Sprint(nextPage)),
		))
	}

	toggleLabel := "Выключить уведомления"
	if !notificationsEnabled {
		toggleLabel = "Включить уведомления"
	}
	rows = append(rows, menu.Row(menu.Data(toggleLabel, "toggle_notifications", fmt.Sprint(page))))
	reminderLabel := "Напоминания: выключены"
	if reminderEnabled {
		reminderLabel = fmt.Sprintf("Напоминания: за %d мин.", reminderMinutes)
	}
	rows = append(rows, menu.Row(menu.Data("Все уведомления и ближайшие сообщения", "notification_center")))
	rows = append(rows, menu.Row(menu.Data(reminderLabel, "show_reminder_settings", fmt.Sprint(page))))
	rows = append(rows, menu.Row(menu.Data("Ежедневное расписание", "daily_settings")), menu.Row(menu.Data("Обновления сервиса", "updates_settings")))
	rows = append(rows, menu.Row(menu.Data("Сменить роль", "role_settings")))
	rows = append(rows, menu.Row(menu.Data("Добавить группу", "add_subscription", fmt.Sprint(page))))
	rows = append(rows, menu.Row(menu.Data("Закрыть", "close_inline")))
	menu.Inline(rows...)
	return menu
}

func SubscriptionActions(item domain.GroupSubscription, page int) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	groupToken := scheduleid.GroupToken(item.GroupID)
	rows := make([]tgbotapi.Row, 0, 8)
	if item.IsActive {
		rows = append(rows,
			menu.Row(
				menu.Data("Сегодня", "subscription_schedule", groupToken, "today", fmt.Sprint(page)),
				menu.Data("Завтра", "subscription_schedule", groupToken, "tomorrow", fmt.Sprint(page)),
			),
			menu.Row(menu.Data("Неделя", "subscription_schedule", groupToken, "week", fmt.Sprint(page))),
		)
	}
	if !item.IsDefault && item.IsActive {
		rows = append(rows, menu.Row(menu.Data("Сделать основной", "set_default_subscription", groupToken, fmt.Sprint(page))))
	}
	if item.IsDefault {
		rows = append(rows, menu.Row(menu.Data("Настроить напоминания", "show_reminder_settings", fmt.Sprint(page))))
	}
	formatLabel := "Формат: компактный"
	if item.ScheduleViewFormat == domain.ScheduleViewVisual {
		formatLabel = "Формат: таблица"
	}
	rows = append(rows, menu.Row(menu.Data(formatLabel, "schedule_view_settings", groupToken, fmt.Sprint(page))))
	subgroupLabel := "Подгруппа: все"
	if item.Subgroup > 0 {
		subgroupLabel = fmt.Sprintf("Подгруппа: %d", item.Subgroup)
	}
	rows = append(rows, menu.Row(menu.Data("Поделиться группой", "share_group", groupToken)))
	rows = append(rows, menu.Row(menu.Data(subgroupLabel, "subgroup_settings", groupToken, fmt.Sprint(page))))
	rows = append(rows,
		menu.Row(menu.Data("Удалить подписку", "request_delete_subscription", groupToken, fmt.Sprint(page))),
		menu.Row(menu.Data("Назад к группам", "subscription_page", fmt.Sprint(page))),
	)
	menu.Inline(rows...)
	return menu
}

func SubgroupSettings(item domain.GroupSubscription, page int, subgroupPages ...int) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	groupToken := scheduleid.GroupToken(item.GroupID)
	label := func(value int, text string) string {
		if item.Subgroup == value {
			return "● " + text
		}
		return text
	}
	subgroupPage := max(0, item.Subgroup-1) / 10
	if len(subgroupPages) > 0 {
		subgroupPage = min(9, max(0, subgroupPages[0]))
	}
	rows := []tgbotapi.Row{menu.Row(menu.Data(label(0, "Все подгруппы"), "set_subscription_subgroup", groupToken, "0", fmt.Sprint(page)))}
	for value := subgroupPage*10 + 1; value <= subgroupPage*10+10; value += 2 {
		rows = append(rows, menu.Row(
			menu.Data(label(value, fmt.Sprintf("Подгруппа %d", value)), "set_subscription_subgroup", groupToken, fmt.Sprint(value), fmt.Sprint(page)),
			menu.Data(label(value+1, fmt.Sprintf("Подгруппа %d", value+1)), "set_subscription_subgroup", groupToken, fmt.Sprint(value+1), fmt.Sprint(page)),
		))
	}
	var navigation []tgbotapi.Btn
	if subgroupPage > 0 {
		navigation = append(navigation, menu.Data("← Подгруппы", "subgroup_settings", groupToken, fmt.Sprint(page), fmt.Sprint(subgroupPage-1)))
	}
	if subgroupPage < 9 {
		navigation = append(navigation, menu.Data("Подгруппы →", "subgroup_settings", groupToken, fmt.Sprint(page), fmt.Sprint(subgroupPage+1)))
	}
	rows = append(rows, menu.Row(navigation...), menu.Row(menu.Data("Назад", "open_subscription", groupToken, fmt.Sprint(page))))
	menu.Inline(rows...)
	return menu
}

func ScheduleViewSettings(item domain.GroupSubscription, page int) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	groupToken := scheduleid.GroupToken(item.GroupID)
	compactLabel := "Компактный текст"
	visualLabel := "Визуальная таблица"
	if item.ScheduleViewFormat == domain.ScheduleViewCompact {
		compactLabel = "● " + compactLabel
	}
	if item.ScheduleViewFormat == domain.ScheduleViewVisual {
		visualLabel = "● " + visualLabel
	}
	menu.Inline(
		menu.Row(menu.Data(compactLabel, "set_schedule_view", groupToken, string(domain.ScheduleViewCompact), fmt.Sprint(page))),
		menu.Row(menu.Data(visualLabel, "set_schedule_view", groupToken, string(domain.ScheduleViewVisual), fmt.Sprint(page))),
		menu.Row(menu.Data("Назад", "open_subscription", groupToken, fmt.Sprint(page))),
	)
	return menu
}

func DeleteSubscriptionConfirmation(groupToken string, page int, intentToken string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data("Да, удалить", "confirm_sub_delete", groupToken, fmt.Sprint(page), intentToken)),
		menu.Row(menu.Data("Отмена", "cancel_sub_delete", groupToken, fmt.Sprint(page), intentToken)),
	)
	return menu
}

func ReminderSettings(enabled bool, minutes int, page int) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	label := func(value int) string {
		if enabled && minutes == value {
			return fmt.Sprintf("● %d мин.", value)
		}
		return fmt.Sprintf("%d мин.", value)
	}
	menu.Inline(
		menu.Row(
			menu.Data(label(5), "set_reminder", "5", fmt.Sprint(page)),
			menu.Data(label(10), "set_reminder", "10", fmt.Sprint(page)),
			menu.Data(label(15), "set_reminder", "15", fmt.Sprint(page)),
		),
		menu.Row(
			menu.Data(label(30), "set_reminder", "30", fmt.Sprint(page)),
			menu.Data(label(60), "set_reminder", "60", fmt.Sprint(page)),
			menu.Data(label(120), "set_reminder", "120", fmt.Sprint(page)),
		),
		menu.Row(menu.Data("Выключить", "set_reminder", "off", fmt.Sprint(page))),
		menu.Row(menu.Data("Назад к группам", "back_subscription_settings", fmt.Sprint(page))),
	)
	return menu
}
