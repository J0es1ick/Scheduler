package connectors

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

var (
	ErrConnectorNotFound    = errors.New("connector not found")
	ErrConnectorReplay      = errors.New("connector request replayed")
	ErrConnectorRateLimit   = errors.New("connector rate limit exceeded")
	ErrIngestionDuplicate   = errors.New("ingestion already exists")
	ErrActiveSourceConflict = errors.New("another source is already active for this university")
)

const connectorIngestionLease = 2 * time.Minute

type ConnectorRepository struct {
	db *sqlx.DB
}

type CreateConnectorParams struct {
	ConnectorID        string
	SourceID           string
	UniversityID       string
	UniversityName     string
	UniversityFullName string
	ScheduleURL        string
	Timezone           string
	Locale             string
	DisplayName        string
	Description        string
	MaintainerName     string
	MaintainerURL      string
	KeyID              string
	PublicKey          []byte
	CreatedBy          string
	QualityPolicy      domain.SourceQualityPolicy
	IntegrationMode    string
	ParserID           string
	AdapterType        string
	SourceConfig       string
	UpdateInterval     int
}

func NewConnectorRepository(db *sqlx.DB) *ConnectorRepository {
	return &ConnectorRepository{db: db}
}

func (r *ConnectorRepository) Create(ctx context.Context, params CreateConnectorParams) (*domain.ConnectorClient, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("create connector: begin: %w", err)
	}
	defer tx.Rollback()

	if params.Timezone == "" {
		params.Timezone = "Europe/Moscow"
	}
	if params.Locale == "" {
		params.Locale = "ru-RU"
	}
	if params.IntegrationMode == "" {
		params.IntegrationMode = domain.IntegrationModeExternalPush
	}
	if params.AdapterType == "" {
		params.AdapterType = domain.IntegrationModeExternalPush
	}
	if params.SourceConfig == "" {
		params.SourceConfig = "{}"
	}
	if params.UpdateInterval <= 0 {
		params.UpdateInterval = 3600
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO universities (
			id, name, full_name, schedule_url, timezone, locale, is_active, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,FALSE,NOW(),NOW())
		ON CONFLICT (id) DO NOTHING`,
		params.UniversityID, params.UniversityName, params.UniversityFullName,
		params.ScheduleURL, params.Timezone, params.Locale,
	); err != nil {
		return nil, fmt.Errorf("create connector university: %w", err)
	}

	var config map[string]json.RawMessage
	if err = json.Unmarshal([]byte(params.SourceConfig), &config); err != nil {
		return nil, fmt.Errorf("create connector config: %w", err)
	}
	if config == nil {
		config = map[string]json.RawMessage{}
	}
	config["candidate_institution"], err = json.Marshal(domain.SnapshotInstitutionMetadata{Name: params.UniversityName, FullName: params.UniversityFullName, ScheduleURL: params.ScheduleURL, Timezone: params.Timezone, Locale: params.Locale})
	if err != nil {
		return nil, err
	}
	encodedConfig, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	params.SourceConfig = string(encodedConfig)
	policy, err := json.Marshal(params.QualityPolicy)
	if err != nil {
		return nil, fmt.Errorf("create connector policy: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO data_sources (
			id, university_id, adapter_type, config, is_enabled, update_interval,
			last_error, lifecycle_status, quality_policy, created_at, updated_at
		) VALUES ($1,$2,$3,$4,FALSE,$5,'','draft',$6::jsonb,NOW(),NOW())`,
		params.SourceID, params.UniversityID, params.AdapterType, params.SourceConfig,
		params.UpdateInterval, policy,
	); err != nil {
		return nil, fmt.Errorf("create connector source: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO connector_clients (
			id, data_source_id, display_name, description, maintainer_name,
			maintainer_url, key_id, public_key, status, created_by,
			integration_mode, parser_id
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'draft',$9,$10,$11)`,
		params.ConnectorID, params.SourceID, params.DisplayName, params.Description,
		params.MaintainerName, params.MaintainerURL, params.KeyID, params.PublicKey, params.CreatedBy,
		params.IntegrationMode, params.ParserID,
	); err != nil {
		return nil, fmt.Errorf("create connector client: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("create connector: commit: %w", err)
	}
	return r.Get(ctx, params.ConnectorID)
}

const connectorColumns = `
	c.id, c.data_source_id, ds.university_id, u.name AS university_name,
	c.display_name, c.description, c.maintainer_name, c.maintainer_url,
	c.integration_mode, c.parser_id,
	c.key_id, c.public_key, c.status, c.rate_limit_per_minute,
	c.max_payload_bytes,
	COALESCE(c.last_seen_at, ds.last_run_at) AS last_seen_at,
	COALESCE(c.last_snapshot_at, (
		SELECT MAX(ps.created_at) FROM parser_snapshots ps WHERE ps.data_source_id=ds.id
	)) AS last_snapshot_at,
	c.created_by, c.created_at, c.updated_at, ds.quality_policy`

func (r *ConnectorRepository) Get(ctx context.Context, connectorID string) (*domain.ConnectorClient, error) {
	var connector domain.ConnectorClient
	err := r.db.GetContext(ctx, &connector, `SELECT `+connectorColumns+`
		FROM connector_clients c
		JOIN data_sources ds ON ds.id=c.data_source_id
		JOIN universities u ON u.id=ds.university_id
		WHERE c.id=$1`, connectorID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrConnectorNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get connector %s: %w", connectorID, err)
	}
	return &connector, nil
}

func (r *ConnectorRepository) List(ctx context.Context) ([]domain.ConnectorClient, error) {
	items := []domain.ConnectorClient{}
	if err := r.db.SelectContext(ctx, &items, `SELECT `+connectorColumns+`
		FROM connector_clients c
		JOIN data_sources ds ON ds.id=c.data_source_id
		JOIN universities u ON u.id=ds.university_id
		ORDER BY c.created_at DESC`); err != nil {
		return nil, fmt.Errorf("list connectors: %w", err)
	}
	return items, nil
}

func (r *ConnectorRepository) UseNonce(ctx context.Context, connectorID, nonce string, expiresAt time.Time, limit int) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `
		SELECT pg_advisory_xact_lock(
			hashtext('scheduler-connector-rate-limit'), hashtext($1)
		)`, connectorID); err != nil {
		return fmt.Errorf("lock connector rate limit %s: %w", connectorID, err)
	}
	if _, err = tx.ExecContext(ctx, `
		DELETE FROM connector_request_nonces
		WHERE connector_id=$1 AND expires_at<NOW()`, connectorID); err != nil {
		return err
	}
	var recent int
	if err = tx.GetContext(ctx, &recent, `
		SELECT COUNT(*)::int FROM connector_request_nonces
		WHERE connector_id=$1 AND created_at>NOW()-INTERVAL '1 minute'`, connectorID); err != nil {
		return err
	}
	if recent >= limit {
		return ErrConnectorRateLimit
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO connector_request_nonces (connector_id, nonce, expires_at)
		VALUES ($1,$2,$3)`, connectorID, nonce, expiresAt); err != nil {
		if isUniqueViolation(err) {
			return ErrConnectorReplay
		}
		return fmt.Errorf("store connector nonce: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE connector_clients SET last_seen_at=NOW() WHERE id=$1`, connectorID); err != nil {
		return err
	}
	return tx.Commit()
}

func isUniqueViolation(err error) bool {
	type sqlState interface{ SQLState() string }
	var state sqlState
	return errors.As(err, &state) && state.SQLState() == "23505"
}

func IsActiveSourceConflict(err error) bool {
	var postgresError *pgconn.PgError
	return errors.As(err, &postgresError) &&
		postgresError.Code == "23505" &&
		postgresError.ConstraintName == "idx_data_sources_one_active_per_university"
}
