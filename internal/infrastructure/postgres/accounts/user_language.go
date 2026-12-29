package accounts

import (
	"context"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (r *UserRepository) SetLanguage(ctx context.Context, userID, language string) error {
	if language != "ru" && language != "en" {
		return domain.ErrNotFound
	}
	result, err := r.db.ExecContext(ctx, "UPDATE users SET language=$2, telegram_menu_fingerprint='', updated_at=now() WHERE id=$1 AND NOT bot_blocked", userID, language)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return domain.ErrNotFound
	}
	return err
}
