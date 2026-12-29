package maxstore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/maxchannel"
)

const recipients = `SELECT u.language, a.max_id AS maxid,a.owner_id AS owner,CASE WHEN u.role='teacher' THEN u.teacher_id ELSE u.default_group_id END AS target,
 un.id AS university,un.timezone,coalesce(to_char(s.daily_time,'HH24:MI'),'') AS daily,coalesce(s.reminder_minutes,0) AS minutes,greatest(s.since_at,m.updated_at) AS since
 FROM max_delivery_settings s JOIN scheduler_accounts a ON a.max_id=s.max_id JOIN users u ON u.id=a.owner_id
 LEFT JOIN groups g ON g.id=u.default_group_id AND g.is_active LEFT JOIN teachers t ON t.id=u.teacher_id
 JOIN universities un ON un.id=CASE WHEN u.role='teacher' THEN t.university_id ELSE g.university_id END
 JOIN messenger_catalog c ON c.channel='max' AND c.university_id=un.id JOIN messenger_settings m ON m.channel=c.channel
 WHERE m.enabled AND un.is_active AND NOT u.bot_blocked AND (s.daily_time IS NOT NULL OR s.reminder_minutes IS NOT NULL)`

func (s *Store) Recipients(ctx context.Context) ([]maxchannel.Recipient, error) {
	var rows []maxchannel.Recipient
	err := s.db.SelectContext(ctx, &rows, recipients)
	return rows, err
}

func (s *Store) ClaimDelivery(ctx context.Context, maxID int64, job string, now, expires time.Time) (*maxchannel.Delivery, error) {
	d := maxchannel.Delivery{MaxID: maxID, Job: job}
	err := s.db.QueryRowContext(ctx, `
		INSERT INTO max_deliveries(max_id, job, attempts, next_at, expires_at)
		VALUES ($1, $2, 1, $3::timestamptz + interval '90 seconds', $4)
		ON CONFLICT (max_id, job) DO UPDATE
		SET attempts = max_deliveries.attempts + 1, next_at = EXCLUDED.next_at
		WHERE max_deliveries.next_at <= $3
		  AND max_deliveries.attempts < 6
		  AND max_deliveries.expires_at > $3
		RETURNING progress, attempts`, maxID, job, now, expires).Scan(&d.Progress, &d.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Store) CanDeliver(ctx context.Context, r maxchannel.Recipient, d maxchannel.Delivery) (bool, error) {
	var current maxchannel.Recipient
	err := s.db.GetContext(ctx, &current, recipients+`
		AND a.max_id = $1 AND EXISTS (
		    SELECT 1 FROM max_deliveries
		    WHERE max_id = $1 AND job = $2 AND attempts = $3
		      AND progress = $4 AND next_at IS NOT NULL
		)`, d.MaxID, d.Job, d.Attempts, d.Progress)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return current == r, err
}

func (s *Store) StopDelivery(ctx context.Context, d maxchannel.Delivery) error {
	_, err := s.db.ExecContext(ctx, "UPDATE max_deliveries SET next_at=NULL WHERE max_id=$1 AND job=$2 AND attempts=$3 AND progress=$4", d.MaxID, d.Job, d.Attempts, d.Progress)
	return err
}

func (s *Store) AdvanceDelivery(ctx context.Context, d maxchannel.Delivery, done bool) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE max_deliveries
		SET progress = progress + 1, next_at = CASE WHEN $5 THEN NULL ELSE next_at END
		WHERE max_id = $1 AND job = $2 AND attempts = $3 AND progress = $4 AND next_at IS NOT NULL`, d.MaxID, d.Job, d.Attempts, d.Progress, done)
	return err
}
