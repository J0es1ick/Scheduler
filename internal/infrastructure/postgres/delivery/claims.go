package delivery

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (r *NotificationRepository) ClaimPending(ctx context.Context, limit int) ([]domain.NotificationDelivery, error) {
	if limit <= 0 {
		return []domain.NotificationDelivery{}, nil
	}
	if err := r.reconcileQueue(ctx); err != nil {
		return nil, err
	}
	claimToken := uuid.NewString()
	var items []domain.NotificationDelivery
	err := r.db.SelectContext(ctx, &items, `
		WITH candidates AS (
			SELECT d.id
			FROM notification_deliveries d
			JOIN notification_queue_eligibility q
			  ON q.queue_type='schedule' AND q.id=d.id
			WHERE d.status='pending'
			  AND d.next_attempt_at<=clock_timestamp()
			  AND (d.claim_token='' OR d.lease_expires_at<=clock_timestamp())
			  AND q.policy_decision='ready' AND EXISTS (SELECT 1 FROM telegram_delivery_scope sc WHERE sc.queue_type=q.queue_type AND sc.id=q.id)
			ORDER BY d.created_at, d.id
			FOR UPDATE OF d SKIP LOCKED
			LIMIT $1
		), claimed AS (
			UPDATE notification_deliveries d
			SET attempts = d.attempts + 1,
				claim_token=$2,
				lease_expires_at=clock_timestamp()+($3 * INTERVAL '1 second'),
				updated_at = NOW()
			FROM candidates c
			WHERE d.id = c.id
			RETURNING d.id, d.event_id, d.user_id, d.attempts,
				d.claim_token, d.lease_expires_at, d.next_attempt_at,
				d.created_at, d.delivered_at
		)
		SELECT c.id, c.event_id, c.user_id, e.group_id,
			g.name AS group_name, u.name AS university_name,
			COALESCE(usr.default_group_id=e.group_id, FALSE) AS is_default,
			e.source, e.summary, e.change_context, c.attempts, c.claim_token,
			c.lease_expires_at, c.next_attempt_at,
			c.created_at, c.delivered_at
		FROM claimed c
		JOIN schedule_change_events e ON e.id = c.event_id
		JOIN groups g ON g.id = e.group_id
		JOIN universities u ON u.id = g.university_id
		JOIN users usr ON usr.id = c.user_id
		ORDER BY c.created_at, c.id`, limit, claimToken, int(notificationClaimLease/time.Second))
	if err != nil {
		return nil, fmt.Errorf("claim pending notifications: %w", err)
	}
	if items == nil {
		items = []domain.NotificationDelivery{}
	}
	return items, nil
}

