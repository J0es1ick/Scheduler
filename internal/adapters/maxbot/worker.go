package maxbot

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/maxchannel"
)

func (b *Bot) Run(ctx context.Context) {
	go b.deliver(ctx)
	ticker := time.NewTicker(550 * time.Millisecond)
	defer ticker.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-cleanup.C:
			if err := b.store.Cleanup(ctx); err != nil {
				slog.Warn("MAX cleanup failed")
			}
		case <-ticker.C:
			work, cancel := context.WithTimeout(ctx, 20*time.Second)
			err := b.process(work)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.Warn("MAX update processing failed")
				ticker.Reset(5 * time.Second)
			} else {
				ticker.Reset(550 * time.Millisecond)
			}
		}
	}
}

func (b *Bot) process(ctx context.Context) error {
	job, err := b.store.Claim(ctx)
	if err != nil || job == nil {
		return err
	}
	if job.Attempts > 6 {
		return b.store.Finish(ctx, *job)
	}
	if job.Response == "" {
		if err = b.prepareReply(ctx, job); err != nil {
			return err
		}
	}
	valid, err := b.store.CanSend(ctx, *job)
	if err != nil || !valid {
		return err
	}
	var status int
	var sendErr error
	for _, part := range dialogue.Parts(job.Response) {
		status, sendErr = b.post(ctx, fmt.Sprintf("/messages?user_id=%d", job.User), map[string]string{"text": part})
		if sendErr != nil {
			break
		}
	}
	if sendErr != nil {
		slog.Warn("MAX delivery failed", "status", status, "attempt", job.Attempts)
		if job.Attempts < 6 && (status == 0 || status == 429 || status >= 500) {
			return b.store.Retry(ctx, *job, (5<<job.Attempts)*time.Second)
		}
	}
	return b.store.Finish(ctx, *job)
}

func (b *Bot) prepareReply(ctx context.Context, job *maxchannel.Job) error {
	data, err := b.store.LoadDialog(ctx, job.User)
	if err != nil {
		return err
	}
	var state profile
	if len(data) > 0 {
		if err = json.Unmarshal(data, &state); err != nil {
			return err
		}
	}
	job.Response, err = b.interact(ctx, job.ID, job.User, &state, job.Input)
	if err != nil {
		return err
	}
	var encoded []byte
	if state.Stage != "" {
		encoded, err = json.Marshal(state)
		if err != nil {
			return err
		}
	}
	return b.store.SaveReply(ctx, *job, encoded)
}
