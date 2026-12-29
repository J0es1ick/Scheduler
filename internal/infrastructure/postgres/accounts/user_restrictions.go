package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (r *UserRepository) Restrictions(ctx context.Context, userID string) (domain.UserRestrictions, error) {
	result, _, err := r.RestrictionsAndLanguage(ctx, userID)
	return result, err
}

func (r *UserRepository) RestrictionsAndLanguage(ctx context.Context, userID string) (domain.UserRestrictions, string, error) {
	var result domain.UserRestrictions
	var language string
	err := r.db.QueryRowContext(ctx, "SELECT bot_blocked, support_blocked, language FROM users WHERE id=$1", userID).Scan(&result.BotBlocked, &result.SupportBlocked, &language)
	if errors.Is(err, sql.ErrNoRows) {
		return result, "", nil
	}
	if err != nil {
		return result, "", fmt.Errorf("read user restrictions: %w", err)
	}
	return result, language, nil
}
