package ispu

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/scraper"
)

func (a *Adapter) do(ctx context.Context, method string, form url.Values) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= maxHTTPAttempts; attempt++ {
		if a.requestCount.Add(1) > maxRequestsPerRun {
			return nil, source.NewDiagnosticError(
				fmt.Errorf("ispu HTTP request budget exceeded (%d)", maxRequestsPerRun),
				source.ResponseDiagnostic{
					Category: "request_budget_exceeded", Summary: "Превышен безопасный лимит HTTP-запросов ИГЭУ",
					Retryable: false, StopBatch: true,
				},
			)
		}
		var requestBody io.Reader
		if form != nil {
			requestBody = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, a.scheduleURL, requestBody)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ScheduleBot/1.0; +https://github.com/SchedulerTeam/Scheduler)")
		req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", strings.TrimRight(a.scheduleURL, "/"))
			req.Header.Set("Referer", a.scheduleURL)
		}

		resp, requestErr := a.client.Do(req)
		if requestErr == nil {
			body, readErr := scraper.ReadLimitedBody(resp.Body, scraper.MaxResponseBodyBytes)
			resp.Body.Close()
			if readErr != nil {
				if errors.Is(readErr, scraper.ErrResponseTooLarge) {
					return nil, readErr
				}
				requestErr = readErr
			} else if resp.StatusCode == http.StatusOK {
				return body, nil
			} else {
				requestErr = fmt.Errorf("HTTP %d", resp.StatusCode)
				if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
					return nil, requestErr
				}
			}
		}
		lastErr = requestErr
		if attempt == maxHTTPAttempts {
			break
		}
		select {
		case <-time.After(time.Duration(attempt) * 300 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}
