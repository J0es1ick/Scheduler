package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

type PersonalSessions struct{ store *Store }

func (s *PersonalSessions) SaveAdminSession(ctx context.Context, hash string, identity backoffice.AdminIdentity, expires time.Time, _ int) error {
	tx, err := s.store.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner string
	if err = tx.GetContext(ctx, &owner, `SELECT id FROM users WHERE id=$1 AND NOT bot_blocked FOR UPDATE`, identity.ID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM personal_sessions WHERE expires_at<=NOW()`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO personal_sessions(token_hash,user_id,name,csrf_token,expires_at) VALUES($1,$2,$3,$4,$5)`, hash, identity.ID, identity.Name, identity.CSRFToken, expires); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM personal_sessions WHERE token_hash IN(SELECT token_hash FROM personal_sessions WHERE user_id=$1 ORDER BY created_at DESC,token_hash OFFSET 10)`, identity.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PersonalSessions) AdminSession(ctx context.Context, hash string) (backoffice.AdminIdentity, time.Time, error) {
	var row struct {
		backoffice.AdminIdentity
		Expires time.Time `db:"expires_at"`
	}
	err := s.store.db.GetContext(ctx, &row, `SELECT user_id AS id,name,'telegram' AS auth_method,'none' AS role,csrf_token,expires_at FROM personal_sessions WHERE token_hash=$1 AND expires_at>NOW()`, hash)
	if errors.Is(err, sql.ErrNoRows) {
		err = backoffice.ErrUnauthorized
	}
	return row.AdminIdentity, row.Expires, err
}
func (s *PersonalSessions) DeleteAdminSession(ctx context.Context, hash string) error {
	_, err := s.store.db.ExecContext(ctx, `DELETE FROM personal_sessions WHERE token_hash=$1`, hash)
	return err
}

func (s *Store) PersonalSessions() *PersonalSessions { return &PersonalSessions{store: s} }
