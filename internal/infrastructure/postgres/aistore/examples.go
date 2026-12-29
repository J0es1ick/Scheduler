package aistore

import (
	"context"
	"crypto/sha256"
	"fmt"

	"github.com/google/uuid"
)

func (x *transaction) AddExample(ctx context.Context, text, reason string) error {
	fingerprint := fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	id := uuid.NewString()
	result, err := x.tx.ExecContext(ctx, `INSERT INTO ai_examples(id,phrase,reason) SELECT $1,$2,$3 WHERE NOT EXISTS(SELECT 1 FROM ai_contributions WHERE account_id=$4 AND fingerprint=$5) AND (SELECT count(*) FROM ai_examples WHERE phrase=$2)<3`, id, text, reason, x.account.ID, fingerprint)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	_, err = x.tx.ExecContext(ctx, "INSERT INTO ai_contributions VALUES($1,$2,$3)", id, x.account.ID, fingerprint)
	return err
}
