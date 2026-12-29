package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/ingestion"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/groupidentity"
)

func (r *ParserSnapshotRepository) Approve(
	ctx context.Context,
	snapshotID, actorID, reviewNote string,
) (*domain.ParserSnapshot, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("approve snapshot: begin: %w", err)
	}
	defer tx.Rollback()

	row, err := loadPublicationSnapshot(ctx, tx, snapshotID, true)
	if err != nil {
		return nil, err
	}
	if !row.Publishable {
		return nil, fmt.Errorf("snapshot %s is structurally invalid", snapshotID)
	}
	if row.Status == domain.SnapshotStatusRejected {
		return nil, fmt.Errorf("snapshot %s was rejected", snapshotID)
	}
	var lifecycle string
	if err = tx.GetContext(ctx, &lifecycle,
		`SELECT lifecycle_status FROM data_sources WHERE id=$1 FOR UPDATE`, row.DataSourceID,
	); err != nil {
		return nil, fmt.Errorf("approve snapshot: load source: %w", err)
	}
	if lifecycle == domain.ConnectorStatusActive {
		return nil, fmt.Errorf("snapshot %s belongs to an active source and must be published", snapshotID)
	}
	now := time.Now()
	if _, err = tx.ExecContext(ctx, `
		UPDATE parser_snapshots
		SET status='approved', reviewed_by=$2, review_note=$3, reviewed_at=$4
		WHERE id=$1`, snapshotID, actorID, reviewNote, now); err != nil {
		return nil, fmt.Errorf("approve snapshot: update: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("approve snapshot: commit: %w", err)
	}
	snapshot, err := decodeParserSnapshot(*row)
	if err != nil {
		return nil, err
	}
	snapshot.Status = domain.SnapshotStatusApproved
	snapshot.ReviewedAt = &now
	snapshot.ReviewedBy = actorID
	snapshot.ReviewNote = reviewNote
	return snapshot, nil
}

func (r *ParserSnapshotRepository) PublishWithHook(
	ctx context.Context,
	snapshotID, actorID, reviewNote string,
	hook ingestion.PublicationHook,
) (*domain.ParserSnapshot, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("publish snapshot: begin: %w", err)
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
		return nil, fmt.Errorf("publish snapshot: load source university: %w", err)
	}
	if err = lockUniversityPublication(ctx, tx, universityID); err != nil {
		return nil, err
	}
	row, err = loadPublicationSnapshot(ctx, tx, snapshotID, true)
	if err != nil {
		return nil, err
	}
	var source publicationSource
	if err = tx.GetContext(ctx, &source, `
		SELECT adapter_type, lifecycle_status, university_id, is_enabled
		FROM data_sources WHERE id=$1 FOR UPDATE`, row.DataSourceID); err != nil {
		return nil, fmt.Errorf("publish snapshot: lock source: %w", err)
	}
	if source.Lifecycle != domain.ConnectorStatusActive {
		return nil, fmt.Errorf("publish snapshot: source %s is not active", row.DataSourceID)
	}
	if !source.IsEnabled {
		return nil, fmt.Errorf("publish snapshot: source %s is disabled", row.DataSourceID)
	}
	snapshot, err := applyPublicationSnapshot(
		ctx, tx, row, source.AdapterType, source.UniversityID, actorID, reviewNote, hook, true,
	)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("publish snapshot: commit: %w", err)
	}
	return snapshot, nil
}

type publicationSource struct {
	AdapterType  string `db:"adapter_type"`
	Lifecycle    string `db:"lifecycle_status"`
	UniversityID string `db:"university_id"`
	IsEnabled    bool   `db:"is_enabled"`
}

type connectorPublicationTarget struct {
	SourceID     string `db:"data_source_id"`
	UniversityID string `db:"university_id"`
	AdapterType  string `db:"adapter_type"`
}

func lockUniversityPublication(ctx context.Context, tx *sqlx.Tx, universityID string) error {
	if _, err := tx.ExecContext(ctx,
		`SELECT pg_advisory_xact_lock(hashtext('scheduler-snapshot-publication'), hashtext($1))`,
		universityID,
	); err != nil {
		return fmt.Errorf("acquire university publication lock: %w", err)
	}
	return nil
}

