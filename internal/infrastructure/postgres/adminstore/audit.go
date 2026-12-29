package adminstore

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Store) WriteAudit(ctx context.Context, actor backoffice.AdminIdentity, action, objectType, objectID string, details any, ipAddress string) error {
	return insertAudit(ctx, s.db, actor, action, objectType, objectID, details, ipAddress)
}

func insertAudit(ctx context.Context, db sqlx.ExecerContext, actor backoffice.AdminIdentity, action, objectType, objectID string, details any, ipAddress string) error {
	payload, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("admin marshal audit details: %w", err)
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO admin_audit_logs
			(id, actor_id, actor_name, action, object_type, object_id, details, ip_address, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8,NOW())`,
		uuid.NewString(), actor.ID, actor.Name, action, objectType, objectID, payload, ipAddress)
	if err != nil {
		return fmt.Errorf("admin write audit: %w", err)
	}
	return nil
}

func (s *Store) AuditLogs(ctx context.Context, limit int) ([]backoffice.AuditLogView, error) {
	limit = clamp(limit, 1, 250)
	var logs []backoffice.AuditLogView
	if err := s.db.SelectContext(ctx, &logs, `
		SELECT id, actor_id, actor_name, action, object_type, object_id,
			details, ip_address, created_at
		FROM admin_audit_logs ORDER BY created_at DESC LIMIT $1`, limit); err != nil {
		return nil, fmt.Errorf("admin list audit logs: %w", err)
	}
	for i := range logs {
		logs[i].Details = make(map[string]any)
		_ = json.Unmarshal(logs[i].DetailsRaw, &logs[i].Details)
	}
	return logs, nil
}
