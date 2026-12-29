package aistore

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
)

func (s *Store) EnsureMax(ctx context.Context, user int64) (string, error) {
	if user <= 0 {
		return "", dialogue.ErrInvalid
	}
	tx, err := s.pool.BeginTxx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext('scheduler-max:'||$1::text))", strconv.FormatInt(user, 10)); err != nil {
		return "", err
	}
	var owner string
	err = tx.GetContext(ctx, &owner, "SELECT owner_id FROM scheduler_accounts WHERE max_id=$1", user)
	if errors.Is(err, sql.ErrNoRows) {
		owner = "max:" + uuid.NewString()
		if _, err = tx.ExecContext(ctx, "INSERT INTO users(id,notifications_enabled) VALUES($1,FALSE)", owner); err != nil {
			return "", err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE scheduler_accounts SET max_id=$2 WHERE owner_id=$1", owner, user); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO max_delivery_settings(max_id) VALUES($1)", user)
	}
	if err != nil {
		return "", err
	}
	return owner, tx.Commit()
}

func (s *Store) CreateSession(ctx context.Context, hash, channel, user string) error {
	r, err := s.pool.ExecContext(ctx, `
		INSERT INTO scheduler_access(token_hash, channel, account_id, purpose)
		SELECT $1, $2, a.id, 'session'
		FROM scheduler_accounts a
		JOIN users u ON a.owner_id=u.id
		JOIN messenger_settings m ON m.channel=$2 AND m.enabled
		WHERE NOT u.bot_blocked
		  AND CASE WHEN $2='max' THEN a.max_id::text=$3 ELSE a.owner_id=$3 END
		  AND (SELECT count(*) FROM scheduler_access s
		       WHERE s.account_id=a.id AND expires_at>now() AND purpose='session') < 10`, hash, channel, user)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err == nil && n == 0 {
		return dialogue.ErrInvalid
	}
	return err
}

func (s *Store) CreateDownload(ctx context.Context, hash, user, university string, data []byte) error {
	res, err := s.pool.ExecContext(ctx, `INSERT INTO scheduler_access(token_hash,channel,account_id,purpose,state)
	SELECT $1,'max',a.id,'download',jsonb_build_object('files',$4::jsonb,'university',$3::text,'max',a.max_id)
	FROM scheduler_accounts a JOIN users u ON a.owner_id=u.id JOIN messenger_catalog mc ON mc.channel='max' AND mc.university_id=$3
	WHERE NOT u.bot_blocked AND a.max_id::text=$2 AND (SELECT count(*) FROM scheduler_access s WHERE s.account_id=a.id AND expires_at>now() AND purpose='download')<3`, hash, user, university, data)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return dialogue.ErrInvalid
	}
	return nil
}

func (s *Store) Enabled(ctx context.Context, surface string) (bool, error) {
	var enabled bool
	err := s.pool.GetContext(ctx, &enabled, `SELECT enabled AND CASE $1::text
		WHEN 'telegram' THEN telegram_enabled WHEN 'max' THEN max_enabled WHEN 'mini' THEN mini_enabled
		ELSE FALSE END FROM ai_settings`, surface)
	return enabled, err
}
