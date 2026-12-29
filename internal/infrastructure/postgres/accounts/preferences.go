package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/database"
)

func (r *UserRepository) SetDefaultGroup(ctx context.Context, userID, groupID string) error {
	if groupID != "" {
		return NewSubscriptionRepository(r.db).SetDefaultSubscribedGroup(ctx, userID, groupID)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set default group for user %s: begin: %w", userID, err)
	}
	defer tx.Rollback()
	var previous sql.NullString
	if err = tx.GetContext(ctx, &previous, `
		SELECT default_group_id FROM users WHERE id=$1 FOR UPDATE`, userID); errors.Is(err, sql.ErrNoRows) {
		return sql.ErrNoRows
	} else if err != nil {
		return fmt.Errorf("set default group for user %s: load current group: %w", userID, err)
	}
	result, err := tx.ExecContext(ctx,
		`UPDATE users SET default_group_id = NULL, updated_at = NOW() WHERE id = $1`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("set default group for user %s: %w", userID, err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	if previous.Valid {
		if _, err = tx.ExecContext(ctx, `
			SELECT scheduler_request_outbox_cancellation(
				$1, 'lesson_reminder', $2, 'default_group_changed'
			)`, userID, previous.String); err != nil {
			return fmt.Errorf("set default group for user %s: cancel reminders: %w", userID, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("set default group for user %s: commit: %w", userID, err)
	}
	return nil
}

func (r *UserRepository) SetNotificationsEnabled(ctx context.Context, userID string, enabled bool) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set notifications for user %s: begin: %w", userID, err)
	}
	defer tx.Rollback()
	if err = database.LockGroupReferences(ctx, tx, false); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx,
		`UPDATE users SET notifications_enabled = $1, updated_at = NOW() WHERE id = $2`,
		enabled, userID,
	)
	if err != nil {
		return fmt.Errorf("set notifications for user %s: %w", userID, err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	if !enabled {
		if _, err = tx.ExecContext(ctx, `
			SELECT scheduler_request_notification_cancellation(
				$1, NULL, 'notifications_disabled'
			)`, userID); err != nil {
			return fmt.Errorf("cancel pending notifications for user %s: %w", userID, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("set notifications for user %s: commit: %w", userID, err)
	}
	return nil
}

func (r *UserRepository) SetLessonReminder(
	ctx context.Context,
	userID string,
	enabled bool,
	minutes int,
) error {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("set lesson reminder for user %s: begin: %w", userID, err)
	}
	defer tx.Rollback()
	if err = database.LockGroupReferences(ctx, tx, false); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE users
		SET reminder_enabled=$1, reminder_minutes=$2, updated_at=NOW()
		WHERE id=$3`,
		enabled, minutes, userID,
	)
	if err != nil {
		return fmt.Errorf("set lesson reminder for user %s: %w", userID, err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	if !enabled {
		if _, err = tx.ExecContext(ctx, `
			SELECT scheduler_request_outbox_cancellation(
				$1, 'lesson_reminder', NULL, 'reminder_disabled'
			)`,
			userID,
		); err != nil {
			return fmt.Errorf("cancel lesson reminders for user %s: %w", userID, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("set lesson reminder for user %s: commit: %w", userID, err)
	}
	return nil
}

func (r *UserRepository) SetQuietHours(
	ctx context.Context,
	userID string,
	enabled bool,
	start string,
	end string,
) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET quiet_hours_enabled=$1, quiet_hours_start=$2::time,
			quiet_hours_end=$3::time, updated_at=NOW()
		WHERE id=$4`, enabled, start, end, userID)
	if err != nil {
		return fmt.Errorf("set quiet hours for user %s: %w", userID, err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (r *UserRepository) SetSearchScheduleView(
	ctx context.Context,
	userID string,
	format domain.ScheduleViewFormat,
) error {
	result, err := r.db.ExecContext(ctx, `
		UPDATE users
		SET search_schedule_view_format=$1, updated_at=NOW()
		WHERE id=$2`, format, userID)
	if err != nil {
		return fmt.Errorf("set search schedule view for user %s: %w", userID, err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}