func (r *NotificationRepository) ClaimBotOutbox(ctx context.Context, limit int) ([]domain.BotOutboxDelivery, error) {
	if limit <= 0 {
		return []domain.BotOutboxDelivery{}, nil
	}
	if err := r.reconcileQueue(ctx); err != nil {
		return nil, err
	}
	claimToken := uuid.NewString()
	var items []domain.BotOutboxDelivery
	err := r.db.SelectContext(ctx, &items, `
		WITH ordinary AS (
 SELECT o.id FROM bot_outbox o JOIN notification_queue_eligibility q ON q.queue_type='outbox' AND q.id=o.id
 WHERE o.status='pending' AND o.kind<>'lesson_reminder' AND o.next_attempt_at<=clock_timestamp()
 AND (o.claim_token='' OR o.lease_expires_at<=clock_timestamp()) AND q.policy_decision='ready' AND EXISTS (SELECT 1 FROM telegram_delivery_scope sc WHERE sc.queue_type=q.queue_type AND sc.id=q.id)
 ORDER BY o.created_at,o.id FOR UPDATE OF o SKIP LOCKED LIMIT GREATEST(1,$1/5)
 ), reminders AS (
			SELECT o.id
			FROM bot_outbox o
			JOIN notification_queue_eligibility q
			  ON q.queue_type='outbox' AND q.id=o.id
			WHERE o.status='pending' AND o.id NOT IN (SELECT id FROM ordinary)
			  AND o.next_attempt_at<=clock_timestamp()
			  AND (o.claim_token='' OR o.lease_expires_at<=clock_timestamp())
			  AND q.policy_decision='ready' AND EXISTS (SELECT 1 FROM telegram_delivery_scope sc WHERE sc.queue_type=q.queue_type AND sc.id=q.id)
			ORDER BY o.expires_at NULLS LAST, o.created_at, o.id
			FOR UPDATE OF o SKIP LOCKED
			LIMIT ($1-(SELECT COUNT(*) FROM ordinary))
 ), candidates AS (SELECT id FROM ordinary UNION ALL SELECT id FROM reminders), claimed AS (
			UPDATE bot_outbox o
			SET attempts=o.attempts+1,
				claim_token=$2,
				lease_expires_at=clock_timestamp()+($3 * INTERVAL '1 second'),
				updated_at=NOW()
			FROM candidates c
			WHERE o.id=c.id
			RETURNING o.id, o.user_id, o.request_id, o.kind, o.body, o.attempts, o.group_id, o.expires_at, o.reminder_context, o.teacher_id, o.schedule_context, o.schedule_messages, o.delivered_parts, o.broadcast_id, o.broadcast_message_ids,
				o.claim_token, o.lease_expires_at
		)
		SELECT id, user_id, COALESCE(request_id, '') AS request_id, kind, body, attempts, COALESCE(group_id, '') AS group_id, expires_at, reminder_context, COALESCE(teacher_id,'') AS teacher_id, schedule_context, schedule_messages, delivered_parts, COALESCE(broadcast_id,'') AS broadcast_id, broadcast_message_ids,
			claim_token, lease_expires_at,
			COALESCE((SELECT b.audience_mode FROM broadcasts b WHERE b.id=claimed.broadcast_id),'') AS broadcast_audience_mode
		FROM claimed
		ORDER BY expires_at NULLS LAST, id`, limit, claimToken, int(notificationClaimLease/time.Second))
	if err != nil {
		return nil, fmt.Errorf("claim bot outbox: %w", err)
	}
	if items == nil {
		items = []domain.BotOutboxDelivery{}
	}
	return items, nil
}

func (r *NotificationRepository) reconcileQueue(ctx context.Context) error {
	if _, err := r.db.ExecContext(ctx, `SELECT scheduler_reconcile_notification_queue()`); err != nil {
		return fmt.Errorf("reconcile notification queue: %w", err)
	}
	return nil
}

func (r *NotificationRepository) RenewDeliveryClaims(
	ctx context.Context,
	claimToken string,
	ids []string,
) error {
	return r.renewClaims(ctx, "notification_deliveries", claimToken, ids)
}

func (r *NotificationRepository) RenewBotOutboxClaims(
	ctx context.Context,
	claimToken string,
	ids []string,
) error {
	return r.renewClaims(ctx, "bot_outbox", claimToken, ids)
}

func (r *NotificationRepository) renewClaims(
	ctx context.Context,
	table string,
	claimToken string,
	ids []string,
) error {
	if claimToken == "" || len(ids) == 0 {
		return fmt.Errorf("%w: empty claim", ErrNotificationClaimLost)
	}
	query, args, err := sqlx.In(`
		WITH locked AS MATERIALIZED (
			SELECT id, status='pending' AND claim_token=?
				AND lease_expires_at>clock_timestamp() AS owned
			FROM `+table+` WHERE id IN (?) FOR UPDATE
		), renewed AS (
			UPDATE `+table+` queue
			SET lease_expires_at=clock_timestamp()+(? * INTERVAL '1 second'), updated_at=NOW()
			FROM locked WHERE queue.id=locked.id AND locked.owned
			RETURNING queue.id
		)
		SELECT (SELECT COUNT(*) FROM locked) AS existing,
			(SELECT COUNT(*) FROM renewed) AS renewed`,
		claimToken, ids, int(notificationClaimLease/time.Second))
	if err != nil {
		return fmt.Errorf("renew %s claim: %w", table, err)
	}
	var counts struct {
		Existing int `db:"existing"`
		Renewed  int `db:"renewed"`
	}
	if err = r.db.GetContext(ctx, &counts, r.db.Rebind(query), args...); err != nil {
		return fmt.Errorf("renew %s claim: %w", table, err)
	}
	if counts.Existing != counts.Renewed {
		return fmt.Errorf("%w: %s", ErrNotificationClaimLost, table)
	}
	return nil
}
