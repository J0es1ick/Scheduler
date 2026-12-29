package handlers

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (h *Handler) HandleMetrics(c tele.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()

	userID := fmt.Sprint(c.Sender().ID)
	isAdmin, err := h.UserService.IsAdmin(ctx, userID)
	if err != nil {
		slog.Error("metrics role check failed", "user_id", userID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось проверить права доступа. Попробуйте позже."))
	}
	if !isAdmin {
		return c.Send(localization.Telegram(c).Text("Эта команда доступна только администраторам."))
	}

	metrics, err := h.MetricsService.Get(ctx)
	if err != nil {
		slog.Error("load bot metrics failed", "user_id", userID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось загрузить метрики сервиса. Попробуйте позже."))
	}

	return c.Send(formatServiceMetrics(metrics, localization.Telegram(c)))
}

func formatServiceMetrics(metrics *domain.ServiceMetrics, languages ...localization.Language) string {
	sourceState := localization.First(languages).Text("все источники работают штатно")
	if metrics.SourcesStale+metrics.SourcesError+metrics.SourcesQuarantined > 0 {
		sourceState = localization.First(languages).Text("нужна проверка")
	}
	lastParse := localization.First(languages).Text("успешных запусков ещё не было")
	if metrics.LastSuccessfulParseAt != nil {
		lastParse = metrics.LastSuccessfulParseAt.In(time.Local).Format("02.01.2006 15:04")
	}
	reminderState := localization.First(languages).Text("ещё не запускался")
	if metrics.ReminderWorker.LastFinishedAt != nil {
		reminderState = fmt.Sprintf(
			localization.First(languages).Text("%s · получателей: %d · ошибок: %d · %.1f сек."),
			metrics.ReminderWorker.LastFinishedAt.In(time.Local).Format("02.01.2006 15:04:05"),
			metrics.ReminderWorker.LastProcessed,
			metrics.ReminderWorker.LastFailures,
			float64(metrics.ReminderWorker.LastDurationMS)/1000,
		)
		if metrics.ReminderWorker.Cursor != "" {
			reminderState += localization.First(languages).Text(" · обход будет продолжен")
		}
	}
	lastReminderCycle := localization.First(languages).Text("полный обход ещё не завершался")
	if metrics.ReminderWorker.LastFullCycleAt != nil {
		lastReminderCycle = metrics.ReminderWorker.LastFullCycleAt.
			In(time.Local).
			Format("02.01.2006 15:04:05")
	}

	lines := []string{
		localization.First(languages).Text("Метрики Scheduler"),
		fmt.Sprintf(localization.First(languages).Text("Самое старое сообщение в очереди: %s"), time.Duration(metrics.OldestPendingSeconds)*time.Second),
		fmt.Sprintf(localization.First(languages).Text("Нарушения связей подписок: %d"), metrics.SubscriptionIntegrityIssues),
		"",
		fmt.Sprintf(localization.First(languages).Text("Пользователи: %d"), metrics.Users),
		fmt.Sprintf(localization.First(languages).Text("Подписки: %d"), metrics.Subscriptions),
		fmt.Sprintf(localization.First(languages).Text("Вузы: %d"), metrics.Universities),
		fmt.Sprintf(localization.First(languages).Text("Группы: %d"), metrics.Groups),
		fmt.Sprintf(localization.First(languages).Text("Занятия: %d"), metrics.Lessons),
		fmt.Sprintf(
			localization.First(languages).Text("Хранилище: БД %s, таблица снимков %s, таблица загрузок коннекторов %s"),
			formatMetricBytes(metrics.DatabaseBytes, localization.First(languages)),
			formatMetricBytes(metrics.SnapshotPayloadBytes, localization.First(languages)),
			formatMetricBytes(metrics.ConnectorPayloadBytes, localization.First(languages)),
		),
		"",
		fmt.Sprintf(
			localization.First(languages).Text("Источники: %d всего, %d в норме, %d обновляются, %d устарели, %d с ошибкой, %d в карантине, %d отключено — %s"),
			metrics.SourcesTotal,
			metrics.SourcesHealthy,
			metrics.SourcesRunning,
			metrics.SourcesStale,
			metrics.SourcesError,
			metrics.SourcesQuarantined,
			metrics.SourcesDisabled,
			sourceState,
		),
		fmt.Sprintf(
			localization.First(languages).Text("Очереди: %d уведомлений и %d служебных сообщений ожидают отправки"),
			metrics.PendingNotifications,
			metrics.PendingOutbox,
		),
		fmt.Sprintf(
			localization.First(languages).Text("Ошибки доставки: %d уведомлений, %d служебных сообщений"),
			metrics.FailedNotifications,
			metrics.FailedOutbox,
		),
		localization.First(languages).Text("Последний успешный парсинг: ") + lastParse,
		localization.First(languages).Text("Worker напоминаний: ") + reminderState,
		localization.First(languages).Text("Последний полный обход напоминаний: ") + lastReminderCycle,
	}
	if metrics.ReminderWorker.LastError != "" {
		lines = append(lines, localization.First(languages).Text("Последняя ошибка напоминаний: ")+metrics.ReminderWorker.LastError)
	}
	return strings.Join(lines, "\n")
}

func formatMetricBytes(value int64, languages ...localization.Language) string {
	const unit = int64(1024)
	if value < unit {
		return fmt.Sprintf(localization.First(languages).Text("%d Б"), value)
	}
	if value < unit*unit {
		return fmt.Sprintf(localization.First(languages).Text("%.1f КиБ"), float64(value)/float64(unit))
	}
	if value < unit*unit*unit {
		return fmt.Sprintf(localization.First(languages).Text("%.1f МиБ"), float64(value)/float64(unit*unit))
	}
	return fmt.Sprintf(localization.First(languages).Text("%.1f ГиБ"), float64(value)/float64(unit*unit*unit))
}
