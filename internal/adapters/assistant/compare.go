package assistant

import (
	"context"
	"encoding/hex"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
)

func (c *Client) Compare(ctx context.Context, text, version string) ([]dialogue.Analysis, error) {
	if _, err := hex.DecodeString(version); err != nil || len(version) != 64 || looksSensitive(text) {
		return nil, dialogue.ErrInvalid
	}
	input := dialogue.Request{Text: text, Context: "free"}
	actual, err := c.Parse(ctx, input)
	if err != nil {
		return nil, err
	}
	other := *c
	other.endpoint = strings.TrimSuffix(c.endpoint, "/parse") + "/candidate/" + version
	proposed, err := other.Parse(ctx, input)
	if err != nil {
		return nil, err
	}
	if proposed.Version != version {
		return nil, dialogue.ErrProtocol
	}
	return []dialogue.Analysis{actual, proposed}, nil
}
