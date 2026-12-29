package channels

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
)

type store struct{ db *sqlx.DB }

func NewScope(db *sqlx.DB, channel string) messenger.Scope {
	return messenger.Scope{Reader: store{db: db}, Channel: channel}
}

func (s store) Enabled(ctx context.Context, channel string) (bool, error) {
	var enabled bool
	err := s.db.GetContext(ctx, &enabled, "SELECT enabled FROM messenger_settings WHERE channel=$1", channel)
	return enabled, err
}

func (s store) Allows(ctx context.Context, channel, university string) (bool, error) {
	var ok bool
	err := s.db.GetContext(ctx, &ok, "SELECT EXISTS (SELECT 1 FROM messenger_catalog WHERE channel=$1 AND university_id=$2)", channel, university)
	return ok, err
}

func (s store) Read(ctx context.Context, channel string) (messenger.Settings, error) {
	item := messenger.Settings{Channel: channel}
	var ids []byte
	err := s.db.QueryRowContext(ctx, `SELECT enabled, all_universities, version,
 COALESCE((SELECT json_agg(university_id ORDER BY university_id) FROM messenger_universities WHERE channel=$1),'[]')
 FROM messenger_settings WHERE channel=$1`, channel).Scan(&item.Enabled, &item.All, &item.Version, &ids)
	if err == nil {
		err = json.Unmarshal(ids, &item.IDs)
	}
	return item, err
}

func Save(ctx context.Context, db *sqlx.DB, item messenger.Settings) (messenger.Settings, error) {
	if err := item.Validate(); err != nil {
		return messenger.Settings{}, err
	}
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return messenger.Settings{}, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `UPDATE messenger_settings SET enabled=$2,all_universities=$3,version=version+1,updated_at=NOW() WHERE channel=$1 AND version=$4 RETURNING version`, item.Channel, item.Enabled, item.All, item.Version).Scan(&item.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return messenger.Settings{}, messenger.ErrConflict
	}
	if err != nil {
		return messenger.Settings{}, err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM messenger_universities WHERE channel=$1", item.Channel); err != nil {
		return messenger.Settings{}, err
	}
	if len(item.IDs) > 0 {
		ids, err := json.Marshal(item.IDs)
		if err != nil {
			return messenger.Settings{}, err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO messenger_universities(channel, university_id)
   SELECT $1,id FROM universities WHERE id IN (SELECT jsonb_array_elements_text($2::jsonb))`, item.Channel, ids)
		if err != nil {
			return messenger.Settings{}, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return messenger.Settings{}, err
		}
		if n != int64(len(item.IDs)) {
			return messenger.Settings{}, messenger.ErrInvalid
		}
	}
	if item.Channel == messenger.Max {
		if _, err = tx.ExecContext(ctx, "UPDATE max_inbox SET finished_at=NOW(),payload='',response=NULL WHERE finished_at IS NULL"); err != nil {
			return messenger.Settings{}, err
		}
	}
	if item.IDs == nil {
		item.IDs = []string{}
	}
	return item, tx.Commit()
}
