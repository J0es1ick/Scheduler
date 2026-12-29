package delivery

import (
	"context"
	"fmt"
)

func (r *NotificationRepository) EnqueueServiceUpdatesPrompts(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO bot_outbox(id,user_id,kind,body)
		SELECT 'updates-prompt:'||id,id,'service_updates_prompt',service_updates_prompt_key FROM users
		WHERE service_updates_backfill AND service_updates_consent IS NULL AND service_updates_prompt_delivered_at IS NULL AND NOT bot_blocked
		ON CONFLICT DO NOTHING`)
	if err != nil {
		return fmt.Errorf("enqueue service updates invitations: %w", err)
	}
	return nil
}
