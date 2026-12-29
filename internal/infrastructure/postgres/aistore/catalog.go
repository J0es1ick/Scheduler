package aistore

import (
	"context"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
)

func (s *Store) Dictionary(ctx context.Context) ([]conversation.Alias, error) {
	var aliases []conversation.Alias
	err := s.pool.SelectContext(ctx, &aliases, `SELECT alias,value,kind,'' AS university FROM ai_dictionary
		UNION ALL SELECT alias,value,'subject',university_id FROM ai_subject_aliases ORDER BY alias,university`)
	return aliases, err
}

func (s *Store) ActiveUniversity(ctx context.Context, id string) (domain.University, error) {
	var u domain.University
	err := s.pool.QueryRowContext(ctx, "SELECT id,name,timezone FROM universities WHERE id=$1 AND is_active", id).Scan(&u.ID, &u.Name, &u.Timezone)
	return u, err
}

func (s *Store) PublicationRevision(ctx context.Context, id string) (string, error) {
	return postgres.NewPersonalScheduleRepository(s.pool).PublicationRevision(ctx, id)
}

func (s *Store) LastAttempt(ctx context.Context, id string) (*time.Time, error) {
	var attempt *time.Time
	err := s.pool.GetContext(ctx, &attempt, "SELECT max(last_run_at) FROM data_sources WHERE university_id=$1 AND lifecycle_status='active'", id)
	return attempt, err
}
