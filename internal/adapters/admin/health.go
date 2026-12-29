package admin

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/buildinfo"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"time":   time.Now(),
		"build":  buildinfo.Values(),
	})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready"})
		return
	}
	if s.workerReadiness != nil {
		checks := s.workerReadiness.Checks()
		for _, ready := range checks {
			if !ready {
				writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready"})
				return
			}
		}
		if degradation, ok := s.workerReadiness.(interface{ DegradedChecks() map[string]bool }); ok {
			degraded := degradation.DegradedChecks()
			for _, value := range degraded {
				if value {
					writeJSON(w, http.StatusOK, map[string]any{"status": "degraded"})
					return
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if s.metricsToken == "" || !constantTimeTokenEqual(bearerToken(r), s.metricsToken) {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	operations, err := s.store.OperationalHealth(ctx)
	if err != nil {
		http.Error(w, "metrics unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	databaseStats := s.store.DB().Stats()
	status := 1
	if operations.Status != "healthy" {
		status = 0
	}
	reminderCursorPending := 0
	if operations.ReminderWorker.Cursor != "" {
		reminderCursorPending = 1
	}
	_, _ = fmt.Fprintf(w, `# HELP scheduler_health Overall scheduler health (1 healthy, 0 degraded).
# TYPE scheduler_health gauge
scheduler_health %d
# TYPE scheduler_sources gauge
scheduler_sources{state="healthy"} %d
scheduler_sources{state="running"} %d
scheduler_sources{state="stale"} %d
scheduler_sources{state="error"} %d
scheduler_sources{state="quarantined"} %d
scheduler_sources{state="disabled"} %d
# TYPE scheduler_notification_queue gauge
scheduler_notification_queue{queue="schedule",status="pending"} %d
scheduler_notification_queue{queue="schedule",status="failed"} %d
scheduler_notification_queue{queue="outbox",status="pending"} %d
scheduler_notification_queue{queue="outbox",status="failed"} %d
# TYPE scheduler_connector_queue gauge
scheduler_connector_queue{status="pending"} %d
scheduler_connector_queue{status="failed"} %d
# TYPE scheduler_database_connections gauge
scheduler_database_connections{state="open"} %d
scheduler_database_connections{state="in_use"} %d
scheduler_database_connections{state="idle"} %d
# TYPE scheduler_storage_bytes gauge
scheduler_storage_bytes{kind="database"} %d
scheduler_storage_bytes{kind="connector_storage"} %d
scheduler_storage_bytes{kind="snapshot_storage"} %d
# TYPE scheduler_oldest_pending_seconds gauge
scheduler_oldest_pending_seconds %d
# TYPE scheduler_reminder_worker_last_run_timestamp_seconds gauge
scheduler_reminder_worker_last_run_timestamp_seconds %d
# TYPE scheduler_reminder_worker_last_full_cycle_timestamp_seconds gauge
scheduler_reminder_worker_last_full_cycle_timestamp_seconds %d
# TYPE scheduler_reminder_worker_last_duration_seconds gauge
scheduler_reminder_worker_last_duration_seconds %.3f
# TYPE scheduler_reminder_worker_last_processed gauge
scheduler_reminder_worker_last_processed %d
# TYPE scheduler_reminder_worker_last_failures gauge
scheduler_reminder_worker_last_failures %d
# TYPE scheduler_reminder_worker_cursor_pending gauge
scheduler_reminder_worker_cursor_pending %d
`,
		status,
		operations.SourcesHealthy,
		operations.SourcesRunning,
		operations.SourcesStale,
		operations.SourcesError,
		operations.SourcesQuarantined,
		operations.SourcesDisabled,
		operations.PendingNotifications,
		operations.FailedNotifications,
		operations.PendingOutbox,
		operations.FailedOutbox,
		operations.PendingConnectorRuns,
		operations.FailedConnectorRuns,
		databaseStats.OpenConnections,
		databaseStats.InUse,
		databaseStats.Idle,
		operations.DatabaseBytes,
		operations.ConnectorPayloadBytes,
		operations.SnapshotPayloadBytes,
		operations.OldestPendingSeconds,
		unixTimestamp(operations.ReminderWorker.LastFinishedAt),
		unixTimestamp(operations.ReminderWorker.LastFullCycleAt),
		float64(operations.ReminderWorker.LastDurationMS)/1000,
		operations.ReminderWorker.LastProcessed,
		operations.ReminderWorker.LastFailures,
		reminderCursorPending,
	)
	_, _ = fmt.Fprintf(w, "# TYPE scheduler_daily_worker_last_run_timestamp_seconds gauge\nscheduler_daily_worker_last_run_timestamp_seconds %d\n# TYPE scheduler_daily_worker_last_failures gauge\nscheduler_daily_worker_last_failures %d\n", unixTimestamp(operations.DailyWorker.LastFinishedAt), operations.DailyWorker.LastFailures)
	_, _ = fmt.Fprintf(w, "scheduler_subscription_integrity_issues %d\n", operations.SubscriptionIntegrityIssues)
	_, _ = fmt.Fprintf(w, "# TYPE scheduler_service_updates_queue gauge\nscheduler_service_updates_queue{status=\"pending\"} %d\nscheduler_service_updates_queue{status=\"failed\"} %d\n# TYPE scheduler_service_updates_prompts_pending gauge\nscheduler_service_updates_prompts_pending %d\n", operations.PendingServiceUpdates, operations.FailedServiceUpdates, operations.PendingServiceUpdatesPrompts)
	_, _ = fmt.Fprintf(w, "# TYPE scheduler_expired_pending_reminders gauge\nscheduler_expired_pending_reminders %d\n", operations.ExpiredPendingReminders)
}

func unixTimestamp(value *time.Time) int64 {
	if value == nil {
		return 0
	}
	return value.Unix()
}
