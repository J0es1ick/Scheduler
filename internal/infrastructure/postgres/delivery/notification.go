package delivery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

const maxNotificationAttempts = 5
const notificationClaimLease = 2 * time.Minute

var ErrNotificationClaimLost = errors.New("notification delivery claim was lost")

type NotificationQueueDecision string

const (
	NotificationQueueReady  NotificationQueueDecision = "ready"
	NotificationQueueDefer  NotificationQueueDecision = "defer"
	NotificationQueueCancel NotificationQueueDecision = "cancel"
	NotificationQueueGone   NotificationQueueDecision = "gone"
)

type NotificationRepository struct {
	db *sqlx.DB
}

func NewNotificationRepository(db *sqlx.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

func (r *NotificationRepository) EnqueueScheduleChange(
	ctx context.Context,
	eventID, groupID, source, summary string,
) error {
	if _, err := r.db.ExecContext(ctx,
		`SELECT enqueue_schedule_change($1, $2, $3, $4)`,
		eventID, groupID, source, summary,
	); err != nil {
		return fmt.Errorf("enqueue schedule change for group %s: %w", groupID, err)
	}
	return nil
}

func (r *NotificationRepository) EnqueueAdminAlert(
	ctx context.Context,
	alertID, body string,
) error {
	if _, err := r.db.ExecContext(ctx, `SELECT enqueue_admin_alert($1, $2)`, alertID, body); err != nil {
		return fmt.Errorf("enqueue admin alert %s: %w", alertID, err)
	}
	return nil
}

func (r *NotificationRepository) PruneCompleted(ctx context.Context, retention time.Duration) (int64, error) {
	eventResult, err := r.db.ExecContext(ctx, `
		DELETE FROM schedule_change_events e
		WHERE e.created_at < NOW() - ($1 * INTERVAL '1 second')
			AND NOT EXISTS (
				SELECT 1 FROM notification_deliveries d
				WHERE d.event_id=e.id AND d.status='pending'
			)`, retention.Seconds())
	if err != nil {
		return 0, fmt.Errorf("prune completed notifications: %w", err)
	}
	eventCount, err := eventResult.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count pruned notifications: %w", err)
	}
	outboxResult, err := r.db.ExecContext(ctx, `
		DELETE FROM bot_outbox
		WHERE created_at < NOW() - ($1 * INTERVAL '1 second')
			AND status <> 'pending' AND broadcast_id IS NULL AND kind<>'service_updates_prompt'`, retention.Seconds())
	if err != nil {
		return 0, fmt.Errorf("prune bot outbox: %w", err)
	}
	outboxCount, err := outboxResult.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count pruned bot outbox: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `DELETE FROM broadcasts WHERE status IN ('completed','cancelled') AND completed_at<NOW()-($1*INTERVAL '1 second') AND NOT EXISTS(SELECT 1 FROM bot_outbox WHERE broadcast_id=broadcasts.id AND status='pending')`, retention.Seconds())
	return eventCount + outboxCount, err
}

var ErrNotificationGone = errors.New("notification queue item no longer exists")

func (r *NotificationRepository) requireNotificationClaim(ctx context.Context, result sql.Result, table, id string) error {
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count notification claim updates for %s: %w", id, err)
	}
	if updated == 0 {
		var exists bool
		if err = r.db.GetContext(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE id=$1)`, id); err != nil {
			return fmt.Errorf("inspect notification claim %s: %w", id, err)
		}
		if !exists {
			return fmt.Errorf("%w: %s", ErrNotificationGone, id)
		}
	}
	if updated != 1 {
		return fmt.Errorf("%w: %s", ErrNotificationClaimLost, id)
	}
	return nil
}

func (r *NotificationRepository) ReminderRecipient(ctx context.Context, userID, groupID string) (*domain.ReminderRecipient, error) {
	var recipient domain.ReminderRecipient
	err := r.db.GetContext(ctx, &recipient, `SELECT (SELECT language FROM users WHERE id=user_id) AS language,user_id,CASE WHEN role='student' THEN COALESCE(default_group_id,'') ELSE '' END AS group_id,
CASE WHEN role='teacher' THEN COALESCE(teacher_id,'') ELSE '' END AS teacher_id,
university_id,name AS group_name,university_name,timezone,subgroup,reminder_minutes
FROM schedule_profile_recipients WHERE user_id=$1 AND reminder_enabled AND NOT bot_blocked AND is_active
AND CASE WHEN role='teacher' THEN 'teacher:'||teacher_id ELSE default_group_id END=$2`, userID, groupID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &recipient, nil
}

func (r *NotificationRepository) Language(ctx context.Context, userID string) (string, error) {
	var language string
	err := r.db.GetContext(ctx, &language, "SELECT COALESCE((SELECT language FROM users WHERE id=$1),'ru')", userID)
	return language, err
}