func loadPublicationSnapshot(
	ctx context.Context,
	tx *sqlx.Tx,
	snapshotID string,
	forUpdate bool,
) (*parserSnapshotRow, error) {
	query := `SELECT ` + parserSnapshotColumns + ` FROM parser_snapshots WHERE id=$1`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	var row parserSnapshotRow
	if err := tx.GetContext(ctx, &row, query, snapshotID); errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	} else if err != nil {
		return nil, fmt.Errorf("load parser snapshot %s: %w", snapshotID, err)
	}
	return &row, nil
}

func applyPublicationSnapshot(
	ctx context.Context,
	tx *sqlx.Tx,
	row *parserSnapshotRow,
	_ string, universityID, actorID, reviewNote string,
	hook ingestion.PublicationHook,
	finalizeParseLog bool,
) (*domain.ParserSnapshot, error) {
	if !row.Publishable {
		return nil, fmt.Errorf("snapshot %s is structurally invalid", row.ID)
	}
	if row.Status == domain.SnapshotStatusRejected {
		return nil, fmt.Errorf("snapshot %s was rejected", row.ID)
	}
	snapshot, err := decodeParserSnapshot(*row)
	if err != nil {
		return nil, err
	}
	payload := snapshot.Payload
	if payload.UniversityID != universityID {
		return nil, fmt.Errorf(
			"snapshot %s belongs to university %s, expected %s",
			row.ID, payload.UniversityID, universityID,
		)
	}

	if row.PublishedAt == nil && payload.IngestionSequence > 0 {
		result, orderErr := tx.ExecContext(ctx, `UPDATE data_sources SET last_published_ingestion_sequence=$2
   WHERE id=$1 AND last_published_ingestion_sequence<$2`, row.DataSourceID, payload.IngestionSequence)
		if orderErr != nil {
			return nil, orderErr
		}
		count, countErr := result.RowsAffected()
		if countErr != nil {
			return nil, countErr
		}
		if count != 1 {
			return nil, domain.ErrConnectorSuperseded
		}
	}
	payload = normalizeParityRecurrence(payload)
	var existingGroups []domain.Group
	if err = tx.SelectContext(ctx, &existingGroups, `
		SELECT id, university_id, name, is_active, source_active,
			manually_disabled, created_at, updated_at
		FROM groups WHERE university_id=$1`, universityID); err != nil {
		return nil, fmt.Errorf("publish snapshot: load group identities: %w", err)
	}
	mappings, err := loadGroupSourceIdentityMappings(ctx, tx, row.DataSourceID)
	if err != nil {
		return nil, fmt.Errorf("publish snapshot: %w", err)
	}
	payload, _, discoveredMappings, err := groupidentity.Resolve(payload, existingGroups, mappings)
	if err != nil {
		return nil, fmt.Errorf("publish snapshot: reconcile group identities: %w", err)
	}
	payload, err = reconcileLessonIdentities(ctx, tx, payload, row.DataSourceID)
	if err != nil {
		return nil, err
	}
	snapshot.Payload = payload
	var beforeLessons []domain.Lesson
	if err = tx.SelectContext(ctx, &beforeLessons,
		lessonSelect+` WHERE university_id=$1 ORDER BY group_id, day_of_week, time_start`,
		universityID,
	); err != nil {
		return nil, fmt.Errorf("publish snapshot: capture notification baseline: %w", err)
	}
	var beforeSemesters []domain.Semester
	if err = tx.SelectContext(ctx, &beforeSemesters, `SELECT * FROM semesters WHERE university_id=$1`, universityID); err != nil {
		return nil, err
	}
	canonicalPayload, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("publish snapshot: encode canonical payload: %w", err)
	}
	if err = applyPublicationMetadata(ctx, tx, payload); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE groups
		SET source_active=FALSE, is_active=FALSE, updated_at=NOW()
		WHERE university_id=$1 AND (source_active OR is_active)`, universityID); err != nil {
		return nil, fmt.Errorf("publish snapshot: deactivate groups: %w", err)
	}
	for _, group := range payload.Groups {
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO groups (
				id, university_id, name, is_active, source_active,
				manually_disabled, created_at, updated_at
			)
			VALUES ($1,$2,$3,TRUE,TRUE,FALSE,NOW(),NOW())
			ON CONFLICT (id) DO UPDATE SET
				university_id=EXCLUDED.university_id, name=EXCLUDED.name,
				source_active=TRUE,
				is_active=NOT groups.manually_disabled,
				updated_at=NOW()`,
			group.ID, group.UniversityID, group.Name); err != nil {
			return nil, fmt.Errorf("publish snapshot: group %s: %w", group.ID, err)
		}
	}
	for externalID, mapping := range discoveredMappings {
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO group_source_identity_mappings (
				data_source_id, external_group_id, group_id, expected_name
			) VALUES ($1,$2,$3,$4)
			ON CONFLICT (data_source_id, external_group_id) DO UPDATE SET
				group_id=EXCLUDED.group_id,
				expected_name=EXCLUDED.expected_name,
				updated_at=NOW()`,
			row.DataSourceID, externalID, mapping.GroupID, mapping.ExpectedName); err != nil {
			return nil, fmt.Errorf("publish snapshot: save group identity mapping %s: %w", externalID, err)
		}
	}
	if err = storeLessonIdentities(ctx, tx, payload); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx,
		`DELETE FROM lessons WHERE university_id=$1`, universityID,
	); err != nil {
		return nil, fmt.Errorf("publish snapshot: clear lessons: %w", err)
	}
	if err = insertPublicationLessons(ctx, tx, payload); err != nil {
		return nil, err
	}
	now := time.Now()
	if _, err = tx.ExecContext(ctx, `
		UPDATE parser_snapshots
		SET status='published', reviewed_by=CASE WHEN $2='' THEN reviewed_by ELSE $2 END,
			review_note=CASE WHEN $2='' THEN review_note ELSE $3 END,
			reviewed_at=CASE WHEN $2='' THEN reviewed_at ELSE $4 END,
			published_at=$4, payload=$5::jsonb
		WHERE id=$1`, row.ID, actorID, reviewNote, now, canonicalPayload); err != nil {
		return nil, fmt.Errorf("publish snapshot: mark published: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE data_sources
		SET current_snapshot_id=$2, last_success_at=$3, last_run_at=$3,
			last_error='', consecutive_failures=0, next_retry_at=NULL, updated_at=$3
		WHERE id=$1`, row.DataSourceID, row.ID, now); err != nil {
		return nil, fmt.Errorf("publish snapshot: update source: %w", err)
	}
	if finalizeParseLog && row.ParseLogID != "" {
		result, finalizeErr := tx.ExecContext(ctx, `
			UPDATE parse_logs
			SET finished_at=NOW(), status='success', records_fetched=$2,
				error_message=NULL
			WHERE id=$1 AND status='running'`, row.ParseLogID, row.LessonCount)
		if finalizeErr != nil {
			return nil, fmt.Errorf("publish snapshot: finalize parse log: %w", finalizeErr)
		}
		if count, countErr := result.RowsAffected(); countErr != nil || count != 1 {
			if countErr != nil {
				return nil, fmt.Errorf("publish snapshot: count finalized parse log: %w", countErr)
			}
			var existingStatus string
			if statusErr := tx.GetContext(ctx, &existingStatus,
				`SELECT status FROM parse_logs WHERE id=$1`, row.ParseLogID); statusErr != nil {
				return nil, fmt.Errorf("publish snapshot: inspect parse log finalization: %w", statusErr)
			}
			if existingStatus != "success" && existingStatus != "quarantined" {
				return nil, fmt.Errorf("publish snapshot: parse log %s has invalid status %s", row.ParseLogID, existingStatus)
			}
		}
	}
	if err = markPersonalPublicationChanges(ctx, tx, universityID, beforeLessons, beforeSemesters); err != nil {
		return nil, err
	}
	if hook != nil {
		if err = hook(ctx, &SnapshotPublication{tx: tx, beforeLessons: beforeLessons, beforeSemesters: beforeSemesters}); err != nil {
			return nil, fmt.Errorf("publish snapshot: transactional hook: %w", err)
		}
	}
	snapshot.Status = domain.SnapshotStatusPublished
	snapshot.PublishedAt = &now
	if actorID != "" {
		snapshot.ReviewedAt = &now
		snapshot.ReviewedBy = actorID
		snapshot.ReviewNote = reviewNote
	}
	return snapshot, nil
}
