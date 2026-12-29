package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/database"
)

func (r *SubscriptionRepository) SubscribeAndSetDefault(
	ctx context.Context,
	id, userID, groupID string,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("subscribe and set default: begin: %w", err)
	}
	defer tx.Rollback()
	if err = database.LockGroupReferences(ctx, tx, false); err != nil {
		return err
	}
	if err = lockActiveGroup(ctx, tx, groupID); err != nil {
		return err
	}
	if err = lockUser(ctx, tx, userID); err != nil {
		return err
	}
	var previousDefault sql.NullString
	if err = tx.GetContext(ctx, &previousDefault, `
		SELECT default_group_id FROM users WHERE id=$1`, userID); err != nil {
		return fmt.Errorf("subscribe and set default: load current group: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO subscriptions (id, user_id, object_id, object_type, created_at, updated_at)
		VALUES ($1,$2,$3,'group',NOW(),NOW())
		ON CONFLICT (user_id, object_id, object_type)
		DO UPDATE SET updated_at=NOW()`, id, userID, groupID); err != nil {
		return fmt.Errorf("subscribe and set default: upsert: %w", err)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE users SET default_group_id=$2, role='student', updated_at=NOW() WHERE id=$1`, userID, groupID); err != nil {
		return fmt.Errorf("subscribe and set default: update user: %w", err)
	}
	if previousDefault.Valid && previousDefault.String != groupID {
		if _, err = tx.ExecContext(ctx, `
			SELECT scheduler_request_outbox_cancellation(
				$1, 'lesson_reminder', $2, 'default_group_changed'
			)`, userID, previousDefault.String); err != nil {
			return fmt.Errorf("subscribe and set default: cancel previous reminders: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("subscribe and set default: commit: %w", err)
	}
	return nil
}

func (r *SubscriptionRepository) SetDefaultSubscribedGroup(
	ctx context.Context,
	userID, groupID string,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set subscribed default: begin: %w", err)
	}
	defer tx.Rollback()
	if err = database.LockGroupReferences(ctx, tx, false); err != nil {
		return err
	}
	if err = lockActiveGroup(ctx, tx, groupID); err != nil {
		return err
	}
	if err = lockUser(ctx, tx, userID); err != nil {
		return err
	}
	var previousDefault sql.NullString
	if err = tx.GetContext(ctx, &previousDefault, `
		SELECT default_group_id FROM users WHERE id=$1`, userID); err != nil {
		return fmt.Errorf("set subscribed default: load current group: %w", err)
	}
	var subscribed bool
	if err = tx.GetContext(ctx, &subscribed, `
		SELECT EXISTS (
			SELECT 1 FROM subscriptions
			WHERE user_id=$1 AND object_id=$2 AND object_type='group'
		)`, userID, groupID); err != nil {
		return fmt.Errorf("set subscribed default: inspect subscription: %w", err)
	}
	if !subscribed {
		return sql.ErrNoRows
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE users SET default_group_id=$2, updated_at=NOW() WHERE id=$1`, userID, groupID); err != nil {
		return fmt.Errorf("set subscribed default: update user: %w", err)
	}
	if previousDefault.Valid && previousDefault.String != groupID {
		if _, err = tx.ExecContext(ctx, `
			SELECT scheduler_request_outbox_cancellation(
				$1, 'lesson_reminder', $2, 'default_group_changed'
			)`, userID, previousDefault.String); err != nil {
			return fmt.Errorf("set subscribed default: cancel previous reminders: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("set subscribed default: commit: %w", err)
	}
	return nil
}

func (r *SubscriptionRepository) UnsubscribeAndSelectDefault(
	ctx context.Context,
	userID, groupID string,
) (string, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("unsubscribe and select default: begin: %w", err)
	}
	defer tx.Rollback()
	if err = database.LockGroupReferences(ctx, tx, false); err != nil {
		return "", err
	}
	var currentDefault sql.NullString
	if err = tx.GetContext(ctx, &currentDefault, `
		SELECT default_group_id FROM users WHERE id=$1 FOR NO KEY UPDATE`, userID); errors.Is(err, sql.ErrNoRows) {
		return "", sql.ErrNoRows
	} else if err != nil {
		return "", fmt.Errorf("unsubscribe and select default: lock user: %w", err)
	}
	result, err := tx.ExecContext(ctx, `
		DELETE FROM subscriptions
		WHERE user_id=$1 AND object_id=$2 AND object_type='group'`, userID, groupID)
	if err != nil {
		return "", fmt.Errorf("unsubscribe and select default: delete: %w", err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return "", sql.ErrNoRows
	}
	if _, err = tx.ExecContext(ctx, `
		SELECT scheduler_request_notification_cancellation($1, $2, 'subscription_removed')`,
		userID, groupID); err != nil {
		return "", fmt.Errorf("unsubscribe and select default: cancel notifications: %w", err)
	}
	newDefault := ""
	if currentDefault.Valid && currentDefault.String != groupID {
		newDefault = currentDefault.String
	} else {
		err = tx.GetContext(ctx, &newDefault, `
			SELECT scheduler_select_replacement_group($1)`, userID)
		if errors.Is(err, sql.ErrNoRows) {
			newDefault = ""
		} else if err != nil {
			return "", fmt.Errorf("unsubscribe and select default: choose replacement: %w", err)
		}
		var value any
		if newDefault != "" {
			value = newDefault
		}
		if _, err = tx.ExecContext(ctx, `
			UPDATE users SET default_group_id=$2, updated_at=NOW() WHERE id=$1`, userID, value); err != nil {
			return "", fmt.Errorf("unsubscribe and select default: update user: %w", err)
		}
		if currentDefault.Valid {
			if _, err = tx.ExecContext(ctx, `
				SELECT scheduler_request_outbox_cancellation(
					$1, 'lesson_reminder', $2, 'default_group_changed'
				)`, userID, currentDefault.String); err != nil {
				return "", fmt.Errorf("unsubscribe and select default: cancel previous reminders: %w", err)
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return "", fmt.Errorf("unsubscribe and select default: commit: %w", err)
	}
	return newDefault, nil
}

func lockUser(ctx context.Context, tx *sqlx.Tx, userID string) error {
	var id string
	if err := tx.GetContext(ctx, &id, `SELECT id FROM users WHERE id=$1 FOR NO KEY UPDATE`, userID); errors.Is(err, sql.ErrNoRows) {
		return sql.ErrNoRows
	} else if err != nil {
		return fmt.Errorf("lock user %s: %w", userID, err)
	}
	return nil
}

func lockActiveGroup(ctx context.Context, tx *sqlx.Tx, groupID string) error {
	var id string
	if err := tx.GetContext(ctx, &id, `
		SELECT scheduler_lock_active_group($1) WHERE EXISTS (
			SELECT 1 FROM groups g JOIN messenger_catalog mc ON mc.university_id=g.university_id
			WHERE g.id=$1 AND mc.channel='telegram'
		)`, groupID); errors.Is(err, sql.ErrNoRows) {
		return sql.ErrNoRows
	} else if err != nil {
		return fmt.Errorf("lock active group %s: %w", groupID, err)
	}
	return nil
}
