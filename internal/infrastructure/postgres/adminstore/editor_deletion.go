package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
)

func (s *Store) DeleteEditorLesson(
	ctx context.Context,
	actorID string,
	lessonID string,
	expectedUpdatedAt time.Time,
) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("editor delete lesson: begin: %w", err)
	}
	defer tx.Rollback()

	current, err := effectiveLessonForUpdate(tx, ctx, lessonID)
	if err != nil {
		return err
	}
	if err = lockEditorUniversity(ctx, tx, current.UniversityID); err != nil {
		return err
	}
	beforeTeachers, err := postgres.EffectiveLessonsForUniversity(ctx, tx, current.UniversityID)
	if err != nil {
		return err
	}

	current, err = effectiveLessonForUpdate(tx, ctx, lessonID)
	if err != nil {
		return err
	}
	if !sameInstant(current.UpdatedAt, expectedUpdatedAt) {
		return backoffice.ErrConflict
	}

	if current.Origin == "manual" {
		var result sql.Result
		if current.BaseLessonID == nil {
			result, err = tx.ExecContext(ctx,
				`DELETE FROM lesson_overrides WHERE id=$1 AND updated_at=$2`,
				lessonID, expectedUpdatedAt,
			)
		} else {
			result, err = tx.ExecContext(ctx, `
				UPDATE lesson_overrides
				SET is_deleted=TRUE, updated_at=NOW(), version=version+1
				WHERE id=$1 AND updated_at=$2`, lessonID, expectedUpdatedAt)
		}
		if err != nil {
			return fmt.Errorf("editor delete manual lesson: %w", err)
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			return backoffice.ErrConflict
		}
	} else {
		id := "manual:" + uuid.NewString()
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO lesson_overrides (
				id, base_lesson_id, university_id, semester_id, day_of_week, special_date,
				time_start, time_end, week_type, subject, type, teacher, room,
				group_id, subgroup, valid_from, valid_to, is_deleted, created_by, recurrence
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
				$14, $15, $16, $17, TRUE, $18, $19
			)`,
			id, current.ID, current.UniversityID, current.SemesterID,
			editorDayOfWeekFromView(current), current.SpecialDate,
			current.TimeStart, current.TimeEnd, current.WeekType, current.Subject,
			current.Type, current.Teacher, current.Room, current.GroupID,
			current.Subgroup, current.ValidFrom, current.ValidTo, actorID, current.Recurrence,
		); err != nil {
			return editorWriteError("editor create deletion override", err)
		}
	}
	if err = enqueueManualScheduleChange(
		tx,
		ctx,
		current.GroupID,
		fmt.Sprintf("Удалено занятие «%s».", current.Subject), beforeTeachers,
	); err != nil {
		return err
	}

	afterTeachers, err := postgres.EffectiveLessonsForUniversity(ctx, tx, current.UniversityID)
	if err != nil {
		return err
	}
	if err = postgres.EnqueueTeacherChanges(ctx, tx, current.UniversityID, scheduling.TeacherChanges(beforeTeachers, afterTeachers), beforeTeachers, afterTeachers); err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("editor delete lesson: commit: %w", err)
	}
	return nil
}

func (s *Store) RestoreEditorLesson(ctx context.Context, lessonID string, expectedUpdatedAt time.Time) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("editor restore lesson: begin: %w", err)
	}
	defer tx.Rollback()

	var lesson struct {
		UniversityID string    `db:"university_id"`
		GroupID      string    `db:"group_id"`
		Subject      string    `db:"subject"`
		UpdatedAt    time.Time `db:"updated_at"`
	}
	err = tx.GetContext(ctx, &lesson, `
		SELECT university_id, group_id, subject, updated_at
		FROM lesson_overrides
		WHERE id=$1 AND base_lesson_id IS NOT NULL`, lessonID)
	if errors.Is(err, sql.ErrNoRows) {
		return backoffice.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("editor restore lesson: read override: %w", err)
	}
	if err = lockEditorUniversity(ctx, tx, lesson.UniversityID); err != nil {
		return err
	}
	beforeTeachers, err := postgres.EffectiveLessonsForUniversity(ctx, tx, lesson.UniversityID)
	if err != nil {
		return err
	}

	if err = tx.GetContext(ctx, &lesson, `
		SELECT university_id, group_id, subject, updated_at
		FROM lesson_overrides
		WHERE id=$1 AND base_lesson_id IS NOT NULL
		FOR UPDATE`, lessonID); errors.Is(err, sql.ErrNoRows) {
		return backoffice.ErrNotFound
	} else if err != nil {
		return fmt.Errorf("editor restore lesson after publication lock: %w", err)
	}
	if !sameInstant(lesson.UpdatedAt, expectedUpdatedAt) {
		return backoffice.ErrConflict
	}

	result, err := tx.ExecContext(ctx, `
		DELETE FROM lesson_overrides
		WHERE id=$1 AND base_lesson_id IS NOT NULL AND updated_at=$2`, lessonID, expectedUpdatedAt)
	if err != nil {
		return fmt.Errorf("editor restore lesson: %w", err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return backoffice.ErrConflict
	}
	if err = enqueueManualScheduleChange(
		tx,
		ctx,
		lesson.GroupID,
		fmt.Sprintf("Восстановлено занятие «%s» из расписания источника.", lesson.Subject), beforeTeachers,
	); err != nil {
		return err
	}
	afterTeachers, err := postgres.EffectiveLessonsForUniversity(ctx, tx, lesson.UniversityID)
	if err != nil {
		return err
	}
	if err = postgres.EnqueueTeacherChanges(ctx, tx, lesson.UniversityID, scheduling.TeacherChanges(beforeTeachers, afterTeachers), beforeTeachers, afterTeachers); err != nil {
		return err
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("editor restore lesson: commit: %w", err)
	}
	return nil
}
