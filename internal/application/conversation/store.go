package conversation

import (
	"context"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/catalog"
	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type Account struct {
	ID, Owner, Role, Target, University, Stamp string
	Revision                                   int64
	SettingsVersion                            int64
	Consent, Enabled                           bool
}

type Alias struct {
	Alias, Value, Kind, University string
}

type Identity struct {
	Channel, User, Surface string
}

type State struct {
	Memory, Proposal []byte
	Ticket           string
}

type Groups interface {
	catalog.GroupLookup
	GetActiveGroupByID(ctx context.Context, id string) (*domain.Group, error)
}

type Services struct {
	Scope        messenger.Scope
	Schedule     *scheduling.ScheduleService
	Groups       Groups
	Universities *catalog.UniversityService
}

type Receipts interface {
	Receipt(ctx context.Context, accountID, surface, requestID string, now time.Time) ([]byte, error)
	CatalogContains(ctx context.Context, channel, university string) (bool, error)
}

type Transaction interface {
	Receipts
	Advance(ctx context.Context) error
	Apply(ctx context.Context, p Proposal, prepared *scheduling.PreparedChange, note *domain.PersonalNote) error
	ReplacePending(ctx context.Context, reset bool, ticket string, data []byte, expires time.Time) error
	SaveMemory(ctx context.Context, data []byte, expires time.Time) error
	SaveReceipt(ctx context.Context, requestID string, data []byte, expires time.Time) error
	AddExample(ctx context.Context, text, reason string) error
}

type Store interface {
	Receipts
	Services(channel string) Services
	EnsureMax(ctx context.Context, user int64) (string, error)
	Enabled(ctx context.Context, surface string) (bool, error)
	CreateSession(ctx context.Context, hash, channel, user string) error
	CreateDownload(ctx context.Context, hash, user, university string, data []byte) error
	Account(ctx context.Context, identity Identity) (Account, error)
	LoadState(ctx context.Context, accountID, surface string, now time.Time) (State, error)
	WithLockedAccount(ctx context.Context, identity Identity, fn func(Transaction, Account) error) error
	ActiveUniversity(ctx context.Context, id string) (domain.University, error)
	PublicationRevision(ctx context.Context, id string) (string, error)
	Dictionary(ctx context.Context) ([]Alias, error)
	LastAttempt(ctx context.Context, id string) (*time.Time, error)
}
