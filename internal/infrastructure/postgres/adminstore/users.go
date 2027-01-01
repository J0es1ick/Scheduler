package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Store) Users(ctx context.Context, queryText, role string, page, limit int) (*backoffice.Page[backoffice.UserView], error) {
	limit = clamp(limit, 1, 250)
	page = clamp(page, 1, 100000)
	args := []any{queryText}
	where := "($1::text = '' OR strpos(u.id, $1) > 0 OR strpos(lower(u.username),lower($1)) > 0)"
	switch role {
	case "admin":
		where += " AND u.is_admin"
	case "student", "teacher":
		where += " AND u.role=$2"
		args = append(args, role)
	case "", "all":
	default:
		return nil, errors.New("invalid user filter")
	}
	var total int
	if err := s.db.GetContext(ctx, &total, "SELECT count(*) FROM users u WHERE "+where, args...); err != nil {
		return nil, fmt.Errorf("admin count users: %w", err)
	}
	args = append(args, limit, (page-1)*limit)
	query := fmt.Sprintf(`
		SELECT u.id, COALESCE(u.username, '') AS username, u.is_admin, u.admin_role,
			u.role,COALESCE(u.teacher_id,'') AS teacher_id,COALESCE((SELECT t.name FROM teachers t WHERE t.id=u.teacher_id),'') AS teacher_name,
			COALESCE((SELECT un.name FROM groups gr JOIN universities un ON un.id=gr.university_id WHERE gr.id=u.default_group_id),'') AS default_group_university_name,
			COALESCE((SELECT un.name FROM teachers t JOIN universities un ON un.id=t.university_id WHERE t.id=u.teacher_id),'') AS teacher_university_name,
			u.service_updates_consent,u.daily_enabled,to_char(u.daily_time,'HH24:MI') AS daily_time,scheduler_profile_timezone(u) AS schedule_timezone,
			COUNT(s.id)::int AS subscriptions,
			COALESCE(u.default_group_id, '') AS default_group_id,
			COALESCE(dg.name, '') AS default_group_name,
			u.notifications_enabled, u.bot_blocked, u.support_blocked, u.created_at, u.updated_at
		FROM users u
		LEFT JOIN subscriptions s ON s.user_id=u.id
		LEFT JOIN groups dg ON dg.id=u.default_group_id
		WHERE %s
		GROUP BY u.id, u.username, u.is_admin, u.admin_role, u.default_group_id,
			dg.name, u.notifications_enabled, u.bot_blocked, u.support_blocked, u.created_at, u.updated_at
		ORDER BY u.is_admin DESC, u.updated_at DESC, u.id LIMIT $%d OFFSET $%d`, where, len(args)-1, len(args))
	var users []backoffice.UserView
	if err := s.db.SelectContext(ctx, &users, query, args...); err != nil {
		return nil, fmt.Errorf("admin list users: %w", err)
	}
	return &backoffice.Page[backoffice.UserView]{Items: users, Pagination: backoffice.Pagination{Page: page, PageSize: limit, Total: total}}, nil
}

func (s *Store) UpdateUserAdmin(ctx context.Context, userID string, isAdmin bool) error {
	role := "none"
	if isAdmin {
		role = "owner"
	}
	return s.UpdateUserAdminRole(ctx, userID, role)
}

func (s *Store) UpdateUserAdminRole(ctx context.Context, userID, role string) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("admin update user role: begin: %w", err)
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('scheduler-admin-roles'))`); err != nil {
		return fmt.Errorf("admin update user role: acquire role lock: %w", err)
	}
	var previous string
	if err = tx.GetContext(ctx, &previous, `SELECT admin_role FROM users WHERE id=$1 FOR UPDATE`, userID); errors.Is(err, sql.ErrNoRows) {
		return backoffice.ErrNotFound
	} else if err != nil {
		return fmt.Errorf("admin load user role: %w", err)
	}
	if previous == "owner" && role != "owner" {
		var owners int
		if err = tx.GetContext(ctx, &owners, `SELECT COUNT(*)::int FROM users WHERE admin_role='owner'`); err != nil {
			return err
		}
		if owners <= 1 {
			return backoffice.ErrConflict
		}
	}
	isAdmin := role != "none"
	result, err := tx.ExecContext(ctx,
		`UPDATE users
		 SET is_admin=$1, admin_role=$2, telegram_menu_fingerprint='', updated_at=NOW()
		 WHERE id=$3`, isAdmin, role, userID)
	if err != nil {
		return fmt.Errorf("admin update user role: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return backoffice.ErrNotFound
	}
	return tx.Commit()
}

func (s *Store) TelegramAdmin(ctx context.Context, userID string) (*backoffice.UserView, error) {
	var user backoffice.UserView
	err := s.db.GetContext(ctx, &user, `
		SELECT u.id, COALESCE(u.username, '') AS username, u.is_admin, u.admin_role,
			u.role,COALESCE(u.teacher_id,'') AS teacher_id,COALESCE((SELECT t.name FROM teachers t WHERE t.id=u.teacher_id),'') AS teacher_name,
			COALESCE((SELECT un.name FROM groups gr JOIN universities un ON un.id=gr.university_id WHERE gr.id=u.default_group_id),'') AS default_group_university_name,
			COALESCE((SELECT un.name FROM teachers t JOIN universities un ON un.id=t.university_id WHERE t.id=u.teacher_id),'') AS teacher_university_name,
			u.service_updates_consent,u.daily_enabled,to_char(u.daily_time,'HH24:MI') AS daily_time,scheduler_profile_timezone(u) AS schedule_timezone,
			0 AS subscriptions,
			COALESCE(u.default_group_id, '') AS default_group_id,
			COALESCE(g.name, '') AS default_group_name,
			u.notifications_enabled, u.bot_blocked, u.support_blocked, u.created_at, u.updated_at
		FROM users u
		LEFT JOIN groups g ON g.id=u.default_group_id
		WHERE u.id=$1`, userID)
	if err != nil {
		return nil, err
	}
	return &user, nil
}
