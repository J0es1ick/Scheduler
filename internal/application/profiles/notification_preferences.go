package profiles

import (
	"context"

	"github.com/SchedulerTeam/Scheduler/internal/application/validation"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (s *UserService) SaveNotificationPreferences(ctx context.Context, userID string, p domain.NotificationPreferences) error {
	if err := validation.ValidateNotificationPreferences(p); err != nil {
		return err
	}
	return s.userRepo.SaveNotificationPreferences(ctx, userID, p)
}
