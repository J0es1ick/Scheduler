package subscriptions

import (
	"context"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type SubscriptionStore interface {
	AcceptGroupInvitation(ctx context.Context, id, userID, groupID string, subgroup int, primary bool) error
	DeleteSubscriptionByObject(ctx context.Context, userID, objectID, objectType string) error
	GetGroupSubscriptions(ctx context.Context, userID string) ([]domain.GroupSubscription, error)
	GetSubscriptionsByUserID(ctx context.Context, userID string) ([]domain.Subscription, error)
	GetUserIDsByObject(ctx context.Context, objectID, objectType string) ([]string, error)
	HasGroupSubscription(ctx context.Context, userID, groupID string) (bool, error)
	SetDefaultSubscribedGroup(ctx context.Context, userID, groupID string) error
	SetGroupScheduleView(ctx context.Context, userID string, groupID string, format domain.ScheduleViewFormat) error
	SetGroupSubgroup(ctx context.Context, userID string, groupID string, subgroup int) error
	SubscribeAndSetDefault(ctx context.Context, id, userID, groupID string) error
	UnsubscribeAndSelectDefault(ctx context.Context, userID, groupID string) (string, error)
	UpsertActiveGroupSubscription(ctx context.Context, id, userID, groupID string) error
	UpsertSubscription(ctx context.Context, id, userID, objectID, objectType string) error
}
