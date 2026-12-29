package adminstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Store) Universities(ctx context.Context) ([]backoffice.UniversityOption, error) {
	var result []backoffice.UniversityOption
	if err := s.db.SelectContext(ctx, &result, `
		SELECT id, name, COALESCE(full_name, '') AS full_name,
			COALESCE(schedule_url, '') AS schedule_url, is_active
		FROM universities ORDER BY name`); err != nil {
		return nil, fmt.Errorf("admin list universities: %w", err)
	}
	return result, nil
}

func (s *Store) Groups(
	ctx context.Context,
	page, pageSize int,
	universityID, queryText, status, order string,
	selector bool,
) (*backoffice.Page[backoffice.GroupView], error) {
	page = clamp(page, 1, 100000)
	pageSize = clamp(pageSize, 10, 100)
	where := []string{"TRUE"}
	args := []any{}
	if universityID != "" {
		args = append(args, universityID)
		where = append(where, fmt.Sprintf("g.university_id=$%d", len(args)))
	}
	if queryText != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(queryText)
		args = append(args, "%"+escaped+"%")
		where = append(where, fmt.Sprintf("(g.name ILIKE $%d ESCAPE '\\' OR g.id ILIKE $%d ESCAPE '\\')", len(args), len(args)))
	}
	if selector {
		where = append(where, "g.is_active")
	} else {
		switch status {
		case "inactive":
			where = append(where, "NOT g.is_active")
		case "all":
		default:
			where = append(where, "g.is_active")
		}
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	if err := s.db.GetContext(ctx, &total, "SELECT COUNT(*) FROM groups g WHERE "+whereSQL, args...); err != nil {
		return nil, fmt.Errorf("admin count groups: %w", err)
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	orderBy := `g.is_active DESC, u.name,
		CASE WHEN g.name ~ '^[0-9]+' THEN substring(g.name from '^[0-9]+')::int ELSE 2147483647 END,
		g.name`
	if selector {
		orderBy = `g.is_active DESC,
			CASE WHEN g.name ~ '^[0-9]+' THEN 0 ELSE 1 END,
			ROW_NUMBER() OVER (
				PARTITION BY g.university_id, COALESCE(substring(g.name from '^[0-9]+'), '__other__')
				ORDER BY length(g.name), g.name
			),
			u.name,
			CASE WHEN g.name ~ '^[0-9]+' THEN substring(g.name from '^[0-9]+')::int ELSE 2147483647 END,
			g.name`
	} else if order == "newest" {
		orderBy = `g.created_at DESC, u.name, g.name`
	} else if order == "oldest" {
		orderBy = `g.created_at ASC, u.name, g.name`
	}
	rowsQuery := fmt.Sprintf(`
		SELECT g.id, g.name, g.university_id, u.name AS university_name,
			g.is_active, g.source_active, g.manually_disabled,
			(SELECT COUNT(*)::int FROM effective_lessons l WHERE l.group_id=g.id) AS lesson_count,
			(SELECT COUNT(*)::int FROM subscriptions subscription
				WHERE subscription.object_type='group' AND subscription.object_id=g.id) AS subscription_count,
			(SELECT COUNT(*)::int FROM users app_user
				WHERE app_user.default_group_id=g.id) AS default_group_count,
			(SELECT COUNT(*)::int FROM chat_schedule_profiles chat
				WHERE chat.default_group_id=g.id) AS chat_count,
			(SELECT COUNT(*)::int FROM lesson_overrides override_row
				WHERE override_row.group_id=g.id) AS override_count,
			g.created_at, g.updated_at
		FROM groups g JOIN universities u ON u.id=g.university_id
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, whereSQL, orderBy, len(args)+1, len(args)+2)
	items := []backoffice.GroupView{}
	if err := s.db.SelectContext(ctx, &items, rowsQuery, queryArgs...); err != nil {
		return nil, fmt.Errorf("admin list groups: %w", err)
	}
	return &backoffice.Page[backoffice.GroupView]{Items: items, Pagination: backoffice.Pagination{Page: page, PageSize: pageSize, Total: total}}, nil
}

func (s *Store) Lessons(ctx context.Context, page, pageSize int, universityID, groupID, queryText string) (*backoffice.Page[backoffice.LessonView], error) {
	page = clamp(page, 1, 100000)
	pageSize = clamp(pageSize, 10, 100)
	where := []string{"TRUE"}
	args := []any{}
	if universityID != "" {
		args = append(args, universityID)
		where = append(where, fmt.Sprintf("l.university_id=$%d", len(args)))
	}
	if groupID != "" {
		args = append(args, groupID)
		where = append(where, fmt.Sprintf("l.group_id=$%d", len(args)))
	}
	if queryText != "" {
		args = append(args, "%"+queryText+"%")
		position := len(args)
		where = append(where, fmt.Sprintf("(l.subject ILIKE $%d OR l.teacher ILIKE $%d OR l.room ILIKE $%d OR g.name ILIKE $%d)", position, position, position, position))
	}
	whereSQL := strings.Join(where, " AND ")
	var total int
	countQuery := `SELECT COUNT(*) FROM effective_lessons l JOIN groups g ON g.id=l.group_id WHERE ` + whereSQL
	if err := s.db.GetContext(ctx, &total, countQuery, args...); err != nil {
		return nil, fmt.Errorf("admin count lessons: %w", err)
	}
	queryArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	rowsQuery := fmt.Sprintf(`
		SELECT l.id, u.name AS university_name, l.group_id, g.name AS group_name,
			l.subject, l.type::text AS type, l.teacher, l.room,
			COALESCE(l.day_of_week, 0) AS day_of_week, l.special_date,
			l.time_start, l.time_end, l.week_type::text AS week_type, l.subgroup,
			l.valid_from, l.valid_to
		FROM effective_lessons l JOIN groups g ON g.id=l.group_id
		JOIN universities u ON u.id=l.university_id
		WHERE %s
		ORDER BY COALESCE(l.special_date, l.valid_from), g.name, l.day_of_week, l.time_start
		LIMIT $%d OFFSET $%d`, whereSQL, len(args)+1, len(args)+2)
	items := []backoffice.LessonView{}
	if err := s.db.SelectContext(ctx, &items, rowsQuery, queryArgs...); err != nil {
		return nil, fmt.Errorf("admin list lessons: %w", err)
	}
	return &backoffice.Page[backoffice.LessonView]{Items: items, Pagination: backoffice.Pagination{Page: page, PageSize: pageSize, Total: total}}, nil
}
