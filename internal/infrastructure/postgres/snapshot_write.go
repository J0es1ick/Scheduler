package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

const publicationLessonBatchSize = 500

func insertPublicationLessons(
	ctx context.Context,
	tx *sqlx.Tx,
	payload domain.ScheduleSnapshot,
) error {
	type groupLesson struct {
		groupID string
		lesson  domain.Lesson
	}
	lessons := make([]groupLesson, 0)
	for _, group := range payload.Groups {
		for _, lesson := range group.Lessons {
			lessons = append(lessons, groupLesson{groupID: group.ID, lesson: lesson})
		}
	}
	for start := 0; start < len(lessons); start += publicationLessonBatchSize {
		end := min(start+publicationLessonBatchSize, len(lessons))
		var query strings.Builder
		query.WriteString(`INSERT INTO lessons (
			id, university_id, semester_id, day_of_week, special_date,
			time_start, time_end, week_type, subject, type, teacher, room,
			group_id, subgroup, valid_from, valid_to, recurrence, source_id,
			external_id, fetched_at, source_fingerprint, updated_at
		) VALUES `)
		args := make([]any, 0, (end-start)*21)
		for index, item := range lessons[start:end] {
			if index > 0 {
				query.WriteByte(',')
			}
			base := index * 21
			query.WriteByte('(')
			for column := 1; column <= 21; column++ {
				if column > 1 {
					query.WriteByte(',')
				}
				fmt.Fprintf(&query, "$%d", base+column)
			}
			query.WriteString(",NOW())")
			lesson := item.lesson
			args = append(args,
				lesson.ID, lesson.UniversityID, payload.SemesterID,
				lessonDayOfWeekDB(lesson), lesson.SpecialDate,
				lesson.TimeStart, lesson.TimeEnd, lesson.WeekType,
				lesson.Subject, lesson.Type, lesson.Teacher, lesson.Room,
				item.groupID, lesson.Subgroup, lesson.ValidFrom, lesson.ValidTo,
				lesson.Recurrence, nullIfEmpty(lesson.SourceID), lesson.ExternalID,
				lesson.FetchedAt, lesson.SourceFingerprint,
			)
		}
		if _, err := tx.ExecContext(ctx, query.String(), args...); err != nil {
			return fmt.Errorf("publish snapshot: insert lesson batch %d-%d: %w", start, end, err)
		}
	}
	return nil
}

func applyPublicationMetadata(
	ctx context.Context,
	tx *sqlx.Tx,
	payload domain.ScheduleSnapshot,
) error {
	metadata := payload.Metadata
	if metadata != nil {
		institution := metadata.Institution
		if _, err := tx.ExecContext(ctx, `
			UPDATE universities SET
				name=CASE WHEN $2='' THEN name ELSE $2 END,
				full_name=CASE WHEN $3='' THEN full_name ELSE $3 END,
				schedule_url=CASE WHEN $4='' THEN schedule_url ELSE $4 END,
				timezone=CASE WHEN $5='' THEN timezone ELSE $5 END,
				locale=CASE WHEN $6='' THEN locale ELSE $6 END,
				updated_at=NOW()
			WHERE id=$1`, payload.UniversityID, institution.Name, institution.FullName,
			institution.ScheduleURL, institution.Timezone, institution.Locale); err != nil {
			return fmt.Errorf("publish snapshot: update university metadata: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE semesters SET status='archived', updated_at=NOW()
			WHERE university_id=$1 AND status='active' AND id<>$2`,
			payload.UniversityID, payload.SemesterID); err != nil {
			return fmt.Errorf("publish snapshot: archive previous terms: %w", err)
		}
		term := metadata.Term
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO semesters (
				id, university_id, external_id, name, academic_year,
				status, start_date, end_date
			) VALUES ($1,$2,$3,$4,$5,'active',$6,$7)
			ON CONFLICT (id) DO UPDATE SET
				university_id=EXCLUDED.university_id, external_id=EXCLUDED.external_id,
				name=EXCLUDED.name, academic_year=EXCLUDED.academic_year,
				status='active', start_date=EXCLUDED.start_date,
				end_date=EXCLUDED.end_date, updated_at=NOW()`,
			payload.SemesterID, payload.UniversityID, term.ExternalID, term.Name,
			term.AcademicYear, payload.StartDate, payload.EndDate); err != nil {
			return fmt.Errorf("publish snapshot: upsert connector term: %w", err)
		}
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO semesters (id, university_id, external_id, name, start_date, end_date)
		VALUES ($1,$2,$1,'Актуальный снимок',$3,$4)
		ON CONFLICT (id) DO UPDATE SET
			university_id=EXCLUDED.university_id, start_date=EXCLUDED.start_date,
			end_date=EXCLUDED.end_date, updated_at=NOW()`,
		payload.SemesterID, payload.UniversityID, payload.StartDate, payload.EndDate); err != nil {
		return fmt.Errorf("publish snapshot: semester: %w", err)
	}
	return nil
}
