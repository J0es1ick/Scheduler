package delivery

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func (r *NotificationRepository) MarkBotOutboxDelivered(ctx context.Context, id, claimToken string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE bot_outbox
		SET status='delivered', delivered_at=NOW(), last_error='', updated_at=NOW(),
			claim_token='', lease_expires_at=NULL,
			cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$2 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`, id, claimToken)
	if err != nil {
		return fmt.Errorf("mark bot outbox %s delivered: %w", id, err)
	}
	return r.requireNotificationClaim(ctx, result, "bot_outbox", id)
}

func (r *NotificationRepository) IsBotOutboxActive(ctx context.Context, id, claimToken string) (bool, error) {
	decision, err := r.BotOutboxDecision(ctx, id, claimToken)
	if errors.Is(err, ErrNotificationClaimLost) {
		return false, nil
	}
	return decision == NotificationQueueReady, err
}

func (r *NotificationRepository) BotOutboxDecision(
	ctx context.Context,
	id, claimToken string,
) (NotificationQueueDecision, error) {
	return r.queueDecision(ctx, "outbox", id, claimToken)
}

func (r *NotificationRepository) MarkBotOutboxCancelled(ctx context.Context, id, claimToken string) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE bot_outbox SET status='cancelled', updated_at=NOW(),
			claim_token='', lease_expires_at=NULL,
			cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$2 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`, id, claimToken)
	if err != nil {
		return fmt.Errorf("cancel bot outbox %s: %w", id, err)
	}
	return r.requireNotificationClaim(ctx, result, "bot_outbox", id)
}

func (r *NotificationRepository) MarkBotOutboxFailed(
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
		UPDATE bot_outbox
		SET status=CASE WHEN cancel_requested_at IS NULL THEN $2 ELSE 'cancelled' END,
			next_attempt_at=NOW()+($3 * INTERVAL '1 second'),
			last_error=$4, updated_at=NOW(), claim_token='', lease_expires_at=NULL
			,cancel_requested_at=NULL, cancel_reason=''
		WHERE id=$1 AND claim_token=$5 AND status='pending'
		  AND lease_expires_at>clock_timestamp()`,
		id, status, retryAfter.Seconds(), errorText, claimToken)
	if err != nil {
		return fmt.Errorf("mark bot outbox %s failed: %w", id, err)
	}
	return r.requireNotificationClaim(ctx, result, "bot_outbox", id)
}

func (r *NotificationRepository) MarkBotOutboxRateLimited(
	ctx context.Context,
	id, claimToken string,
	retryAfter time.Duration,
	deliveryErr error,
) error {
	return r.markRateLimited(ctx, "bot_outbox", id, claimToken, retryAfter, deliveryErr)
}

func (r *NotificationRepository) MarkBotOutboxPermanentFailure(
	ctx context.Context,
	id, claimToken string,
	deliveryErr error,
) error {
	return r.markPermanentFailure(ctx, "bot_outbox", id, claimToken, deliveryErr)
}
