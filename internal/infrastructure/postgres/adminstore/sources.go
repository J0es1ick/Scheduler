package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/connectors"
)

func (s *Store) Sources(ctx context.Context, includeArchived bool) ([]backoffice.SourceView, error) {
	sources := []backoffice.SourceView{}
	err := s.db.SelectContext(ctx, &sources, `
		SELECT ds.id, ds.university_id, u.name AS university_name,
			COALESCE(u.full_name, '') AS university_full_name,
			COALESCE(u.schedule_url, '') AS schedule_url,
			ds.adapter_type, ds.lifecycle_status, ds.archived_at, ds.is_enabled, ds.update_interval, ds.last_run_at, ds.last_success_at,
			COALESCE((ds.quality_policy->>'allow_empty')::boolean, FALSE) AS allow_empty,
			(COALESCE(u.schedule_url, '') LIKE 'http://%') AS insecure_transport,
			COALESCE(ds.last_error, '') AS last_error,
 published.published_at AS last_published_at,
 scheduler_source_freshness_state(NOW(),ds.is_enabled,ds.last_error,published.published_at,ds.update_interval) AS freshness_state,
			ds.consecutive_failures, ds.next_retry_at,
			COALESCE(ds.current_snapshot_id, '') AS current_snapshot_id,
			(SELECT COUNT(*)::int FROM parser_snapshots ps
				WHERE ps.data_source_id=ds.id AND ps.status='quarantined') AS quarantined_count,
			COALESCE(latest.status::text, '') AS latest_status,
			latest.started_at AS latest_started_at,
			latest.finished_at AS latest_finished_at,
			COALESCE(latest.records_fetched, 0) AS latest_records,
			(SELECT COUNT(*) FROM groups g WHERE g.university_id=ds.university_id AND g.is_active)::int AS group_count,
			(SELECT COUNT(*) FROM effective_lessons l JOIN groups g ON g.id=l.group_id
				WHERE l.university_id=ds.university_id AND g.is_active)::int AS lesson_count,
			COALESCE(diagnostic.id, '') AS diagnostic_id,
			COALESCE(diagnostic.category, '') AS diagnostic_category,
			COALESCE(diagnostic.summary, '') AS diagnostic_summary,
			COALESCE(diagnostic.group_id, '') AS diagnostic_group_id,
			COALESCE(diagnostic.http_status, 0) AS diagnostic_http_status,
			COALESCE(diagnostic.content_type, '') AS diagnostic_content_type,
			COALESCE(diagnostic.response_size, 0) AS diagnostic_response_size,
			COALESCE(diagnostic.response_sha256, '') AS diagnostic_response_sha256,
			COALESCE(diagnostic.response_preview, '') AS diagnostic_response_preview,
			COALESCE(diagnostic.occurrences, 0) AS diagnostic_occurrences,
			diagnostic.created_at AS diagnostic_created_at
		FROM data_sources ds
		JOIN universities u ON u.id=ds.university_id
 LEFT JOIN parser_snapshots published ON published.id=ds.current_snapshot_id
		LEFT JOIN LATERAL (
			SELECT status, started_at, finished_at, records_fetched
			FROM parse_logs WHERE data_source_id=ds.id ORDER BY started_at DESC LIMIT 1
		) latest ON TRUE
		LEFT JOIN LATERAL (
			SELECT id, category, summary, group_id, http_status, content_type,
				response_size, response_sha256, response_preview,
				occurrences, created_at
			FROM parser_diagnostics
			WHERE data_source_id=ds.id
			ORDER BY created_at DESC
			LIMIT 1
		) diagnostic ON TRUE
		WHERE $1 OR ds.lifecycle_status<>'archived'
		ORDER BY ds.lifecycle_status='archived', u.name`, includeArchived)
	if err != nil {
		return nil, fmt.Errorf("admin list sources: %w", err)
	}
	var conflicts []domain.GroupIdentityConflict
	if err = s.db.SelectContext(ctx, &conflicts, `
		SELECT conflict.id, conflict.data_source_id, conflict.university_id,
			conflict.external_group_id, conflict.existing_group_id,
			conflict.existing_name, conflict.incoming_name, conflict.status,
			conflict.resolution, conflict.resolved_group_id, conflict.resolved_by,
			conflict.first_seen_at, conflict.last_seen_at, conflict.resolved_at,
			conflict.occurrences,
			(SELECT COUNT(*)::int FROM subscriptions subscription
				WHERE subscription.object_type='group'
				  AND subscription.object_id=conflict.existing_group_id) AS subscription_count,
			(SELECT COUNT(*)::int FROM users app_user
				WHERE app_user.default_group_id=conflict.existing_group_id) AS default_group_count,
			(SELECT COUNT(*)::int FROM chat_schedule_profiles chat
				WHERE chat.default_group_id=conflict.existing_group_id) AS chat_count,
			(SELECT COUNT(*)::int FROM lessons lesson
				WHERE lesson.group_id=conflict.existing_group_id) AS lesson_count
		FROM group_identity_conflicts conflict
		WHERE conflict.status='pending'
		ORDER BY conflict.last_seen_at DESC`); err != nil {
		return nil, fmt.Errorf("admin list group identity conflicts: %w", err)
	}
	conflictsBySource := make(map[string][]domain.GroupIdentityConflict)
	for _, conflict := range conflicts {
		conflictsBySource[conflict.DataSourceID] = append(
			conflictsBySource[conflict.DataSourceID], conflict,
		)
	}
	now := time.Now()
	for i := range sources {
		source := &sources[i]
		source.IdentityConflicts = conflictsBySource[source.ID]
		if source.IdentityConflicts == nil {
			source.IdentityConflicts = []domain.GroupIdentityConflict{}
		}
		source.LastError = compactParserError(source.LastError)
		if !source.IsEnabled {
			source.NextRunAt = nil
		} else if source.LastError != "" && source.NextRetryAt != nil {
			source.NextRunAt = source.NextRetryAt
		} else if source.LastRunAt != nil {
			next := source.LastRunAt.Add(time.Duration(source.UpdateInterval) * time.Second)
			source.NextRunAt = &next
		}
		source.Running = source.LatestStatus == "running" && source.LatestStartedAt != nil && now.Sub(*source.LatestStartedAt) < 2*time.Hour
		switch {
		case !source.IsEnabled:
			source.Health = "disabled"
		case source.Running:
			source.Health = "running"
		case source.QuarantinedCount > 0:
			source.Health = "quarantined"
		case source.LastError != "":
			source.Health = "error"
		case source.LessonCount == 0 && !source.AllowEmpty:
			source.Health = "empty"
		case source.LastSuccessAt == nil ||
			now.Sub(*source.LastSuccessAt) > 2*time.Duration(source.UpdateInterval)*time.Second+5*time.Minute:
			source.Health = "stale"
		default:
			source.Health = "healthy"
		}
	}
	return sources, nil
}

