package maxstore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/maxchannel"
)

func (s *Store) Enqueue(ctx context.Context, id string, user int64, input string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO max_inbox(id,user_id,payload)
 SELECT $1,$2,$3 FROM messenger_settings WHERE channel='max' AND enabled ON CONFLICT DO NOTHING`, id, user, input)
	return err
}

func (s *Store) Cleanup(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM max_inbox WHERE created_at<NOW()-interval '48 hours'; DELETE FROM scheduler_access WHERE expires_at<=now()")
	return err
}

func (s *Store) Claim(ctx context.Context) (*maxchannel.Job, error) {
	var job maxchannel.Job
	err := s.db.QueryRowContext(ctx, `
		WITH job AS (
			SELECT i.id FROM max_inbox i
			JOIN messenger_settings m ON m.channel='max' AND m.enabled
			WHERE i.finished_at IS NULL AND i.next_at<=NOW()
			  AND NOT EXISTS (
				SELECT 1 FROM max_inbox p WHERE p.user_id=i.user_id
					AND p.finished_at IS NULL AND (p.created_at,p.id)<(i.created_at,i.id)
			  )
			ORDER BY i.created_at,i.id LIMIT 1 FOR UPDATE OF i SKIP LOCKED
		)
		UPDATE max_inbox i SET next_at=NOW()+interval '30 seconds',attempts=attempts+1
		FROM job WHERE i.id=job.id AND i.finished_at IS NULL
		RETURNING i.id,i.user_id,i.payload,COALESCE(i.response,''),i.attempts`).Scan(&job.ID, &job.User, &job.Input, &job.Response, &job.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *Store) LoadDialog(ctx context.Context, user int64) ([]byte, error) {
	var data []byte
	err := s.db.GetContext(ctx, &data, "SELECT state FROM max_profiles WHERE user_id=$1", user)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return data, err
}

func (s *Store) CanSend(ctx context.Context, job maxchannel.Job) (bool, error) {
	var valid bool
	err := s.db.GetContext(ctx, &valid, `SELECT EXISTS(SELECT 1 FROM max_inbox i JOIN messenger_settings m ON m.channel='max' AND m.enabled WHERE i.id=$1 AND i.finished_at IS NULL AND i.attempts=$2)`, job.ID, job.Attempts)
	return valid, err
}

func (s *Store) Retry(ctx context.Context, job maxchannel.Job, delay time.Duration) error {
	_, err := s.db.ExecContext(ctx, "UPDATE max_inbox SET next_at=NOW()+$3*interval '1 second' WHERE id=$1 AND attempts=$2 AND finished_at IS NULL", job.ID, job.Attempts, delay.Seconds())
	return err
}

func (s *Store) Finish(ctx context.Context, job maxchannel.Job) error {
	_, err := s.db.ExecContext(ctx, "UPDATE max_inbox SET finished_at=NOW(),response=NULL,payload='' WHERE id=$1 AND attempts=$2 AND finished_at IS NULL", job.ID, job.Attempts)
	return err
}

func (s *Store) SaveReply(ctx context.Context, job maxchannel.Job, state []byte) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `UPDATE max_inbox SET payload='',response=$2 WHERE id=$1 AND finished_at IS NULL AND attempts=$3`, job.ID, job.Response, job.Attempts)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return err
	}
	if state == nil {
		_, err = tx.ExecContext(ctx, "DELETE FROM max_profiles WHERE user_id=$1", job.User)
	} else {
		_, err = tx.ExecContext(ctx, `INSERT INTO max_profiles(user_id,state) VALUES($1,$2)
 ON CONFLICT(user_id) DO UPDATE SET state=EXCLUDED.state,updated_at=NOW()`, job.User, state)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
