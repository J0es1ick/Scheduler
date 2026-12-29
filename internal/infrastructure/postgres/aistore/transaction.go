package aistore

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type transaction struct {
	reader
	tx       *sqlx.Tx
	identity conversation.Identity
	account  conversation.Account
}

func (s *Store) WithLockedAccount(ctx context.Context, identity conversation.Identity, fn func(conversation.Transaction, conversation.Account) error) error {
	tx, err := s.pool.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock_shared(hashtext('scheduler_ai_settings'))"); err != nil {
		return err
	}
	x := &transaction{reader: reader{db: tx}, tx: tx, identity: identity}
	err = tx.GetContext(ctx, &x.account, stateQuery+" FOR UPDATE OF a,u", identity.Channel, identity.User, identity.Surface)
	if err == nil {
		err = fn(x, x.account)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (x *transaction) Advance(ctx context.Context) error {
	_, err := x.tx.ExecContext(ctx, "UPDATE scheduler_accounts SET revision=revision+1 WHERE id=$1", x.account.ID)
	return err
}

func (x *transaction) ReplacePending(ctx context.Context, reset bool, ticket string, data []byte, expires time.Time) error {
	_, err := x.tx.ExecContext(ctx, "DELETE FROM ai_pending WHERE account_id=$1 AND (surface=$2 OR $3)", x.account.ID, x.identity.Surface, reset)
	if err != nil || ticket == "" {
		return err
	}
	_, err = x.tx.ExecContext(ctx, "INSERT INTO ai_pending(account_id,surface,ticket,proposal,expires_at) VALUES($1,$2,$3,$4,$5)", x.account.ID, x.identity.Surface, ticket, data, expires)
	return err
}

func (x *transaction) SaveMemory(ctx context.Context, data []byte, expires time.Time) error {
	if data == nil {
		_, err := x.tx.ExecContext(ctx, "DELETE FROM ai_dialogs WHERE account_id=$1", x.account.ID)
		return err
	}
	_, err := x.tx.ExecContext(ctx, `INSERT INTO ai_dialogs VALUES($1,$2,$3) ON CONFLICT(account_id) DO UPDATE SET memory=EXCLUDED.memory,expires_at=EXCLUDED.expires_at`, x.account.ID, data, expires)
	return err
}

func (x *transaction) SaveReceipt(ctx context.Context, requestID string, data []byte, expires time.Time) error {
	_, err := x.tx.ExecContext(ctx, `INSERT INTO ai_receipts VALUES($1,$2,$3,$4,$5) ON CONFLICT(account_id,surface,request_id) DO UPDATE SET result=excluded.result,expires_at=excluded.expires_at`, x.account.ID, x.identity.Surface, requestID, data, expires)
	return err
}
