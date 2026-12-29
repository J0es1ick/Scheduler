package service

import (
	"context"
	"fmt"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/repository"
	"github.com/google/uuid"
)

type SubscriptionService struct {
	subRepo *repository.SubscriptionRepository
}

func NewSubscriptionService(subRepo *repository.SubscriptionRepository) *SubscriptionService {
	return &SubscriptionService{subRepo: subRepo}
}

func (s *SubscriptionService) AcceptGroupInvitation(ctx context.Context, userID, groupID string, subgroup int, primary bool) error {
	if subgroup < 0 || subgroup > 100 {
		return fmt.Errorf("invalid subgroup")
	}
	return s.subRepo.AcceptGroupInvitation(ctx, uuid.NewString(), userID, groupID, subgroup, primary)
}

func (s *SubscriptionService) Subscribe(ctx context.Context, userID, objectID, objectType string) error {
	id := uuid.New().String()
	if objectType == "group" {
		return s.subRepo.UpsertActiveGroupSubscription(ctx, id, userID, objectID)
	}
	return s.subRepo.UpsertSubscription(ctx, id, userID, objectID, objectType)
}

func (s *SubscriptionService) SubscribeAndSetDefault(ctx context.Context, userID, groupID string) error {
	return s.subRepo.SubscribeAndSetDefault(ctx, uuid.NewString(), userID, groupID)
}

func (s *SubscriptionService) SetDefaultGroup(ctx context.Context, userID, groupID string) error {
	return s.subRepo.SetDefaultSubscribedGroup(ctx, userID, groupID)
}

func (s *SubscriptionService) UnsubscribeAndSelectDefault(
	ctx context.Context,
	userID, groupID string,
) (string, error) {
	return s.subRepo.UnsubscribeAndSelectDefault(ctx, userID, groupID)
}

func (s *SubscriptionService) Unsubscribe(ctx context.Context, userID, objectID, objectType string) error {
	return s.subRepo.DeleteSubscriptionByObject(ctx, userID, objectID, objectType)
}

func (s *SubscriptionService) GetUserSubscriptions(ctx context.Context, userID string) ([]domain.Subscription, error) {
	return s.subRepo.GetSubscriptionsByUserID(ctx, userID)
}

func (s *SubscriptionService) GetSubscribers(ctx context.Context, objectID, objectType string) ([]string, error) {
	return s.subRepo.GetUserIDsByObject(ctx, objectID, objectType)
}

func (s *SubscriptionService) GetGroupSubscriptions(ctx context.Context, userID string) ([]domain.GroupSubscription, error) {
	return s.subRepo.GetGroupSubscriptions(ctx, userID)
}

func (s *SubscriptionService) HasGroupSubscription(ctx context.Context, userID, groupID string) (bool, error) {
	return s.subRepo.HasGroupSubscription(ctx, userID, groupID)
}

func (s *SubscriptionService) SetGroupScheduleView(
	ctx context.Context,
	userID string,
	groupID string,
	format domain.ScheduleViewFormat,
) error {
	if format != domain.ScheduleViewCompact && format != domain.ScheduleViewVisual {
		return fmt.Errorf("unsupported schedule view format %q", format)
	}
	return s.subRepo.SetGroupScheduleView(ctx, userID, groupID, format)
}

func (s *SubscriptionService) SetGroupSubgroup(
	ctx context.Context,
	userID string,
	groupID string,
	subgroup int,
) error {
	if subgroup < 0 || subgroup > 100 {
		return fmt.Errorf("unsupported subgroup %d", subgroup)
	}
	return s.subRepo.SetGroupSubgroup(ctx, userID, groupID, subgroup)
}
