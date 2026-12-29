package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (r *ParserSnapshotRepository) RestorePublishedSnapshot(
	ctx context.Context,
	snapshotID string,
) (*domain.ParserSnapshot, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("restore published snapshot: begin: %w", err)
	}
	defer tx.Rollback()

	row, err := loadPublicationSnapshot(ctx, tx, snapshotID, false)
	if err != nil {
		return nil, err
	}
	var universityID string
	if err = tx.GetContext(ctx, &universityID,
		`SELECT university_id FROM data_sources WHERE id=$1`, row.DataSourceID,
	); err != nil {
		return nil, fmt.Errorf("restore published snapshot: load source university: %w", err)
	}
	if err = lockUniversityPublication(ctx, tx, universityID); err != nil {
		return nil, err
	}
	row, err = loadPublicationSnapshot(ctx, tx, snapshotID, true)
	if err != nil {
		return nil, err
	}
	if row.Status != domain.SnapshotStatusPublished || row.PublishedAt == nil {
		return nil, fmt.Errorf("restore published snapshot: snapshot %s is not published", snapshotID)
	}
	type restorationSource struct {
		AdapterType        string         `db:"adapter_type"`
		Lifecycle          string         `db:"lifecycle_status"`
		IsEnabled          bool           `db:"is_enabled"`
		UniversityID       string         `db:"university_id"`
		CurrentSnapshotID  string         `db:"current_snapshot_id"`
		LastSuccessAt      *time.Time     `db:"last_success_at"`
		LastRunAt          *time.Time     `db:"last_run_at"`
		LastError          sql.NullString `db:"last_error"`
		ConsecutiveFailure int            `db:"consecutive_failures"`
		NextRetryAt        *time.Time     `db:"next_retry_at"`
		UpdatedAt          time.Time      `db:"updated_at"`
	}
	var source restorationSource
	if err = tx.GetContext(ctx, &source, `
		SELECT adapter_type, lifecycle_status, is_enabled, university_id,
		       COALESCE(current_snapshot_id, '') AS current_snapshot_id,
		       last_success_at, last_run_at, last_error,
		       consecutive_failures, next_retry_at, updated_at
		FROM data_sources WHERE id=$1 FOR UPDATE`, row.DataSourceID); err != nil {
		return nil, fmt.Errorf("restore published snapshot: lock source: %w", err)
	}
	if source.Lifecycle != domain.ConnectorStatusActive || !source.IsEnabled || source.CurrentSnapshotID != snapshotID {
		var newerPublicationExists bool
		if err = tx.GetContext(ctx, &newerPublicationExists, `
			SELECT EXISTS (
				SELECT 1
				FROM data_sources current_source
				JOIN parser_snapshots current_snapshot
				  ON current_snapshot.id=current_source.current_snapshot_id
				WHERE current_source.university_id=$1
				  AND current_source.lifecycle_status='active'
				  AND current_snapshot.status='published'
			)`, source.UniversityID); err != nil {
			return nil, fmt.Errorf("restore published snapshot: inspect newer publication: %w", err)
		}
		if !newerPublicationExists {
			return nil, fmt.Errorf(
				"restore published snapshot: source %s is no longer the active current publication",
				row.DataSourceID,
			)
		}
		return nil, tx.Commit()
	}
	originalPublishedAt := *row.PublishedAt
	snapshot, err := applyPublicationSnapshot(
		ctx, tx, row, source.AdapterType, source.UniversityID, "", "", nil, false,
	)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx,
		`UPDATE parser_snapshots SET published_at=$2 WHERE id=$1`,
		snapshotID, originalPublishedAt,
	); err != nil {
		return nil, fmt.Errorf("restore published snapshot: preserve publication time: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE data_sources
		SET last_success_at=$2, last_run_at=$3, last_error=$4,
		    consecutive_failures=$5, next_retry_at=$6, updated_at=$7
		WHERE id=$1`, row.DataSourceID, source.LastSuccessAt, source.LastRunAt,
		source.LastError, source.ConsecutiveFailure, source.NextRetryAt, source.UpdatedAt); err != nil {
		return nil, fmt.Errorf("restore published snapshot: preserve source history: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("restore published snapshot: commit: %w", err)
	}
	snapshot.PublishedAt = &originalPublishedAt
	return snapshot, nil
}
