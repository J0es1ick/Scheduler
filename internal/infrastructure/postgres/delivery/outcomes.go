package delivery

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (r *NotificationRepository) MarkDelivered(ctx context.Context, id, claimToken string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE notification_deliveries
		SET status='delivered', delivered_at=NOW(), last_error='', updated_at=NOW(),
			claim_token='', lease_expires_at=NULL,
			cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$2 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`, id, claimToken)
	if err != nil {
		return fmt.Errorf("mark notification %s delivered: %w", id, err)
	}
	return r.requireNotificationClaim(ctx, result, "notification_deliveries", id)
}

func (r *NotificationRepository) MarkCancelled(ctx context.Context, id, claimToken string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE notification_deliveries
		SET status='cancelled', updated_at=NOW(), claim_token='', lease_expires_at=NULL
			,cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$2 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`, id, claimToken)
	if err != nil {
		return fmt.Errorf("mark notification %s cancelled: %w", id, err)
	}
	return r.requireNotificationClaim(ctx, result, "notification_deliveries", id)
}

func (r *NotificationRepository) IsDeliveryActive(ctx context.Context, id, claimToken string) (bool, error) {
	decision, err := r.DeliveryDecision(ctx, id, claimToken)
	if errors.Is(err, ErrNotificationClaimLost) {
		return false, nil
	}
	return decision == NotificationQueueReady, err
}

func (r *NotificationRepository) DeliveryDecision(
	ctx context.Context,
	id, claimToken string,
) (NotificationQueueDecision, error) {
	return r.queueDecision(ctx, "schedule", id, claimToken)
}

func (r *NotificationRepository) queueDecision(
	ctx context.Context,
	queueType, id, claimToken string,
) (NotificationQueueDecision, error) {
	var decision string
	err := r.db.GetContext(ctx, &decision, `
		SELECT CASE WHEN q.policy_decision='ready' AND NOT EXISTS (SELECT 1 FROM telegram_delivery_scope sc WHERE sc.queue_type=q.queue_type AND sc.id=q.id) THEN 'defer' ELSE q.policy_decision END
		FROM notification_queue_eligibility q
		WHERE queue_type=$1 AND id=$2 AND status='pending'
		  AND claim_token=$3 AND lease_expires_at>clock_timestamp()`,
		queueType, id, claimToken)
	if err == nil {
		switch NotificationQueueDecision(decision) {
		case NotificationQueueReady, NotificationQueueDefer, NotificationQueueCancel:
			return NotificationQueueDecision(decision), nil
		default:
			return "", fmt.Errorf("invalid %s queue decision %q for %s", queueType, decision, id)
		}
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("check %s queue decision for %s: %w", queueType, id, err)
	}
	var status string
	err = r.db.GetContext(ctx, &status, `
		SELECT status FROM notification_queue_eligibility
		WHERE queue_type=$1 AND id=$2`, queueType, id)
	if errors.Is(err, sql.ErrNoRows) || status == "cancelled" {
		return NotificationQueueGone, nil
	}
	if err != nil {
		return "", fmt.Errorf("inspect %s queue claim for %s: %w", queueType, id, err)
	}
	return "", fmt.Errorf("%w: %s", ErrNotificationClaimLost, id)
}

func (r *NotificationRepository) MarkDeferred(ctx context.Context, id, claimToken string) error {
	return r.markDeferred(ctx, "notification_deliveries", id, claimToken)
}

func (r *NotificationRepository) MarkBotOutboxDeferred(ctx context.Context, id, claimToken string) error {
	return r.markDeferred(ctx, "bot_outbox", id, claimToken)
}

func (r *NotificationRepository) markDeferred(
	ctx context.Context,
	table, id, claimToken string,
) error {
	query := `UPDATE ` + table + `
		SET status=CASE WHEN cancel_requested_at IS NULL THEN 'pending' ELSE 'cancelled' END,
			attempts=CASE WHEN cancel_requested_at IS NULL THEN GREATEST(attempts-1, 0) ELSE attempts END,
			next_attempt_at=clock_timestamp()+INTERVAL '1 minute', updated_at=NOW(),
			claim_token='', lease_expires_at=NULL,
			cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$2 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`
	result, err := r.db.ExecContext(ctx, query, id, claimToken)
	if err != nil {
		return fmt.Errorf("defer %s %s: %w", table, id, err)
	}
	return r.requireNotificationClaim(ctx, result, table, id)
}

