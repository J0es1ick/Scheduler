package adminstore

import (
	"context"
	"fmt"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Store) Logs(ctx context.Context, limit int, sourceID, status string) ([]backoffice.ParseLogView, error) {
	limit = clamp(limit, 1, 250)
	where := []string{"TRUE"}
	args := []any{}
	if sourceID != "" {
		args = append(args, sourceID)
		where = append(where, fmt.Sprintf("p.data_source_id=$%d", len(args)))
	}
	if status != "" {
		args = append(args, status)
		where = append(where, fmt.Sprintf("p.status::text=$%d", len(args)))
	}
	args = append(args, limit)
	query := fmt.Sprintf(`
		SELECT p.id, p.data_source_id, u.name AS university_name, p.started_at,
			p.finished_at, p.status::text AS status, p.records_fetched,
			COALESCE(p.error_message, '') AS error_message,
			COALESCE((EXTRACT(EPOCH FROM (COALESCE(p.finished_at, NOW()) - p.started_at)) * 1000)::bigint, 0) AS duration_ms
		FROM parse_logs p
		JOIN data_sources ds ON ds.id=p.data_source_id
		JOIN universities u ON u.id=ds.university_id
		WHERE %s ORDER BY p.started_at DESC LIMIT $%d`, strings.Join(where, " AND "), len(args))
	logs := []backoffice.ParseLogView{}
	if err := s.db.SelectContext(ctx, &logs, query, args...); err != nil {
		return nil, fmt.Errorf("admin list logs: %w", err)
	}
	for index := range logs {
		logs[index].ErrorMessage = compactParserError(logs[index].ErrorMessage)
	}
	return logs, nil
}

func compactParserError(message string) string {
	message = strings.TrimSpace(message)
	if message == "" {
		return ""
	}
	if marker := strings.Index(message, ": group "); marker >= 0 {
		message = message[:marker] +
			". Подробные ответы сохранены в диагностике источника."
	}
	const maximum = 700
	runes := []rune(message)
	if len(runes) > maximum {
		message = string(runes[:maximum]) +
			"… Подробные ответы сохранены в диагностике источника."
	}
	return message
}
