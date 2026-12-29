package keyboards

import (
	"fmt"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/scheduleid"
)

func UniversitySelector(unis []domain.University, nonce ...string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	var rows []tgbotapi.Row
	flowNonce := ""
	if len(nonce) > 0 {
		flowNonce = nonce[0]
	}

	for _, u := range unis {
		btn := menu.Data(u.Name, "select_university", scheduleid.UniversityToken(u.ID), flowNonce)
		rows = append(rows, menu.Row(btn))
	}
	rows = append(rows, menu.Row(menu.Data("Назад", "cancel_university_selection", flowNonce)))

	menu.Inline(rows...)
	return menu
}

func SearchTypeSelector(nonce ...string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	flowNonce := ""
	if len(nonce) > 0 {
		flowNonce = nonce[0]
	}

	btnGroup := menu.Data("По группе", "select_search_type", "group", flowNonce)
	btnTeacher := menu.Data("По преподавателю", "select_search_type", "teacher", flowNonce)
	btnRoom := menu.Data("По аудитории", "select_search_type", "room", flowNonce)
	btnDiscipline := menu.Data("По дисциплине", "select_search_type", "discipline", flowNonce)

	menu.Inline(
		menu.Row(btnGroup),
		menu.Row(btnTeacher),
		menu.Row(btnRoom),
		menu.Row(btnDiscipline),
		menu.Row(menu.Data("Назад", "cancel_search_type", flowNonce)),
	)

	return menu
}

func CancelButton(arguments ...string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	btnCancel := menu.Data("Назад", "cancel_search", arguments...)
	menu.Inline(menu.Row(btnCancel))
	return menu
}

func TeacherMatches(names []string, nonce string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	rows := make([]tgbotapi.Row, 0, len(names)+1)
	for index, name := range names {
		rows = append(rows, menu.Row(menu.Data(name, "select_teacher", fmt.Sprint(index), nonce)))
	}
	rows = append(rows, menu.Row(menu.Data("Назад", "cancel_teacher_selection", nonce)))
	menu.Inline(rows...)
	return menu
}

func BackButton(action string, arguments ...string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data("Назад", action, arguments...)))
	return menu
}

func MainMenu(roles ...domain.UserRole) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}

	btnToday := menu.Text("Сегодня")
	btnTomorrow := menu.Text("Завтра")
	btnWeek := menu.Text("Неделя")
	btnDate := menu.Text("Выбрать дату")
	btnSearch := menu.Text("Поиск")
	btnGroups := menu.Text("Мои группы")
	if len(roles) > 0 && roles[0] == domain.RoleTeacher {
		btnGroups = menu.Text("Моё расписание")
	}
	btnMore := menu.Text("Ещё")

	menu.Reply(
		menu.Row(btnToday, btnTomorrow),
		menu.Row(btnWeek, btnDate),
		menu.Row(btnSearch, btnGroups),
		menu.Row(btnMore),
	)

	return menu
}

func HotlineTypeSelector(nonce ...string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	flowNonce := ""
	if len(nonce) > 0 {
		flowNonce = nonce[0]
	}
	menu.Inline(
		menu.Row(menu.Data("Обновить подключённое расписание", "select_hotline_type", domain.SupportRequestUpdateExisting, flowNonce)),
		menu.Row(menu.Data("Добавить учебное заведение", "select_hotline_type", domain.SupportRequestNewInstitution, flowNonce)),
		menu.Row(menu.Data("Пожелания и обратная связь", "select_hotline_type", domain.SupportRequestFeedback, flowNonce)),
		menu.Row(menu.Data("Назад", "cancel_hotline_type", flowNonce)),
	)
	return menu
}

func MoreMenu() *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(
		menu.Row(menu.Data("Язык / Language", "set_language", "choose")),
		menu.Row(menu.Data("Ежедневное расписание", "daily_settings")),
		menu.Row(menu.Data("Сменить роль", "role_settings")),
		menu.Row(menu.Data("Формат расписания из поиска", "search_view_settings")),
		menu.Row(menu.Data("Источники расписания", "show_sources")),
		menu.Row(menu.Data("Подключить своё расписание", "show_connector")),
		menu.Row(menu.Data("Горячая линия и обратная связь", "open_hotline")),
		menu.Row(menu.Data("Конфиденциальность и данные", "show_privacy")),
		menu.Row(menu.Data("Помощь", "show_help")),
		menu.Row(menu.Data("Закрыть", "close_inline")),
	)
	return menu
}

func SearchScheduleViewSettings(format domain.ScheduleViewFormat) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	compactLabel := "Компактный текст"
	visualLabel := "Визуальная таблица"
	if format == domain.ScheduleViewCompact {
		compactLabel = "● " + compactLabel
	} else {
		visualLabel = "● " + visualLabel
	}
	menu.Inline(
		menu.Row(menu.Data(compactLabel, "set_search_view", string(domain.ScheduleViewCompact))),
		menu.Row(menu.Data(visualLabel, "set_search_view", string(domain.ScheduleViewVisual))),
		menu.Row(menu.Data("Назад", "back_more")),
	)
	return menu
}

func BackToMoreMenu() *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(menu.Row(
		menu.Data("Назад", "back_more"),
		menu.Data("Закрыть", "close_inline"),
	))
	return menu
}

func DeleteProfileConfirmation(token string) *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(menu.Row(
		menu.Data("Удалить мои данные", "confirm_delete_profile", token),
		menu.Data("Отмена", "cancel_delete_profile", token),
	))
	return menu
}

func BackToHelpMenu() *tgbotapi.ReplyMarkup {
	menu := &tgbotapi.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data("Назад к помощи", "show_help")))
	return menu
}
