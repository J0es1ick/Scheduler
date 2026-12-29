package messenger

import (
	"context"
	"errors"
	"testing"
)

type testReader struct {
	settings Settings
}

func (r testReader) Enabled(_ context.Context, channel string) (bool, error) {
	return channel == r.settings.Channel && r.settings.Enabled, nil
}

func (r testReader) Allows(_ context.Context, channel, university string) (bool, error) {
	return channel == r.settings.Channel && r.settings.Includes(university), nil
}

func (r testReader) Read(_ context.Context, channel string) (Settings, error) {
	if channel != r.settings.Channel {
		return Settings{}, ErrInvalid
	}
	return r.settings, nil
}

func TestChannelIsolation(t *testing.T) {
	reader := testReader{Settings{Channel: Telegram, Enabled: true, IDs: []string{"first"}}}
	for _, tc := range []struct {
		channel, id string
		allowed     bool
	}{{Telegram, "first", true}, {Telegram, "other", false}, {Max, "first", false}} {
		scope := Scope{Reader: reader, Channel: tc.channel}
		ok, err := scope.Allows(t.Context(), tc.id)
		if err != nil || ok != tc.allowed {
			t.Errorf("%s/%s: %v, %v", tc.channel, tc.id, ok, err)
		}
	}
}

func TestMissingReader(t *testing.T) {
	if ok, err := (Scope{}).Allows(t.Context(), "first"); !ok || err != nil {
		t.Fatalf("unscoped read: %v %v", ok, err)
	}
	for _, channel := range []string{Telegram, Max} {
		scope := Scope{Channel: channel}
		if ok, err := scope.Allows(t.Context(), "first"); ok || !errors.Is(err, ErrInvalid) {
			t.Errorf("allows: %v %v", ok, err)
		}
		if ok, err := scope.Enabled(t.Context()); ok || !errors.Is(err, ErrInvalid) {
			t.Errorf("enabled: %v %v", ok, err)
		}
		if _, err := scope.Read(t.Context()); !errors.Is(err, ErrInvalid) {
			t.Errorf("read: %v", err)
		}
	}
}
