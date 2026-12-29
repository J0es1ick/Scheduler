package profiles

import (
	"context"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/repository"
)

type UserService struct {
	userRepo *repository.UserRepository
}

func NewUserService(userRepo *repository.UserRepository) *UserService {
	return &UserService{userRepo: userRepo}
}

func (s *UserService) RegisterOrGetUser(ctx context.Context, telegramID, username string) (*domain.User, error) {
	user, err := s.userRepo.GetUserByID(ctx, telegramID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if user != nil {
		if user.Username != username {
			if updateErr := s.userRepo.UpdateUsername(ctx, user.ID, username); updateErr != nil {
				return nil, fmt.Errorf("failed to update user: %w", updateErr)
			}
			return s.userRepo.GetUserByID(ctx, telegramID)
		}
		return user, nil
	}

	_, err = s.userRepo.CreateUser(ctx, telegramID, username, false)
	if err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	return s.userRepo.GetUserByID(ctx, telegramID)
}

func (s *UserService) GetUser(ctx context.Context, userID string) (*domain.User, error) {
	return s.userRepo.GetUserByID(ctx, userID)
}

func (s *UserService) IsAdmin(ctx context.Context, userID string) (bool, error) {
	user, err := s.userRepo.GetUserByID(ctx, userID)
	if err != nil || user == nil {
		return false, err
	}
	return user.IsAdmin, nil
}

func (s *UserService) MarkTelegramMenuConfigured(ctx context.Context, userID, fingerprint string) error {
	return s.userRepo.MarkMenuConfigured(ctx, userID, fingerprint)
}

func (s *UserService) SetDefaultGroup(ctx context.Context, userID, groupID string) error {
	return s.userRepo.SetDefaultGroup(ctx, userID, groupID)
}

func (s *UserService) SetNotificationsEnabled(ctx context.Context, userID string, enabled bool) error {
	return s.userRepo.SetNotificationsEnabled(ctx, userID, enabled)
}

func (s *UserService) SetLessonReminder(
	ctx context.Context,
	userID string,
	enabled bool,
	minutes int,
) error {
	if minutes < 5 || minutes > 180 {
		return fmt.Errorf("reminder minutes must be between 5 and 180")
	}
	return s.userRepo.SetLessonReminder(ctx, userID, enabled, minutes)
}

func (s *UserService) SetQuietHours(ctx context.Context, userID string, enabled bool, start, end string) error {
	return s.userRepo.SetQuietHours(ctx, userID, enabled, start, end)
}

func (s *UserService) SetSearchScheduleView(
	ctx context.Context,
	userID string,
	format domain.ScheduleViewFormat,
) error {
	if format != domain.ScheduleViewCompact && format != domain.ScheduleViewVisual {
		return fmt.Errorf("unsupported search schedule view format")
	}
	return s.userRepo.SetSearchScheduleView(ctx, userID, format)
}

func (s *UserService) ExportData(ctx context.Context, userID string) (*domain.UserDataExport, error) {
	return s.userRepo.ExportUserData(ctx, userID)
}

func (s *UserService) RequestOwnDataDeletion(ctx context.Context, userID string) error {
	user, err := s.userRepo.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return fmt.Errorf("user not found")
	}
	if user.IsAdmin {
		return fmt.Errorf("remove administrator role before deleting the profile")
	}
	_, err = s.userRepo.EnqueuePrivacyDeletion(ctx, userID)
	return err
}