func (s *Store) ParserSnapshots(
	ctx context.Context,
	sourceID, status string,
	limit int,
) ([]domain.ParserSnapshot, error) {
	return postgres.NewParserSnapshotRepository(s.db).List(ctx, sourceID, status, limit)
}

func (s *Store) UpdateSourceSettings(
	ctx context.Context,
	sourceID string,
	interval *int,
	isEnabled *bool,
) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("admin update source settings: begin: %w", err)
	}
	defer tx.Rollback()
	var lifecycle string
	if err = tx.GetContext(ctx, &lifecycle,
		`SELECT lifecycle_status FROM data_sources WHERE id=$1 FOR UPDATE`, sourceID,
	); errors.Is(err, sql.ErrNoRows) {
		return backoffice.ErrNotFound
	} else if err != nil {
		return fmt.Errorf("admin update source settings: load source: %w", err)
	}
	if isEnabled != nil && *isEnabled && lifecycle != domain.ConnectorStatusActive {
		return ErrSourceLifecycle
	}
	result, err := tx.ExecContext(ctx,
		`UPDATE data_sources
		 SET update_interval=COALESCE($1::int, update_interval),
		     last_run_at=CASE
		       WHEN $2::boolean IS TRUE AND NOT is_enabled THEN NULL
		       ELSE last_run_at
		     END,
		     next_retry_at=CASE
		       WHEN $2::boolean IS TRUE AND NOT is_enabled THEN NULL
		       ELSE next_retry_at
		     END,
		     is_enabled=COALESCE($2::boolean, is_enabled),
		     updated_at=NOW()
		 WHERE id=$3`, interval, isEnabled, sourceID)
	if err != nil {
		return fmt.Errorf("admin update source settings: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return backoffice.ErrNotFound
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("admin update source settings: commit: %w", err)
	}
	return nil
}

