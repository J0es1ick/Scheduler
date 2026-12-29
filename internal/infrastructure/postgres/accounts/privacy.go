package accounts

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
)

func (r *UserRepository) DeleteUser(ctx context.Context, id string) error {
	randomMarker := make([]byte, 16)
	if _, err := rand.Read(randomMarker); err != nil {
		return fmt.Errorf("delete user %s: generate anonymous marker: %w", id, err)
	}
	anonymizedID := "deleted:" + hex.EncodeToString(randomMarker)
	var deleted bool
	if err := r.db.GetContext(ctx, &deleted, `SELECT execute_privacy_deletion($1, $2)`, id, anonymizedID); err != nil {
		return fmt.Errorf("delete user %s: %w", id, err)
	}
	if !deleted {
		return sql.ErrNoRows
	}
	return nil
}

func (r *UserRepository) EnqueuePrivacyDeletion(ctx context.Context, id string) (string, error) {
	return enqueuePrivacyDeletion(ctx, r.db, id)
}

func (r *UserRepository) ExportUserData(ctx context.Context, id string) (*domain.UserDataExport, error) {
	user, err := r.GetUserByID(ctx, id)
	if err != nil || user == nil {
		return nil, err
	}
	result := &domain.UserDataExport{
		PersonalSessions: []domain.PersonalAppSession{},
		ExportedAt:       time.Now().UTC(),
		User:             *user,
		Subscriptions:    []domain.Subscription{},
		SupportRequests:  []domain.SupportRequest{},
		AuditRecords:     []domain.PersonalAuditRecord{},
		AdminSessions:    []domain.PersonalAdminSession{},
		References:       []domain.PersonalDataReference{},
	}
	if err = r.db.QueryRowContext(ctx, `SELECT a.id::text,training_consent,coalesce(a.max_id::text,''),coalesce(to_char(d.daily_time,'HH24:MI'),''),coalesce(d.reminder_minutes,0) FROM scheduler_accounts a LEFT JOIN max_delivery_settings d ON d.max_id=a.max_id WHERE a.owner_id=$1`, id).Scan(&result.SchedulerID, &result.TrainingConsent, &result.MaxID, &result.MaxDaily, &result.MaxReminder); err != nil {
		return nil, err
	}
	result.Notes, err = postgres.NewPersonalScheduleRepository(r.db).Notes(ctx, id)
	if err != nil {
		return nil, err
	}
	result.PersonalChanges, err = postgres.NewPersonalScheduleRepository(r.db).List(ctx, id)
	if err != nil {
		return nil, err
	}
	if user.TeacherID != "" {
		result.Teacher, err = r.GetTeacher(ctx, user.TeacherID)
		if err != nil {
			return nil, err
		}
	}
	if err = r.db.SelectContext(ctx, &result.Subscriptions, `
		SELECT id, user_id, object_id, object_type, schedule_view_format, subgroup,
			created_at, updated_at
		FROM subscriptions
		WHERE user_id=$1
		ORDER BY created_at`, id); err != nil {
		return nil, fmt.Errorf("export subscriptions for user %s: %w", id, err)
	}
	if err = r.db.SelectContext(ctx, &result.SupportRequests, `
		SELECT id, user_id, request_type, details, status, review_note,
			CASE WHEN reviewed_by=$1 THEN reviewed_by ELSE '' END AS reviewed_by, reviewed_at, created_at, updated_at
		FROM support_requests
		WHERE user_id=$1
		ORDER BY created_at`, id); err != nil {
		return nil, fmt.Errorf("export support requests for user %s: %w", id, err)
	}
	if err = r.db.SelectContext(ctx, &result.AuditRecords, `
		SELECT id, CASE WHEN actor_id=$1 THEN actor_name ELSE '' END AS actor_name,
               action, object_type,
               CASE WHEN object_type='user' AND object_id<>$1 THEN '' ELSE object_id END AS object_id,
               jsonb_strip_nulls(jsonb_build_object('role',details->'role','admin_role',details->'admin_role','status',details->'status')) AS details,
               CASE WHEN actor_id=$1 THEN ip_address ELSE '' END AS ip_address, created_at
        FROM admin_audit_logs
        WHERE actor_id=$1 OR (object_type='user' AND object_id=$1)
		ORDER BY created_at`, id); err != nil {
		return nil, fmt.Errorf("export audit records for user %s: %w", id, err)
	}
	if err = r.db.SelectContext(ctx, &result.PersonalSessions, `SELECT name,expires_at,created_at FROM personal_sessions WHERE user_id=$1 ORDER BY created_at`, id); err != nil {
		return nil, err
	}
	if err = r.db.SelectContext(ctx, &result.AdminSessions, `
		SELECT name, auth_method, admin_role, expires_at, created_at, last_seen_at
		FROM admin_sessions
		WHERE admin_id=$1
		ORDER BY created_at`, id); err != nil {
		return nil, fmt.Errorf("export admin sessions for user %s: %w", id, err)
	}
	if err = r.db.SelectContext(ctx, &result.References, `
		SELECT category, object_id, relationship, created_at
		FROM (
			SELECT 'admin_audit' AS category, audit.id AS object_id,
				'actor_id' AS relationship, audit.created_at
			FROM admin_audit_logs audit WHERE audit.actor_id=$1
			UNION ALL
			SELECT 'admin_session', '', 'admin_id', session.created_at
			FROM admin_sessions session WHERE session.admin_id=$1
			UNION ALL
			SELECT 'chat_schedule_profile', profile.chat_id, 'configured_by', profile.created_at
			FROM chat_schedule_profiles profile WHERE profile.configured_by=$1
			UNION ALL
			SELECT 'lesson_override', override.id, 'created_by', override.created_at
			FROM lesson_overrides override WHERE override.created_by=$1
			UNION ALL
			SELECT 'support_review', request.id, 'reviewed_by', request.created_at
			FROM support_requests request WHERE request.reviewed_by=$1
			UNION ALL
			SELECT 'parser_snapshot_review', snapshot.id, 'reviewed_by', snapshot.created_at
			FROM parser_snapshots snapshot WHERE snapshot.reviewed_by=$1
			UNION ALL
			SELECT 'broadcast', b.id, 'recipient', b.created_at FROM broadcasts b JOIN broadcast_recipients br ON br.broadcast_id=b.id WHERE br.user_id=$1
			UNION ALL
			SELECT 'broadcast', b.id, 'author', b.created_at FROM broadcasts b WHERE b.author_id=$1
			UNION ALL
			SELECT 'connector', connector.id, 'created_by', connector.created_at
			FROM connector_clients connector WHERE connector.created_by=$1
		) personal_references
		ORDER BY created_at, category`, id); err != nil {
		return nil, fmt.Errorf("export references for user %s: %w", id, err)
	}
	return result, nil
}
