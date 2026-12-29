package handlers

import (
	"log/slog"
	"strings"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
)

func (h *Handler) HandleConnectorInfo(c tele.Context) error {
	if err := h.finishTransientFlow(c); err != nil {
		slog.Error("finish dialog before connector info failed", "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось восстановить профиль. Попробуйте ещё раз позже."))
	}
	return c.Send(h.connectorInfoText())
}

func (h *Handler) HandleShowConnector(c tele.Context) error {
	if err := h.finishTransientFlow(c); err != nil {
		slog.Error("finish dialog before connector page failed", "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось восстановить профиль. Попробуйте ещё раз позже."))
	}
	_ = c.Respond()
	return editOrSend(c, h.connectorInfoText(), keyboards.BackToMoreMenu())
}

func (h *Handler) connectorInfoText(languages ...localization.Language) string {
	projectURL := strings.TrimRight(h.ProjectURL, "/")
	managedDocsURL := projectURL + "/blob/master/docs/managed-parsers.md"
	connectorDocsURL := projectURL + "/blob/master/docs/connector-api.md"

	return localization.First(languages).Text("Подключить своё расписание\n\n") +
		localization.First(languages).Text("Основной способ не требует от автора сервера или Docker: напишите парсер по компактному контракту и отправьте код проекту. Scheduler сам будет запускать его, повторять временные ошибки и проверять снимки.\n\n") +
		localization.First(languages).Text("Как подключиться:\n") +
		localization.First(languages).Text("1. Отправьте заявку через /hotline со ссылкой на источник.\n") +
		localization.First(languages).Text("2. Реализуйте FetchGroups и FetchSchedule по Parser SDK v1.\n") +
		localization.First(languages).Text("3. После review парсер появится в мастере админки и будет выполняться общей инфраструктурой.\n") +
		localization.First(languages).Text("4. Первый снимок администратор проверит визуально перед активацией.\n\n") +
		localization.First(languages).Text("Если источник уже отдаёт готовый Schedule Snapshot v1, достаточно публичного HTTPS URL. Для организаций со своей инфраструктурой остаётся подписанный внешний Connector API.\n\n") +
		localization.First(languages).Text("Управляемые парсеры: ") + managedDocsURL + "\n" +
		localization.First(languages).Text("Внешний API: ") + connectorDocsURL + "\n\n" +
		localization.First(languages).Text("Во всех режимах подозрительные изменения автоматически остаются в карантине.")
}