func (r *NotificationRepository) MarkFailed(
	ctx context.Context,
	id, claimToken string,
	attempts int,
	retryAfter time.Duration,
	deliveryErr error,
) error {
	status := "pending"
	if attempts >= maxNotificationAttempts {
		status = "failed"
	}
	errorText := ""
	if deliveryErr != nil {
		errorText = deliveryErr.Error()
		if len(errorText) > 1000 {
			errorText = errorText[:1000]
		}
	}
	result, err := r.db.ExecContext(ctx, `
		UPDATE notification_deliveries
		SET status=CASE WHEN cancel_requested_at IS NULL THEN $2 ELSE 'cancelled' END,
			next_attempt_at=NOW() + ($3 * INTERVAL '1 second'),
			last_error=$4, updated_at=NOW(), claim_token='', lease_expires_at=NULL
			,cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$5 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`,
		id, status, retryAfter.Seconds(), errorText, claimToken)
	if err != nil {
		return fmt.Errorf("mark notification %s failed: %w", id, err)
	}
	return r.requireNotificationClaim(ctx, result, "notification_deliveries", id)
}

func (r *NotificationRepository) MarkRateLimited(
	ctx context.Context,
	id, claimToken string,
	retryAfter time.Duration,
	deliveryErr error,
) error {
	return r.markRateLimited(ctx, "notification_deliveries", id, claimToken, retryAfter, deliveryErr)
}

func (r *NotificationRepository) markRateLimited(
	ctx context.Context,
	table string,
	id, claimToken string,
	retryAfter time.Duration,
	deliveryErr error,
) error {
	errorText := ""
	if deliveryErr != nil {
		errorText = deliveryErr.Error()
		if len(errorText) > 1000 {
			errorText = errorText[:1000]
		}
	}
	query := `UPDATE ` + table + `
		SET status=CASE WHEN cancel_requested_at IS NULL THEN 'pending' ELSE 'cancelled' END,
			attempts=CASE WHEN cancel_requested_at IS NULL THEN GREATEST(attempts-1, 0) ELSE attempts END,
			next_attempt_at=NOW()+($2 * INTERVAL '1 second'),
			last_error=$3, updated_at=NOW(), claim_token='', lease_expires_at=NULL,
			cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$4 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`
	result, err := r.db.ExecContext(ctx, query,
		id, retryAfter.Seconds(), errorText, claimToken)
	if err != nil {
		return fmt.Errorf("mark %s %s rate limited: %w", table, id, err)
	}
	return r.requireNotificationClaim(ctx, result, table, id)
}

func (r *NotificationRepository) MarkPermanentFailure(
	ctx context.Context,
	id, claimToken string,
	deliveryErr error,
) error {
	return r.markPermanentFailure(ctx, "notification_deliveries", id, claimToken, deliveryErr)
}

func (r *NotificationRepository) markPermanentFailure(
	ctx context.Context,
	table string,
	id, claimToken string,
	deliveryErr error,
) error {
	errorText := ""
	if deliveryErr != nil {
		errorText = deliveryErr.Error()
		if len(errorText) > 1000 {
			errorText = errorText[:1000]
		}
	}
	query := `UPDATE ` + table + `
		SET status=CASE WHEN cancel_requested_at IS NULL THEN 'failed' ELSE 'cancelled' END,
			last_error=$2, updated_at=NOW(), claim_token='', lease_expires_at=NULL,
			cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$3 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`
	result, err := r.db.ExecContext(ctx, query, id, errorText, claimToken)
	if err != nil {
		return fmt.Errorf("mark %s %s permanently failed: %w", table, id, err)
	}
	return r.requireNotificationClaim(ctx, result, table, id)
}
