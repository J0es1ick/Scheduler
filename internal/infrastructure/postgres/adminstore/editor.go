package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
)

const editorLessonColumns = `
	id, university_id, semester_id, COALESCE(day_of_week, 0) AS day_of_week,
	special_date, time_start, time_end, week_type::text AS week_type,
	subject, type::text AS type, teacher, room, group_id, subgroup,
	valid_from, valid_to, recurrence, updated_at, origin, base_lesson_id, version`

func (s *Store) EditorSchedule(ctx context.Context, groupID string) (*backoffice.EditorSchedule, error) {
	var result backoffice.EditorSchedule
	if err := s.db.GetContext(ctx, &result.Group, `
		SELECT g.id, g.name, g.university_id, u.name AS university_name, u.timezone, g.updated_at
		FROM groups g
		JOIN universities u ON u.id = g.university_id
		WHERE g.id = $1`, groupID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, backoffice.ErrNotFound
		}
		return nil, fmt.Errorf("editor get group: %w", err)
	}

	if err := s.db.SelectContext(ctx, &result.Semesters, `
		SELECT id, name, start_date, end_date
		FROM semesters
		WHERE university_id = $1
		ORDER BY start_date DESC`, result.Group.UniversityID); err != nil {
		return nil, fmt.Errorf("editor list semesters: %w", err)
	}

	if err := s.db.SelectContext(ctx, &result.Lessons, `
		SELECT `+editorLessonColumns+`, FALSE AS is_deleted
		FROM effective_lessons
		WHERE group_id = $1
		ORDER BY COALESCE(special_date, valid_from), day_of_week, time_start, subject`, groupID); err != nil {
		return nil, fmt.Errorf("editor list lessons: %w", err)
	}

	if err := s.db.SelectContext(ctx, &result.DeletedLessons, `
		SELECT
			id, university_id, semester_id, COALESCE(day_of_week, 0) AS day_of_week,
			special_date, time_start, time_end, week_type::text AS week_type,
			subject, type::text AS type, teacher, room, group_id, subgroup,
			valid_from, valid_to, recurrence, updated_at, 'manual'::TEXT AS origin,
			base_lesson_id, version, is_deleted
		FROM lesson_overrides
		WHERE group_id = $1 AND is_deleted
		ORDER BY updated_at DESC`, groupID); err != nil {
		return nil, fmt.Errorf("editor list deleted lessons: %w", err)
	}
	if result.Semesters == nil {
		result.Semesters = []backoffice.SemesterOption{}
	}
	if result.Lessons == nil {
		result.Lessons = []backoffice.EditorLesson{}
	}
	if result.DeletedLessons == nil {
		result.DeletedLessons = []backoffice.EditorLesson{}
	}

	return &result, nil
}

func enqueueManualScheduleChange(tx *sqlx.Tx, ctx context.Context, groupID, summary string, before []domain.Lesson) error {
	var universityID string
	if err := tx.GetContext(ctx, &universityID, `SELECT university_id FROM groups WHERE id=$1`, groupID); err != nil {
		return err
	}
	after, err := postgres.EffectiveLessonsForUniversity(ctx, tx, universityID)
	if err != nil {
		return err
	}
	return postgres.EnqueueScheduleTransition(ctx, tx, uuid.NewString(), groupID, "manual", summary, before, after)
}

func effectiveLessonForUpdate(
	tx *sqlx.Tx,
	ctx context.Context,
	lessonID string,
) (*backoffice.EditorLesson, error) {
	var lesson backoffice.EditorLesson
	err := tx.GetContext(ctx, &lesson, `
		SELECT `+editorLessonColumns+`, FALSE AS is_deleted
		FROM effective_lessons
		WHERE id=$1`, lessonID)
	if errors.Is(err, sql.ErrNoRows) {
		var overridden bool
		if err = tx.GetContext(ctx, &overridden, `
			SELECT EXISTS (
				SELECT 1 FROM lesson_overrides WHERE id=$1 OR base_lesson_id=$1
			)`, lessonID); err != nil {
			return nil, fmt.Errorf("editor check replaced lesson: %w", err)
		}
		if overridden {
			return nil, backoffice.ErrConflict
		}
		return nil, backoffice.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("editor get lesson: %w", err)
	}
	return &lesson, nil
}

func editorUniversity(tx *sqlx.Tx, ctx context.Context, groupID, semesterID string) (string, error) {
	var universityID string
	err := tx.GetContext(ctx, &universityID, `
		SELECT g.university_id
		FROM groups g
		JOIN semesters s ON s.university_id = g.university_id
		WHERE g.id=$1 AND s.id=$2`, groupID, semesterID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", backoffice.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("editor validate group and semester: %w", err)
	}
	return universityID, nil
}

func lockEditorUniversity(ctx context.Context, tx *sqlx.Tx, universityID string) error {
	if _, err := tx.ExecContext(ctx, `
		SELECT pg_advisory_xact_lock(
			hashtext('scheduler-snapshot-publication'), hashtext($1)
		)`, universityID); err != nil {
		return fmt.Errorf("editor lock university publication: %w", err)
	}
	return nil
}

func editorDayOfWeek(lesson backoffice.LessonMutation) any {
	if lesson.WeekType == "date" {
		return nil
	}
	return lesson.DayOfWeek
}

func editorDayOfWeekFromView(lesson *backoffice.EditorLesson) any {
	if lesson.WeekType == "date" {
		return nil
	}
	return lesson.DayOfWeek
}

func sameInstant(left, right time.Time) bool {
	return left.UTC().Truncate(time.Microsecond).Equal(right.UTC().Truncate(time.Microsecond))
}

func editorWriteError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if sqlState := sqlStateOf(err); sqlState == "23505" {
		return backoffice.ErrConflict
	}
	return fmt.Errorf("%s: %w", operation, err)
}

type sqlStateError interface {
	SQLState() string
}

func sqlStateOf(err error) string {
	var stateErr sqlStateError
	if errors.As(err, &stateErr) {
		return stateErr.SQLState()
	}
	return ""
}
