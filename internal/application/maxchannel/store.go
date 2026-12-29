package maxchannel

import (
	"context"
	"time"
)

type Binding struct {
	Role, University, TargetID, TargetName string
}

type Profile struct {
	Language             string
	Blocked, HasSchedule bool
}

type Job struct {
	ID              string
	User            int64
	Input, Response string
	Attempts        int
}

type Recipient struct {
	Language                                   string
	MaxID                                      int64
	Owner, Target, University, Timezone, Daily string
	Minutes                                    int
	Since                                      time.Time
}

type Delivery struct {
	MaxID              int64
	Job                string
	Progress, Attempts int
}

type Inbox interface {
	Enqueue(ctx context.Context, id string, user int64, input string) error
	Cleanup(ctx context.Context) error
	Claim(ctx context.Context) (*Job, error)
	LoadDialog(ctx context.Context, user int64) ([]byte, error)
	SaveReply(ctx context.Context, job Job, state []byte) error
	CanSend(ctx context.Context, job Job) (bool, error)
	Retry(ctx context.Context, job Job, delay time.Duration) error
	Finish(ctx context.Context, job Job) error
}

type Deliveries interface {
	Recipients(ctx context.Context) ([]Recipient, error)
	ClaimDelivery(ctx context.Context, maxID int64, job string, now, expires time.Time) (*Delivery, error)
	CanDeliver(ctx context.Context, recipient Recipient, delivery Delivery) (bool, error)
	StopDelivery(ctx context.Context, delivery Delivery) error
	AdvanceDelivery(ctx context.Context, delivery Delivery, done bool) error
}

type Store interface {
	SetLanguage(ctx context.Context, owner, language string) error
	Inbox
	Deliveries
	Profile(ctx context.Context, owner string) (Profile, error)
	HasPending(ctx context.Context, user int64) (bool, error)
	Bind(ctx context.Context, owner string, binding Binding) error
}
