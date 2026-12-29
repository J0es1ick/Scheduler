package connectors

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (r *ConnectorRepository) UpdateStatus(ctx context.Context, connectorID, status string) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var source struct {
		ID           string `db:"id"`
		UniversityID string `db:"university_id"`
	}
	if err = tx.GetContext(ctx, &source, `
		SELECT ds.id, ds.university_id
		FROM connector_clients c
		JOIN data_sources ds ON ds.id=c.data_source_id
		WHERE c.id=$1
		FOR UPDATE OF c, ds`, connectorID); errors.Is(err, sql.ErrNoRows) {
		return ErrConnectorNotFound
	} else if err != nil {
		return fmt.Errorf("load connector source: %w", err)
	}
	if status == domain.ConnectorStatusActive {
		if _, err = tx.ExecContext(ctx,
			`SELECT pg_advisory_xact_lock(hashtext('scheduler-source-activation'), hashtext($1))`,
			source.UniversityID,
		); err != nil {
			return fmt.Errorf("lock connector university: %w", err)
		}
		var competingSource string
		err = tx.GetContext(ctx, &competingSource, `
			SELECT id FROM data_sources
			WHERE university_id=$1 AND lifecycle_status='active' AND id<>$2
			LIMIT 1`, source.UniversityID, source.ID)
		if err == nil {
			return fmt.Errorf("%w: %s", ErrActiveSourceConflict, competingSource)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check active university source: %w", err)
		}
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE connector_clients SET status=$2, updated_at=NOW() WHERE id=$1`, connectorID, status)
	if err != nil {
		return err
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return ErrConnectorNotFound
	}
	enabled := status == domain.ConnectorStatusActive
	lifecycle := status
	if _, err = tx.ExecContext(ctx, `
		UPDATE data_sources ds SET lifecycle_status=$2, is_enabled=$3,
			archived_at=CASE WHEN $2='archived' THEN NOW() ELSE NULL END,
			updated_at=NOW()
		FROM connector_clients c WHERE c.id=$1 AND ds.id=c.data_source_id`, connectorID, lifecycle, enabled); err != nil {
		if IsActiveSourceConflict(err) {
			return ErrActiveSourceConflict
		}
		return err
	}
	if enabled {
		if _, err = tx.ExecContext(ctx, `
			UPDATE universities u SET is_active=TRUE, updated_at=NOW()
			FROM data_sources ds JOIN connector_clients c ON c.data_source_id=ds.id
			WHERE c.id=$1 AND u.id=ds.university_id`, connectorID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *ConnectorRepository) RotateKey(ctx context.Context, connectorID, keyID string, publicKey []byte) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE connector_clients
		SET key_id=$2, public_key=$3, updated_at=NOW()
		WHERE id=$1 AND status<>'archived'`, connectorID, keyID, publicKey)
	if err != nil {
		return fmt.Errorf("rotate connector key: %w", err)
	}
	if count, _ := result.RowsAffected(); count == 0 {
		return ErrConnectorNotFound
	}
	return nil
}
