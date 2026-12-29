package adminstore

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
)

func (s *Store) CreateManualLesson(ctx context.Context, actorID string, lesson backoffice.LessonMutation) (string, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("editor create lesson: begin: %w", err)
	}
	defer tx.Rollback()

	universityID, err := editorUniversity(tx, ctx, lesson.GroupID, lesson.SemesterID)
	if err != nil {
		return "", err
	}
	if err = lockEditorUniversity(ctx, tx, universityID); err != nil {
		return "", err
	}
	beforeTeachers, err := postgres.EffectiveLessonsForUniversity(ctx, tx, universityID)
	if err != nil {
		return "", err
	}

	if err = resolveEditorRule(ctx, tx, &lesson, nil); err != nil {
		return "", err
	}
	id := "manual:" + uuid.NewString()
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO lesson_overrides (
			id, university_id, semester_id, day_of_week, special_date,
			time_start, time_end, week_type, subject, type, teacher, room,
			group_id, subgroup, valid_from, valid_to, created_by, recurrence
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12,
			$13, $14, $15, $16, $17, $18
		)`,
		id, universityID, lesson.SemesterID, editorDayOfWeek(lesson), lesson.SpecialDate,
		lesson.TimeStart, lesson.TimeEnd, lesson.WeekType, lesson.Subject, lesson.Type,
		lesson.Teacher, lesson.Room, lesson.GroupID, lesson.Subgroup,
		lesson.ValidFrom, lesson.ValidTo, actorID, *lesson.Recurrence,
	); err != nil {
		return "", fmt.Errorf("editor create lesson: insert: %w", err)
	}
	if err = enqueueManualScheduleChange(
		tx,
		ctx,
		lesson.GroupID,
		fmt.Sprintf("Добавлено занятие «%s».", lesson.Subject), beforeTeachers,
	); err != nil {
		return "", err
	}
	afterTeachers, err := postgres.EffectiveLessonsForUniversity(ctx, tx, universityID)
	if err != nil {
		return "", err
	}
	if err = postgres.EnqueueTeacherChanges(ctx, tx, universityID, scheduling.TeacherChanges(beforeTeachers, afterTeachers), beforeTeachers, afterTeachers); err != nil {
		return "", err
	}

	if err = tx.Commit(); err != nil {
		return "", fmt.Errorf("editor create lesson: commit: %w", err)
	}
	return id, nil
}

func (s *Store) UpdateEditorLesson(
	ctx context.Context,
	actorID string,
	lessonID string,
	expectedUpdatedAt time.Time,
	lesson backoffice.LessonMutation,
) (string, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("editor update lesson: begin: %w", err)
	}
	defer tx.Rollback()

	current, err := effectiveLessonForUpdate(tx, ctx, lessonID)
	if err != nil {
		return "", err
	}
	if err = lockEditorUniversity(ctx, tx, current.UniversityID); err != nil {
		return "", err
	}
	beforeTeachers, err := postgres.EffectiveLessonsForUniversity(ctx, tx, current.UniversityID)
	if err != nil {
		return "", err
	}

	current, err = effectiveLessonForUpdate(tx, ctx, lessonID)
	if err != nil {
		return "", err
	}
	if !sameInstant(current.UpdatedAt, expectedUpdatedAt) {
		return "", backoffice.ErrConflict
	}
	lesson.GroupID = current.GroupID
	universityID, err := editorUniversity(tx, ctx, lesson.GroupID, lesson.SemesterID)
	if err != nil {
		return "", err
	}

	if err = resolveEditorRule(ctx, tx, &lesson, current); err != nil {
		return "", err
	}
	resultID := lessonID
	if current.Origin == "manual" {
		result, updateErr := tx.ExecContext(ctx, `
			UPDATE lesson_overrides SET
				university_id=$1, semester_id=$2, day_of_week=$3, special_date=$4,
				time_start=$5, time_end=$6, week_type=$7, subject=$8, type=$9,
				teacher=$10, room=$11, subgroup=$12, valid_from=$13, valid_to=$14,
				updated_at=NOW(), version=version+1, is_deleted=FALSE, recurrence=$17
			WHERE id=$15 AND updated_at=$16`,
			universityID, lesson.SemesterID, editorDayOfWeek(lesson), lesson.SpecialDate,
			lesson.TimeStart, lesson.TimeEnd, lesson.WeekType, lesson.Subject, lesson.Type,
			lesson.Teacher, lesson.Room, lesson.Subgroup, lesson.ValidFrom, lesson.ValidTo,
			lessonID, expectedUpdatedAt, *lesson.Recurrence,
		)
		if updateErr != nil {
			return "", fmt.Errorf("editor update override: %w", updateErr)
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			return "", backoffice.ErrConflict
		}
	} else {
		resultID = "manual:" + uuid.NewString()
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO lesson_overrides (
				id, base_lesson_id, university_id, semester_id, day_of_week, special_date,
				time_start, time_end, week_type, subject, type, teacher, room,
				group_id, subgroup, valid_from, valid_to, created_by, recurrence
			) VALUES (
				$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
				$14, $15, $16, $17, $18, $19
			)`,
			resultID, current.ID, universityID, lesson.SemesterID,
			editorDayOfWeek(lesson), lesson.SpecialDate, lesson.TimeStart, lesson.TimeEnd,
			lesson.WeekType, lesson.Subject, lesson.Type, lesson.Teacher, lesson.Room,
			lesson.GroupID, lesson.Subgroup, lesson.ValidFrom, lesson.ValidTo, actorID, *lesson.Recurrence,
		); err != nil {
			return "", editorWriteError("editor create override", err)
		}
	}
	if err = enqueueManualScheduleChange(
		tx,
		ctx,
		lesson.GroupID,
		fmt.Sprintf("Изменено занятие «%s».", lesson.Subject), beforeTeachers,
	); err != nil {
		return "", err
	}

	afterTeachers, err := postgres.EffectiveLessonsForUniversity(ctx, tx, current.UniversityID)
	if err != nil {
		return "", err
	}
	if err = postgres.EnqueueTeacherChanges(ctx, tx, current.UniversityID, scheduling.TeacherChanges(beforeTeachers, afterTeachers), beforeTeachers, afterTeachers); err != nil {
		return "", err
	}

	if err = tx.Commit(); err != nil {
		return "", fmt.Errorf("editor update lesson: commit: %w", err)
	}
	return resultID, nil
}
