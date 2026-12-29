package adminstore

import (
	"context"
	"fmt"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	operationsrepo "github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/operations"
)

func (s *Store) Dashboard(ctx context.Context) (*backoffice.Dashboard, error) {
	result := backoffice.Dashboard{Sources: []backoffice.SourceView{}, RecentLogs: []backoffice.ParseLogView{}, Trend: []backoffice.TrendPoint{}, Universities: []backoffice.UniversityBreakdown{}}
	if err := s.db.GetContext(ctx, &result.Stats, `
		SELECT
			(SELECT COUNT(*) FROM universities WHERE is_active) AS universities,
			(SELECT COUNT(*) FROM groups WHERE is_active) AS groups,
			(SELECT COUNT(*) FROM effective_lessons l JOIN groups g ON g.id=l.group_id WHERE g.is_active) AS lessons,
			(SELECT COUNT(*) FROM users) AS users,
			(SELECT COUNT(*) FROM subscriptions) AS subscriptions,
			COALESCE((SELECT ROUND(100.0 * COUNT(*) FILTER (WHERE status='success') / NULLIF(COUNT(*), 0), 1)
				FROM parse_logs WHERE started_at >= NOW() - INTERVAL '7 days'), 100) AS success_rate`); err != nil {
		return nil, fmt.Errorf("admin dashboard stats: %w", err)
	}
	var err error
	if result.Sources, err = s.Sources(ctx, false); err != nil {
		return nil, err
	}
	if result.RecentLogs, err = s.Logs(ctx, 8, "", ""); err != nil {
		return nil, err
	}
	if err = s.db.SelectContext(ctx, &result.Trend, `
		WITH days AS (
			SELECT generate_series(CURRENT_DATE - INTERVAL '6 days', CURRENT_DATE, INTERVAL '1 day')::date AS date
		)
		SELECT d.date,
			COALESCE(SUM(p.records_fetched), 0)::int AS records,
			COUNT(p.id) FILTER (WHERE p.status='success')::int AS success,
			COUNT(p.id) FILTER (WHERE p.status='failed')::int AS failed
		FROM days d
		LEFT JOIN parse_logs p ON p.started_at::date=d.date
		GROUP BY d.date ORDER BY d.date`); err != nil {
		return nil, fmt.Errorf("admin dashboard trend: %w", err)
	}
	if err = s.db.SelectContext(ctx, &result.Universities, `
		SELECT u.id, u.name,
			COUNT(DISTINCT g.id) FILTER (WHERE g.is_active)::int AS groups,
			COUNT(l.id) FILTER (WHERE g.is_active)::int AS lessons
		FROM universities u
		LEFT JOIN groups g ON g.university_id=u.id
		LEFT JOIN effective_lessons l ON l.group_id=g.id
		WHERE u.is_active
		GROUP BY u.id, u.name ORDER BY u.name`); err != nil {
		return nil, fmt.Errorf("admin university breakdown: %w", err)
	}
	operations, err := s.OperationalHealth(ctx)
	if err != nil {
		return nil, err
	}
	result.Operations = *operations
	return &result, nil
}

