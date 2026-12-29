package maxstore

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/maxchannel"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/accounts"
)

type Store struct{ db *sqlx.DB }

var _ maxchannel.Store = (*Store)(nil)

func New(db *sqlx.DB) *Store { return &Store{db: db} }

func (s *Store) Profile(ctx context.Context, owner string) (maxchannel.Profile, error) {
	var p maxchannel.Profile
	err := s.db.QueryRowContext(ctx,
		`
		SELECT u.language,u.bot_blocked,
		       COALESCE(CASE WHEN u.role='teacher' THEN t.university_id ELSE g.university_id END,'') <> ''
		FROM users u
		LEFT JOIN groups g ON g.id=u.default_group_id
		LEFT JOIN teachers t ON t.id=u.teacher_id
		WHERE u.id=$1`, owner).Scan(&p.Language, &p.Blocked, &p.HasSchedule)
	if errors.Is(err, sql.ErrNoRows) {
		return maxchannel.Profile{Blocked: true}, nil
	}
	return p, err
}

func (s *Store) HasPending(ctx context.Context, user int64) (bool, error) {
	var pending bool
	err := s.db.GetContext(ctx, &pending, "SELECT EXISTS(SELECT 1 FROM ai_pending p JOIN scheduler_accounts a ON p.account_id=a.id WHERE a.max_id=$1 AND p.surface='max' AND p.expires_at>now())", user)
	return pending, err
}

func (s *Store) Bind(ctx context.Context, owner string, p maxchannel.Binding) error {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var ok bool
	if err = tx.GetContext(ctx, &ok, `SELECT EXISTS(SELECT 1 FROM messenger_catalog WHERE channel='max' AND university_id=$1)`, p.University); err != nil {
		return err
	}
	if !ok {
		return domain.ErrPersonalConflict
	}
	if p.Role == string(domain.RoleStudent) {
		if err = tx.GetContext(ctx, &ok, `SELECT is_active AND university_id=$2 FROM groups WHERE id=$1`, p.TargetID, p.University); err != nil || !ok {
			return domain.ErrPersonalConflict
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO subscriptions(id,user_id,object_type,object_id) VALUES(gen_random_uuid()::text,$1,'group',$2) ON CONFLICT DO NOTHING`, owner, p.TargetID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE users SET role='student',default_group_id=$2,updated_at=now() WHERE id=$1`, owner, p.TargetID)
	} else {
		var teacher string
		if err = tx.GetContext(ctx, &teacher, `INSERT INTO teachers(id,university_id,name,name_key) VALUES(gen_random_uuid()::text,$1,$2,$3) ON CONFLICT(university_id,name_key) DO UPDATE SET name=EXCLUDED.name RETURNING id`, p.University, p.TargetName, searchtext.TokenKey(p.TargetName)); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE users SET role='teacher',teacher_id=$2,updated_at=now() WHERE id=$1`, owner, teacher)
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM ai_dialogs WHERE account_id=(SELECT id FROM scheduler_accounts WHERE owner_id=$1)", owner); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM ai_pending WHERE account_id=(SELECT id FROM scheduler_accounts WHERE owner_id=$1)", owner); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetLanguage(ctx context.Context, owner, language string) error {
	return accounts.NewUserRepository(s.db).SetLanguage(ctx, owner, language)
}
