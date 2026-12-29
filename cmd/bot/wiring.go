package main

import (
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/handlers"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/state"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/application/catalog"
	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/application/metrics"
	"github.com/SchedulerTeam/Scheduler/internal/application/profiles"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/application/subscriptions"
	"github.com/SchedulerTeam/Scheduler/internal/application/support"
	"github.com/SchedulerTeam/Scheduler/internal/config"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/accounts"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/aistore"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/channels"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/operations"
	supportrepo "github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/support"
)

type telegramRuntime struct {
	users    *accounts.UserRepository
	schedule *scheduling.ScheduleService
	scope    messenger.Scope
	handler  *handlers.Handler
}

func newTelegramRuntime(db *sqlx.DB, cfg *config.Config, manager *state.Manager, limiter *telegramlimit.Limiter) telegramRuntime {
	users := accounts.NewUserRepository(db)
	scope := channels.NewScope(db, messenger.Telegram)
	schedule := postgres.NewScheduleService(db, scope)
	groups := catalog.NewGroupService(postgres.NewGroupRepository(db))
	universities := catalog.NewUniversityService(postgres.NewUniversityRepository(db))
	groups.Scope = scope
	universities.Scope = scope
	handler := handlers.NewHandler(handlers.Dependencies{
		Schedule:       schedule,
		Users:          profiles.NewUserService(users),
		Groups:         groups,
		Universities:   universities,
		State:          manager,
		Subscriptions:  subscriptions.NewSubscriptionService(accounts.NewSubscriptionRepository(db)),
		Support:        support.NewSupportRequestService(supportrepo.NewSupportRequestRepository(db)),
		Metrics:        metrics.NewMetricsService(operations.NewMetricsRepository(db)),
		Chats:          profiles.NewChatProfileService(accounts.NewChatProfileRepository(db)),
		Limiter:        limiter,
		AdminPublicURL: cfg.Admin.PublicURL,
		ProjectURL:     cfg.ProjectURL,
	})
	handler.Languages = users
	handler.Assistant = assistant.Connect(cfg.AssistantPort, cfg.AssistantSocket)
	handler.AI = &assistant.Engine{Store: aistore.New(db), Parser: handler.Assistant, PublicURL: cfg.Admin.PublicURL}
	return telegramRuntime{users: users, schedule: schedule, scope: scope, handler: handler}
}
