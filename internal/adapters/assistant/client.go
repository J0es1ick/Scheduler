package assistant

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
)

type Client struct {
	endpoint string
	http     *http.Client
}

func NewClient(port uint16) *Client {
	return &Client{endpoint: fmt.Sprintf("http://127.0.0.1:%d/v1/parse", port), http: &http.Client{
		Timeout:       time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) Parse(ctx context.Context, input dialogue.Request) (dialogue.Analysis, error) {
	if !utf8.ValidString(input.Text) || utf8.RuneCountInString(input.Text) > 1024 || strings.TrimSpace(input.Text) == "" {
		return dialogue.Analysis{}, dialogue.ErrInvalid
	}
	switch input.Context {
	case "", "free", "setup", "lesson":
	default:
		return dialogue.Analysis{}, dialogue.ErrInvalid
	}
	var result dialogue.Analysis
	if err := c.post(ctx, input, &result); err != nil {
		return dialogue.Analysis{}, err
	}
	if !result.Valid([]rune(input.Text)) {
		return dialogue.Analysis{}, dialogue.ErrProtocol
	}
	return result, nil
}

func (c *Client) post(ctx context.Context, input, output any) error {
	payload, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.send(req, output)
}

func (c *Client) send(req *http.Request, output any) error {
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", dialogue.ErrUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return dialogue.ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 32769))
	if err != nil {
		return fmt.Errorf("%w: %w", dialogue.ErrUnavailable, err)
	}
	if len(data) > 32768 || !utf8.Valid(data) {
		return dialogue.ErrProtocol
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(output) != nil || decoder.Decode(new(any)) != io.EOF {
		return dialogue.ErrProtocol
	}
	return nil
}

func (c *Client) Rank(ctx context.Context, req dialogue.CatalogRequest) (dialogue.CatalogScores, error) {
	var result dialogue.CatalogScores
	if err := c.post(ctx, req, &result); err != nil {
		return dialogue.CatalogScores{}, err
	}
	if _, err := hex.DecodeString(result.Version); err != nil || len(result.Version) != 64 || result.Scores == nil {
		return dialogue.CatalogScores{}, dialogue.ErrProtocol
	}
	return result, nil
}
