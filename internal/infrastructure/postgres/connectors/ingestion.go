package connectors

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (r *ConnectorRepository) Enqueue(
	ctx context.Context,
	connectorID, externalSnapshotID, schemaVersion, idempotencyKey, digest string,
	payload json.RawMessage,
) (*domain.ConnectorIngestionRun, bool, error) {
	id := uuid.NewString()
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO connector_ingestion_runs (
			id, connector_id, external_snapshot_id, schema_version,
			idempotency_key, payload_sha256, payload
		) VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb)`,
		id, connectorID, externalSnapshotID, schemaVersion, idempotencyKey, digest, payload,
	)
	if err != nil {
		if !isUniqueViolation(err) {
			return nil, false, fmt.Errorf("enqueue connector snapshot: %w", err)
		}
		var existingID string
		if getErr := r.db.GetContext(ctx, &existingID, `
			SELECT id FROM connector_ingestion_runs
			WHERE connector_id=$1 AND (external_snapshot_id=$2 OR idempotency_key=$3)
			ORDER BY received_at DESC LIMIT 1`, connectorID, externalSnapshotID, idempotencyKey); getErr != nil {
			return nil, false, fmt.Errorf("load duplicate ingestion: %w", getErr)
		}
		run, getErr := r.Run(ctx, connectorID, existingID)
		return run, true, getErr
	}
	run, err := r.Run(ctx, connectorID, id)
	return run, false, err
}

const ingestionColumns = `
	r.id, r.connector_id, c.data_source_id, r.external_snapshot_id,
	r.ingestion_sequence, r.schema_version, r.idempotency_key, r.payload_sha256, r.payload,
	r.status, r.attempts, r.error_message,
	COALESCE(r.parser_snapshot_id, '') AS parser_snapshot_id,
	r.group_count, r.lesson_count, r.next_attempt_at, r.claimed_at,
	r.claim_token, r.lease_expires_at,
	r.received_at, r.completed_at`

func (r *ConnectorRepository) Run(ctx context.Context, connectorID, runID string) (*domain.ConnectorIngestionRun, error) {
	var run domain.ConnectorIngestionRun
	err := r.db.GetContext(ctx, &run, `SELECT `+ingestionColumns+`
		FROM connector_ingestion_runs r
		JOIN connector_clients c ON c.id=r.connector_id
		WHERE r.connector_id=$1 AND r.id=$2`, connectorID, runID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrConnectorNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get connector ingestion %s: %w", runID, err)
	}
	return &run, nil
}

func (r *ConnectorRepository) ListRuns(ctx context.Context, connectorID string, limit int) ([]domain.ConnectorIngestionRun, error) {
	if limit < 1 {
		limit = 1
	}
	if limit > 200 {
		limit = 200
	}
	items := []domain.ConnectorIngestionRun{}
	if err := r.db.SelectContext(ctx, &items, `SELECT `+ingestionColumns+`
		FROM connector_ingestion_runs r
		JOIN connector_clients c ON c.id=r.connector_id
		WHERE ($1='' OR r.connector_id=$1)
		ORDER BY r.received_at DESC LIMIT $2`, connectorID, limit); err != nil {
		return nil, fmt.Errorf("list connector ingestions: %w", err)
	}
	for index := range items {
		items[index].Payload = nil
	}
	return items, nil
}

func (r *ConnectorRepository) ClaimNext(ctx context.Context) (*domain.ConnectorIngestionRun, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `
		UPDATE connector_ingestion_runs
		SET status='received', claimed_at=NULL, claim_token='',
			lease_expires_at=NULL, next_attempt_at=NOW()
		WHERE status='processing'
		  AND COALESCE(lease_expires_at, claimed_at + INTERVAL '2 minutes', NOW()-INTERVAL '1 second')<NOW()`); err != nil {
		return nil, err
	}
	var id string
	err = tx.GetContext(ctx, &id, `
		SELECT r.id
		FROM connector_ingestion_runs r
		JOIN connector_clients c ON c.id=r.connector_id
		WHERE r.status='received' AND r.next_attempt_at<=NOW()
		  AND c.status IN ('testing','pending_review','active')
		ORDER BY r.received_at
		FOR UPDATE OF r SKIP LOCKED
		LIMIT 1`)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	claimToken := uuid.NewString()
	if _, err = tx.ExecContext(ctx, `
		UPDATE connector_ingestion_runs
		SET status='processing', claimed_at=NOW(), attempts=attempts+1,
			claim_token=$2, lease_expires_at=NOW()+($3 * INTERVAL '1 second')
		WHERE id=$1`, id, claimToken, int(connectorIngestionLease/time.Second)); err != nil {
		return nil, err
	}
	var run domain.ConnectorIngestionRun
	if err = tx.GetContext(ctx, &run, `SELECT `+ingestionColumns+`
		FROM connector_ingestion_runs r
		JOIN connector_clients c ON c.id=r.connector_id
		WHERE r.id=$1`, id); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &run, nil
}

func (r *ConnectorRepository) Complete(
	ctx context.Context,
	runID, claimToken, status, parserSnapshotID string,
	groupCount, lessonCount int,
) error {
	return CompleteIngestionTx(
		ctx, r.db, runID, claimToken, status, parserSnapshotID, groupCount, lessonCount,
	)
}

func CompleteIngestionTx(
	ctx context.Context,
	executor sqlx.ExtContext,
	runID, claimToken, status, parserSnapshotID string,
	groupCount, lessonCount int,
) error {
	result, err := executor.ExecContext(ctx, `
		WITH updated AS (
			UPDATE connector_ingestion_runs
			SET status=$3, parser_snapshot_id=NULLIF($4,''), group_count=$5,
				lesson_count=$6, error_message='', completed_at=NOW(), claimed_at=NULL,
				claim_token='', lease_expires_at=NULL
			WHERE id=$1 AND claim_token=$2 AND status='processing'
			  AND lease_expires_at>clock_timestamp()
			RETURNING connector_id
		)
		UPDATE connector_clients c
		SET last_snapshot_at=NOW(), updated_at=NOW()
		FROM updated WHERE c.id=updated.connector_id`,
		runID, claimToken, status, parserSnapshotID, groupCount, lessonCount)
	if err != nil {
		return fmt.Errorf("complete connector ingestion %s: %w", runID, err)
	}
	if count, countErr := result.RowsAffected(); countErr != nil || count != 1 {
		if countErr != nil {
			return fmt.Errorf("complete connector ingestion %s: count update: %w", runID, countErr)
		}
		return fmt.Errorf("%w: %s", domain.ErrConnectorClaimLost, runID)
	}
	return nil
}

func (r *ConnectorRepository) Fail(ctx context.Context, runID, claimToken string, runErr error, retryable bool) error {
	message := runErr.Error()
	if len(message) > 4000 {
		message = message[:4000]
	}
	status := domain.IngestionStatusFailed
	if retryable {
		status = domain.IngestionStatusReceived
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE connector_ingestion_runs
		SET status=$3, error_message=$4, claimed_at=NULL,
			claim_token='', lease_expires_at=NULL,
			next_attempt_at=CASE WHEN $3='received'
				THEN NOW()+LEAST(3600, 15*POWER(2, LEAST(attempts, 8))) * INTERVAL '1 second'
				ELSE next_attempt_at END,
			completed_at=CASE WHEN $3='failed' THEN NOW() ELSE NULL END
		WHERE id=$1 AND claim_token=$2 AND status='processing'
		  AND lease_expires_at>clock_timestamp()`, runID, claimToken, status, message)
	if err != nil {
		return fmt.Errorf("fail connector ingestion %s: %w", runID, err)
	}
	if count, countErr := result.RowsAffected(); countErr != nil || count != 1 {
		if countErr != nil {
			return fmt.Errorf("fail connector ingestion %s: count update: %w", runID, countErr)
		}
		return fmt.Errorf("%w: %s", domain.ErrConnectorClaimLost, runID)
	}
	return nil
}

func (r *ConnectorRepository) RenewClaim(ctx context.Context, runID, claimToken string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE connector_ingestion_runs
		SET lease_expires_at=NOW()+($3 * INTERVAL '1 second')
		WHERE id=$1 AND claim_token=$2 AND status='processing'
		  AND lease_expires_at>clock_timestamp()`,
		runID, claimToken, int(connectorIngestionLease/time.Second))
	if err != nil {
		return fmt.Errorf("renew connector ingestion %s: %w", runID, err)
	}
	if count, countErr := result.RowsAffected(); countErr != nil || count != 1 {
		if countErr != nil {
			return fmt.Errorf("renew connector ingestion %s: count update: %w", runID, countErr)
		}
		return fmt.Errorf("%w: %s", domain.ErrConnectorClaimLost, runID)
	}
	return nil
}
