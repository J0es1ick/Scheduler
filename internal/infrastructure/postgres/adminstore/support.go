package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Store) SupportRequests(ctx context.Context, status, requestType, queryText string, limit int) ([]backoffice.SupportRequestView, error) {
	limit = clamp(limit, 1, 250)
	where := []string{"TRUE"}
	args := make([]any, 0, 4)
	if status != "" {
		args = append(args, status)
		where = append(where, fmt.Sprintf("r.status=$%d", len(args)))
	}
	if requestType != "" {
		args = append(args, requestType)
		where = append(where, fmt.Sprintf("r.request_type=$%d", len(args)))
	}
	if queryText != "" {
		args = append(args, "%"+queryText+"%")
		position := len(args)
		where = append(where, fmt.Sprintf(
			"(r.id ILIKE $%d OR r.details ILIKE $%d OR u.id ILIKE $%d OR u.username ILIKE $%d)",
			position, position, position, position,
		))
	}
	args = append(args, limit)
	query := fmt.Sprintf(`
		SELECT r.id, r.user_id, COALESCE(u.username, '') AS username,
			r.request_type, r.details, r.status, r.review_note,
			r.reviewed_by, r.reviewed_at, r.created_at, r.updated_at
		FROM support_requests r
		JOIN users u ON u.id=r.user_id
		WHERE %s
		ORDER BY CASE r.status WHEN 'pending' THEN 0 ELSE 1 END, r.created_at DESC
		LIMIT $%d`, strings.Join(where, " AND "), len(args))
	var items []backoffice.SupportRequestView
	if err := s.db.SelectContext(ctx, &items, query, args...); err != nil {
		return nil, fmt.Errorf("admin list support requests: %w", err)
	}
	if items == nil {
		items = []backoffice.SupportRequestView{}
	}
	return items, nil
}

func (s *Store) DeleteSupportRequest(ctx context.Context, requestID, expectedStatus string, actor backoffice.AdminIdentity, ip string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	err = tx.GetContext(ctx, &status, `SELECT status FROM support_requests WHERE id=$1 FOR UPDATE`, requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return backoffice.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("lock support request: %w", err)
	}
	if status != expectedStatus {
		return backoffice.ErrConflict
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE bot_outbox SET request_id=NULL
		WHERE request_id=$1 AND kind='support_resolution' AND status='pending'`, requestID); err != nil {
		return fmt.Errorf("preserve queued support reply: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM support_requests WHERE id=$1`, requestID); err != nil {
		return fmt.Errorf("delete support request: %w", err)
	}
	if err = insertAudit(ctx, tx, actor, "delete_support_request", "support_request", requestID, map[string]string{"status": status}, ip); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ResolveSupportRequest(
	ctx context.Context,
	requestID, status, reviewNote, actorID string,
) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("resolve support request: begin: %w", err)
	}
	defer tx.Rollback()

	var current struct {
		UserID string `db:"user_id"`
		Status string `db:"status"`
	}
	err = tx.GetContext(ctx, &current, `
		SELECT user_id, status FROM support_requests WHERE id=$1 FOR UPDATE`, requestID)
	if errors.Is(err, sql.ErrNoRows) {
		return backoffice.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("resolve support request: load: %w", err)
	}
	if current.Status != "pending" {
		return backoffice.ErrConflict
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE support_requests
		SET status=$2, review_note=$3, reviewed_by=$4,
			reviewed_at=NOW(), updated_at=NOW()
		WHERE id=$1`, requestID, status, reviewNote, actorID); err != nil {
		return fmt.Errorf("resolve support request: update: %w", err)
	}

	message := fmt.Sprintf("✅ Обращение %s принято в работу.", requestID)
	if status == "rejected" {
		message = fmt.Sprintf("Обращение %s отклонено.", requestID)
	}
	if reviewNote != "" {
		message += "\n\nКомментарий администратора:\n" + reviewNote
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO bot_outbox (id, user_id, request_id, kind, body)
		VALUES ($1, $2, $3, 'support_resolution', $4)`,
		requestID+":resolution", current.UserID, requestID, message); err != nil {
		return fmt.Errorf("resolve support request: enqueue response: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("resolve support request: commit: %w", err)
	}
	return nil
}
