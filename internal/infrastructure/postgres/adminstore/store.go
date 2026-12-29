package adminstore

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/accounts"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/channels"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/delivery"
)

type Store struct {
	db         *sqlx.DB
	Accounts   *accounts.UserRepository
	Personal   *postgres.PersonalScheduleRepository
	Broadcasts *delivery.BroadcastRepository
}

var (
	ErrSourceBusy      = errors.New("data source is currently running")
	ErrSourceLifecycle = errors.New("data source lifecycle does not allow enabling")
)

func NewStore(db *sqlx.DB) *Store {
	return &Store{
		db:         db,
		Accounts:   accounts.NewUserRepository(db),
		Personal:   postgres.NewPersonalScheduleRepository(db),
		Broadcasts: delivery.NewBroadcastRepository(db),
	}
}

func (s *Store) DB() *sqlx.DB { return s.db }

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func clamp(value, minimum, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func (s *Store) Messenger(ctx context.Context, channel string) (messenger.Settings, error) {
	return channels.NewScope(s.db, channel).Read(ctx)
}

func (s *Store) SaveMessenger(ctx context.Context, item messenger.Settings) (messenger.Settings, error) {
	return channels.Save(ctx, s.db, item)
}
