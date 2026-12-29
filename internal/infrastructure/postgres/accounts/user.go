package accounts

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type UserRepository struct {
	db *sqlx.DB
}

func NewUserRepository(db *sqlx.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) CreateUser(ctx context.Context, id, username string, isAdmin bool) (string, error) {
	now := time.Now()
	query := `INSERT INTO users (id, username, created_at, updated_at) VALUES ($1, $2, $3, $4)`
	args := []any{id, username, now, now}
	if isAdmin {
		query = `INSERT INTO users (id, username, created_at, updated_at, is_admin, admin_role) VALUES ($1,$2,$3,$4,TRUE,'owner')`
	}
	_, err := r.db.ExecContext(ctx, query, args...)
	if err != nil {
		return "", fmt.Errorf("create user: %w", err)
	}
	return id, nil
}

func (r *UserRepository) GetUserByID(ctx context.Context, id string) (*domain.User, error) {
	var user domain.User
	err := r.db.GetContext(ctx, &user,
		`SELECT id, COALESCE(username, '') AS username, is_admin,
			COALESCE(default_group_id, '') AS default_group_id, notifications_enabled, bot_blocked, support_blocked, language,
			reminder_enabled, reminder_minutes, quiet_hours_enabled,
			to_char(quiet_hours_start, 'HH24:MI') AS quiet_hours_start,
			to_char(quiet_hours_end, 'HH24:MI') AS quiet_hours_end,
			search_schedule_view_format, role, COALESCE(teacher_id, '') AS teacher_id, teacher_schedule_view_format,
			service_updates_consent, service_updates_answered_at, service_updates_prompt_key, service_updates_prompt_delivered_at, service_updates_backfill,
			daily_enabled, to_char(daily_time, 'HH24:MI') AS daily_time, daily_setup, daily_next_at, daily_day_offset, daily_weekdays, daily_skip_empty, notifications_paused_until,
			created_at, updated_at
		 FROM users WHERE id = $1`, id)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get user %s: %w", id, err)
	}
	return &user, nil
}

func (r *UserRepository) GetUserByUsername(ctx context.Context, username string) (*domain.User, error) {
	var user domain.User
	err := r.db.GetContext(ctx, &user,
		`SELECT id, COALESCE(username, '') AS username, is_admin,
			COALESCE(default_group_id, '') AS default_group_id, notifications_enabled, bot_blocked, support_blocked, language,
			reminder_enabled, reminder_minutes, quiet_hours_enabled,
			to_char(quiet_hours_start, 'HH24:MI') AS quiet_hours_start,
			to_char(quiet_hours_end, 'HH24:MI') AS quiet_hours_end,
			search_schedule_view_format, role, COALESCE(teacher_id, '') AS teacher_id, teacher_schedule_view_format,
			service_updates_consent, service_updates_answered_at, service_updates_prompt_key, service_updates_prompt_delivered_at, service_updates_backfill,
			daily_enabled, to_char(daily_time, 'HH24:MI') AS daily_time, daily_setup, daily_next_at, daily_day_offset, daily_weekdays, daily_skip_empty, notifications_paused_until,
			created_at, updated_at
		 FROM users WHERE username = $1`, username)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("get user by username %q: %w", username, err)
	}
	return &user, nil
}

func (r *UserRepository) GetAllUsers(ctx context.Context) ([]domain.User, error) {
	var users []domain.User
	err := r.db.SelectContext(ctx, &users,
		`SELECT id, COALESCE(username, '') AS username, is_admin,
			COALESCE(default_group_id, '') AS default_group_id, notifications_enabled, bot_blocked, support_blocked, language,
			reminder_enabled, reminder_minutes, quiet_hours_enabled,
			to_char(quiet_hours_start, 'HH24:MI') AS quiet_hours_start,
			to_char(quiet_hours_end, 'HH24:MI') AS quiet_hours_end,
			search_schedule_view_format, role, COALESCE(teacher_id, '') AS teacher_id, teacher_schedule_view_format,
			service_updates_consent, service_updates_answered_at, service_updates_prompt_key, service_updates_prompt_delivered_at, service_updates_backfill,
			daily_enabled, to_char(daily_time, 'HH24:MI') AS daily_time, daily_setup, daily_next_at, daily_day_offset, daily_weekdays, daily_skip_empty, notifications_paused_until,
			created_at, updated_at FROM users`)
	if err != nil {
		return nil, fmt.Errorf("get all users: %w", err)
	}
	return users, nil
}

func (r *UserRepository) GetUsersPendingMenuSync(
	ctx context.Context,
	afterID string,
	limit int,
	adminFingerprint string,
	regularFingerprint string,
) ([]domain.User, error) {
	if limit <= 0 {
		return []domain.User{}, nil
	}
	var users []domain.User
	if err := r.db.SelectContext(ctx, &users, `
		SELECT id, COALESCE(username, '') AS username, is_admin, language
		FROM users
		WHERE NOT bot_blocked AND id NOT LIKE 'max:%' AND ($1 = '' OR id > $1)
		  AND telegram_menu_fingerprint IS DISTINCT FROM
		      CASE WHEN is_admin THEN $3 ELSE $4 END
		ORDER BY id
		LIMIT $2`, afterID, limit, adminFingerprint, regularFingerprint); err != nil {
		return nil, fmt.Errorf("get users pending menu sync after %q: %w", afterID, err)
	}
	if users == nil {
		users = []domain.User{}
	}
	return users, nil
}

func (r *UserRepository) MarkMenuConfigured(ctx context.Context, userID, fingerprint string) error {
	if _, err := r.db.ExecContext(ctx, `
		UPDATE users SET telegram_menu_fingerprint=$2 WHERE id=$1`, userID, fingerprint,
	); err != nil {
		return fmt.Errorf("mark Telegram menu configured for user %s: %w", userID, err)
	}
	return nil
}

func (r *UserRepository) UpdateUsername(ctx context.Context, id, username string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET username=$1, updated_at=$2 WHERE id=$3`,
		username, time.Now(), id)
	if err != nil {
		return fmt.Errorf("update username for user %s: %w", id, err)
	}
	return nil
}
