package adminstore

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func resolveEditorRule(ctx context.Context, db sqlx.QueryerContext, lesson *backoffice.LessonMutation, current *backoffice.EditorLesson) error {
	var start time.Time
	if err := sqlx.GetContext(ctx, db, &start, `SELECT start_date FROM semesters WHERE id=$1`, lesson.SemesterID); err != nil {
		return err
	}
	return backoffice.ResolveRecurrence(lesson, current, start)
}

func (s *Store) PreviewRule(ctx context.Context, lesson *backoffice.LessonMutation, lessonID string) (time.Time, error) {
	var current *backoffice.EditorLesson
	if lessonID != "" {
		current = &backoffice.EditorLesson{}
		if err := s.db.GetContext(ctx, current, `SELECT `+editorLessonColumns+`, FALSE AS is_deleted FROM effective_lessons WHERE id=$1`, lessonID); err != nil {
			return time.Time{}, err
		}
	}
	var start time.Time
	if err := s.db.GetContext(ctx, &start, `SELECT start_date FROM semesters WHERE id=$1`, lesson.SemesterID); err != nil {
		return time.Time{}, err
	}
	return start, backoffice.ResolveRecurrence(lesson, current, start)
}
