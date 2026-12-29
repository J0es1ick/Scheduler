package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/groupidentity"
)

func loadGroupSourceIdentityMappings(
	ctx context.Context,
	queryer sqlx.QueryerContext,
	dataSourceID string,
) (map[string]domain.GroupSourceIdentityMapping, error) {
	var rows []domain.GroupSourceIdentityMapping
	if err := sqlx.SelectContext(ctx, queryer, &rows, `
		SELECT data_source_id, external_group_id, group_id, expected_name, created_at, updated_at
		FROM group_source_identity_mappings
		WHERE data_source_id=$1`, dataSourceID); err != nil {
		return nil, fmt.Errorf("load group source identity mappings: %w", err)
	}
	result := make(map[string]domain.GroupSourceIdentityMapping, len(rows))
	for _, row := range rows {
		result[row.ExternalGroupID] = row
	}
	return result, nil
}

func (r *GroupRepository) GroupSourceIdentityMappings(
	ctx context.Context,
	dataSourceID string,
) (map[string]domain.GroupSourceIdentityMapping, error) {
	return loadGroupSourceIdentityMappings(ctx, r.db, dataSourceID)
}

func (r *GroupRepository) RecordIdentityConflict(
	ctx context.Context,
	dataSourceID string,
	universityID string,
	conflict *groupidentity.ConflictError,
) error {
	if conflict == nil {
		return nil
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("record group identity conflict: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var sourceUniversityID string
	if err = tx.GetContext(ctx, &sourceUniversityID,
		`SELECT university_id FROM data_sources WHERE id=$1`, dataSourceID,
	); err != nil {
		return fmt.Errorf("record group identity conflict: load source: %w", err)
	}
	if sourceUniversityID != universityID {
		return fmt.Errorf(
			"record group identity conflict: source %s belongs to university %s, expected %s",
			dataSourceID, sourceUniversityID, universityID,
		)
	}
	if err = lockUniversityPublication(ctx, tx, sourceUniversityID); err != nil {
		return fmt.Errorf("record group identity conflict: %w", err)
	}

	var currentMapping struct {
		ExpectedName string `db:"expected_name"`
		GroupName    string `db:"group_name"`
	}
	err = tx.GetContext(ctx, &currentMapping, `
		SELECT mapping.expected_name, group_row.name AS group_name
		FROM group_source_identity_mappings mapping
		JOIN groups group_row ON group_row.id=mapping.group_id
		WHERE mapping.data_source_id=$1 AND mapping.external_group_id=$2
		FOR UPDATE OF mapping, group_row`, dataSourceID, conflict.ExternalGroupID)
	if err == nil &&
		strings.TrimSpace(currentMapping.ExpectedName) == strings.TrimSpace(conflict.IncomingName) &&
		strings.TrimSpace(currentMapping.GroupName) == strings.TrimSpace(conflict.IncomingName) {
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("record group identity conflict: commit resolved mapping: %w", err)
		}
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("record group identity conflict: inspect resolved mapping: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO group_identity_conflicts (
			id, data_source_id, university_id, external_group_id,
			existing_group_id, existing_name, incoming_name
		) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (data_source_id, external_group_id) DO UPDATE SET
			university_id=EXCLUDED.university_id,
			existing_group_id=EXCLUDED.existing_group_id,
			existing_name=EXCLUDED.existing_name,
			incoming_name=EXCLUDED.incoming_name,
			status='pending', resolution='', resolved_group_id=NULL,
			resolved_by='', resolved_at=NULL,
			last_seen_at=NOW(), occurrences=group_identity_conflicts.occurrences+1`,
		uuid.NewString(), dataSourceID, universityID, conflict.ExternalGroupID,
		conflict.ExistingGroupID, conflict.ExistingName, conflict.IncomingName,
	)
	if err != nil {
		return fmt.Errorf("record group identity conflict: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("record group identity conflict: commit: %w", err)
	}
	return nil
}

func (r *GroupRepository) ClearPendingIdentityConflicts(ctx context.Context, dataSourceID string) error {
	if _, err := r.db.ExecContext(ctx, `
		DELETE FROM group_identity_conflicts
		WHERE data_source_id=$1 AND status='pending'`, dataSourceID); err != nil {
		return fmt.Errorf("clear pending group identity conflicts: %w", err)
	}
	return nil
}
