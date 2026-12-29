package messenger

import (
	"context"
	"errors"
	"strings"
)

const Telegram = "telegram"
const Max = "max"

var ErrInvalid = errors.New("invalid messenger settings")
var ErrConflict = errors.New("settings changed")

type Settings struct {
	Channel string   `json:"channel"`
	Enabled bool     `json:"enabled"`
	All     bool     `json:"all_universities"`
	IDs     []string `json:"university_ids"`
	Version int64    `json:"version"`
}

type Reader interface {
	Enabled(ctx context.Context, channel string) (bool, error)
	Allows(ctx context.Context, channel, university string) (bool, error)
	Read(ctx context.Context, channel string) (Settings, error)
}

type Scope struct {
	Reader  Reader
	Channel string
}

func (s Scope) Enabled(ctx context.Context) (bool, error) {
	if s.Reader == nil {
		return false, ErrInvalid
	}
	return s.Reader.Enabled(ctx, s.Channel)
}

func (s Scope) Allows(ctx context.Context, university string) (bool, error) {
	if s.Reader == nil {
		if s.Channel == "" {
			return true, nil
		}
		return false, ErrInvalid
	}
	return s.Reader.Allows(ctx, s.Channel, university)
}

func (s Scope) Read(ctx context.Context) (Settings, error) {
	if s.Reader == nil {
		return Settings{}, ErrInvalid
	}
	return s.Reader.Read(ctx, s.Channel)
}

func (m Settings) Includes(id string) bool {
	if !m.Enabled {
		return false
	}
	if m.All {
		return true
	}
	for _, candidate := range m.IDs {
		if candidate == id {
			return true
		}
	}
	return false
}

func (m Settings) Validate() error {
	if (m.Channel != Telegram && m.Channel != Max) || m.Version < 1 || (m.All && len(m.IDs) > 0) || (m.Enabled && !m.All && len(m.IDs) == 0) {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range m.IDs {
		if strings.TrimSpace(id) == "" || seen[id] {
			return ErrInvalid
		}
		seen[id] = true
	}
	return nil
}