func (s *Store) OperationalHealth(ctx context.Context) (*backoffice.OperationalHealth, error) {
	result := &backoffice.OperationalHealth{Database: true, CheckedAt: time.Now()}
	sources, err := s.Sources(ctx, false)
	if err != nil {
		return nil, err
	}
	result.SourcesTotal = len(sources)
	for _, source := range sources {
		switch source.Health {
		case "healthy":
			result.SourcesHealthy++
		case "running":
			result.SourcesRunning++
		case "stale":
			result.SourcesStale++
		case "quarantined":
			result.SourcesQuarantined++
		case "disabled":
			result.SourcesDisabled++
		default:
			result.SourcesError++
		}
	}
	if err := s.db.GetContext(ctx, result, `
		SELECT
			(SELECT missing_default_subscriptions + orphan_group_subscriptions + teacher_subscriptions FROM subscription_integrity) AS subscription_integrity_issues,
			(SELECT COUNT(*)::int FROM notification_deliveries WHERE status='pending') AS pending_notifications,
			notifications.failed AS failed_notifications,
			(SELECT COUNT(*)::int FROM bot_outbox WHERE status='pending') AS pending_outbox,
			(SELECT COUNT(*)::int FROM bot_outbox WHERE kind='service_update' AND status='pending') AS pending_service_updates,
			outbox.failed_updates AS failed_service_updates,
			(SELECT COUNT(*)::int FROM bot_outbox WHERE kind='service_updates_prompt' AND status='pending') AS pending_service_updates_prompts,
			outbox.failed AS failed_outbox,
			GREATEST(notifications.latest, outbox.latest) AS last_delivery_failure_at,
			(SELECT COUNT(*)::int FROM bot_outbox WHERE status='pending' AND kind='lesson_reminder' AND (expires_at IS NULL OR expires_at<=clock_timestamp())) AS expired_pending_reminders,
			(SELECT COUNT(*)::int FROM connector_ingestion_runs WHERE status IN ('received','processing')) AS pending_connector_runs,
			(SELECT COUNT(*)::int FROM connector_ingestion_runs WHERE status='failed') AS failed_connector_runs,
			pg_database_size(current_database()) AS database_bytes,
			pg_total_relation_size('connector_ingestion_runs'::regclass) AS connector_payload_bytes,
			pg_total_relation_size('parser_snapshots'::regclass) AS snapshot_payload_bytes,
			COALESCE((
				SELECT EXTRACT(EPOCH FROM (clock_timestamp()-MIN(created_at)))::bigint
				FROM notification_queue_eligibility q
				JOIN telegram_delivery_scope sc ON sc.queue_type=q.queue_type AND sc.id=q.id
				WHERE q.claimable
			), 0) AS oldest_pending_seconds,
			(SELECT MAX(finished_at) FROM parse_logs WHERE status='success') AS last_successful_parse_at
		FROM (
			SELECT COUNT(*)::int AS failed, MAX(updated_at) AS latest
			FROM notification_deliveries WHERE status='failed'
		) notifications
		CROSS JOIN (
			SELECT COUNT(*)::int AS failed, MAX(updated_at) AS latest,
				COUNT(*) FILTER (WHERE kind='service_update')::int AS failed_updates
			FROM bot_outbox WHERE status='failed'
		) outbox`,
	); err != nil {
		return nil, fmt.Errorf("load operational health: %w", err)
	}
	workerStatus, err := operationsrepo.NewWorkerStatusRepository(s.db).Get(
		ctx,
		domain.LessonReminderWorker,
	)
	if err != nil {
		return nil, fmt.Errorf("load reminder worker health: %w", err)
	}
	result.ReminderWorker = *workerStatus
	dailyStatus, err := operationsrepo.NewWorkerStatusRepository(s.db).Get(ctx, "daily_schedule")
	if err != nil {
		return nil, err
	}
	result.DailyWorker = *dailyStatus
	result.Status = "healthy"
	if result.SubscriptionIntegrityIssues > 0 || result.SourcesStale > 0 || result.SourcesError > 0 ||
		result.SourcesQuarantined > 0 || result.FailedNotifications > 0 ||
		result.FailedOutbox > 0 || result.FailedConnectorRuns > 0 || result.OldestPendingSeconds > 300 ||
		result.DailyWorker.LastError != "" || result.ReminderWorker.LastError != "" ||
		result.DailyWorker.LastFinishedAt == nil || result.CheckedAt.Sub(*result.DailyWorker.LastFinishedAt) > 3*time.Minute ||
		result.ReminderWorker.LastFinishedAt == nil ||
		result.CheckedAt.Sub(*result.ReminderWorker.LastFinishedAt) > 3*time.Minute {
		result.Status = "degraded"
	}
	return result, nil
}