func (s *Store) SourceEnabled(ctx context.Context, sourceID string) (bool, error) {
	var enabled bool
	if err := s.db.GetContext(ctx, &enabled,
		`SELECT is_enabled FROM data_sources WHERE id=$1`, sourceID,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, backoffice.ErrNotFound
		}
		return false, fmt.Errorf("admin get source state: %w", err)
	}
	return enabled, nil
}

func (s *Store) DeleteSource(ctx context.Context, sourceID string) error {
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{})
	if err != nil {
		return fmt.Errorf("admin delete source: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var acquired bool
	if err = tx.GetContext(ctx, &acquired,
		`SELECT pg_try_advisory_xact_lock(hashtext('scheduler-parser'), hashtext($1))`,
		sourceID,
	); err != nil {
		return fmt.Errorf("admin delete source: acquire lock: %w", err)
	}
	if !acquired {
		return ErrSourceBusy
	}

	result, err := tx.ExecContext(ctx, `
		UPDATE data_sources
		SET lifecycle_status='archived', is_enabled=FALSE,
			archived_at=NOW(), updated_at=NOW()
		WHERE id=$1 AND lifecycle_status<>'archived'`, sourceID)
	if err != nil {
		return fmt.Errorf("admin delete source: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return backoffice.ErrNotFound
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE connector_clients
		SET status='archived', updated_at=NOW()
		WHERE data_source_id=$1 AND status<>'archived'`, sourceID); err != nil {
		return fmt.Errorf("admin delete source: archive connector: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("admin delete source: commit: %w", err)
	}
	return nil
}

func (s *Store) RestoreSource(ctx context.Context, sourceID string) (string, error) {
	tx, err := s.db.BeginTxx(ctx, &sql.TxOptions{})
	if err != nil {
		return "", fmt.Errorf("admin restore source: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var acquired bool
	if err = tx.GetContext(ctx, &acquired,
		`SELECT pg_try_advisory_xact_lock(hashtext('scheduler-parser'), hashtext($1))`,
		sourceID,
	); err != nil {
		return "", fmt.Errorf("admin restore source: acquire lock: %w", err)
	}
	if !acquired {
		return "", ErrSourceBusy
	}

	var hasConnector bool
	if err = tx.GetContext(ctx, &hasConnector,
		`SELECT EXISTS(SELECT 1 FROM connector_clients WHERE data_source_id=$1)`, sourceID,
	); err != nil {
		return "", fmt.Errorf("admin restore source: detect connector: %w", err)
	}
	lifecycle := domain.ConnectorStatusActive
	if hasConnector {
		lifecycle = domain.ConnectorStatusDraft
		if _, err = tx.ExecContext(ctx, `
			UPDATE connector_clients SET status='draft', updated_at=NOW()
			WHERE data_source_id=$1`, sourceID); err != nil {
			return "", fmt.Errorf("admin restore source: restore connector: %w", err)
		}
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE data_sources
		SET lifecycle_status=$2, is_enabled=FALSE, archived_at=NULL, updated_at=NOW()
		WHERE id=$1 AND lifecycle_status='archived'`, sourceID, lifecycle)
	if err != nil {
		if connectors.IsActiveSourceConflict(err) {
			return "", connectors.ErrActiveSourceConflict
		}
		return "", fmt.Errorf("admin restore source: %w", err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return "", backoffice.ErrNotFound
	}
	if err = tx.Commit(); err != nil {
		return "", fmt.Errorf("admin restore source: commit: %w", err)
	}
	return lifecycle, nil
}
