package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/application/ingestion"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (r *ParserSnapshotRepository) ActivateConnectorWithSnapshot(
	ctx context.Context,
	connectorID, snapshotID, actorID, reviewNote string,
	hook ingestion.PublicationHook,
	expectedCurrentSnapshot ...string,
) (*domain.ParserSnapshot, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("activate connector: begin: %w", err)
	}
	defer tx.Rollback()

	var target connectorPublicationTarget
	if err = tx.GetContext(ctx, &target, `
		SELECT c.data_source_id, ds.university_id, ds.adapter_type
		FROM connector_clients c
		JOIN data_sources ds ON ds.id=c.data_source_id
		WHERE c.id=$1`, connectorID); errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	} else if err != nil {
		return nil, fmt.Errorf("activate connector: load target: %w", err)
	}
	if err = lockUniversityPublication(ctx, tx, target.UniversityID); err != nil {
		return nil, err
	}
	if err = tx.GetContext(ctx, &target, `
		SELECT c.data_source_id, ds.university_id, ds.adapter_type
		FROM connector_clients c
		JOIN data_sources ds ON ds.id=c.data_source_id
		WHERE c.id=$1
		FOR UPDATE OF c, ds`, connectorID); err != nil {
		return nil, fmt.Errorf("activate connector: lock target: %w", err)
	}
	var sourceIDs []string
	if err = tx.SelectContext(ctx, &sourceIDs, `
		SELECT id FROM data_sources
		WHERE university_id=$1
		ORDER BY id FOR UPDATE`, target.UniversityID); err != nil {
		return nil, fmt.Errorf("activate connector: lock university sources: %w", err)
	}
	if len(expectedCurrentSnapshot) > 0 {
		var current string
		if err = tx.GetContext(ctx, &current, `SELECT COALESCE((SELECT current_snapshot_id FROM data_sources WHERE university_id=$1 AND lifecycle_status='active' ORDER BY id LIMIT 1),'')`, target.UniversityID); err != nil {
			return nil, err
		}
		if current != expectedCurrentSnapshot[0] {
			return nil, errors.New("действующее расписание изменилось; повторите сравнение перед активацией")
		}
	}
	row, err := loadPublicationSnapshot(ctx, tx, snapshotID, true)
	if err != nil {
		return nil, err
	}
	if row.DataSourceID != target.SourceID {
		return nil, fmt.Errorf("snapshot %s does not belong to connector %s", snapshotID, connectorID)
	}
	if row.Status != domain.SnapshotStatusApproved {
		return nil, fmt.Errorf("snapshot %s must be approved before activation", snapshotID)
	}
	if !row.Publishable {
		return nil, fmt.Errorf("snapshot %s is structurally invalid", snapshotID)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE connector_clients c
		SET status='suspended', updated_at=NOW()
		FROM data_sources ds
		WHERE c.data_source_id=ds.id
		  AND ds.university_id=$1
		  AND ds.id<>$2
		  AND c.status='active'`, target.UniversityID, target.SourceID); err != nil {
		return nil, fmt.Errorf("activate connector: suspend previous connectors: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE data_sources
		SET lifecycle_status='suspended', is_enabled=FALSE, updated_at=NOW()
		WHERE university_id=$1 AND id<>$2 AND lifecycle_status='active'`,
		target.UniversityID, target.SourceID); err != nil {
		return nil, fmt.Errorf("activate connector: suspend previous source: %w", err)
	}
	if _, err = tx.ExecContext(ctx,
		`UPDATE connector_clients SET status='active', updated_at=NOW() WHERE id=$1`, connectorID,
	); err != nil {
		return nil, fmt.Errorf("activate connector: enable connector: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE data_sources
		SET lifecycle_status='active', is_enabled=TRUE, archived_at=NULL, updated_at=NOW()
		WHERE id=$1`, target.SourceID); err != nil {
		return nil, fmt.Errorf("activate connector: enable source: %w", err)
	}
	if _, err = tx.ExecContext(ctx,
		`UPDATE universities SET is_active=TRUE, updated_at=NOW() WHERE id=$1`, target.UniversityID,
	); err != nil {
		return nil, fmt.Errorf("activate connector: enable university: %w", err)
	}
	snapshot, err := applyPublicationSnapshot(
		ctx, tx, row, target.AdapterType, target.UniversityID, actorID, reviewNote, hook, false,
	)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `
		WITH updated AS (
			UPDATE connector_ingestion_runs
			SET status='published', group_count=$3, lesson_count=$4,
				error_message='', completed_at=NOW(), claimed_at=NULL
			WHERE connector_id=$1 AND parser_snapshot_id=$2
			RETURNING connector_id
		)
		UPDATE connector_clients c SET last_snapshot_at=NOW(), updated_at=NOW()
		FROM updated WHERE c.id=updated.connector_id`,
		connectorID, snapshotID, snapshot.GroupCount, snapshot.LessonCount); err != nil {
		return nil, fmt.Errorf("activate connector: complete ingestion: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("activate connector: commit: %w", err)
	}
	return snapshot, nil
}
