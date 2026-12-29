package isuct

import (
	"bytes"
	"context"
	"crypto/sha256"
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

type httpResponse struct {
	Body        []byte
	StatusCode  int
	ContentType string
}

func (a *Adapter) do(
	ctx context.Context,
	method, requestURL string,
	form url.Values,
	configure func(*http.Request),
) ([]byte, error) {
	response, err := a.doResponse(ctx, method, requestURL, form, configure)
	return response.Body, err
}

func (a *Adapter) doResponse(
	ctx context.Context,
	method, requestURL string,
	form url.Values,
	configure func(*http.Request),
) (httpResponse, error) {
	var lastErr error
	var lastResponse httpResponse
	for attempt := 1; attempt <= maxHTTPAttempts; attempt++ {
		if a.requestCount.Add(1) > maxRequestsPerRun {
			return lastResponse, source.NewDiagnosticError(
				fmt.Errorf("isuct HTTP request budget exceeded (%d)", maxRequestsPerRun),
				source.ResponseDiagnostic{
					Category: "request_budget_exceeded", Summary: "Превышен безопасный лимит HTTP-запросов ИГХТУ",
					Retryable: false, StopBatch: true,
				},
			)
		}
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, err := http.NewRequestWithContext(ctx, method, requestURL, body)
		if err != nil {
			return httpResponse{}, err
		}
		setCommonHeaders(req)
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		}
		if configure != nil {
			configure(req)
		}
		resp, err := a.client.Do(req)
		if err == nil {
			responseBody, readErr := scraper.ReadLimitedBody(resp.Body, scraper.MaxResponseBodyBytes)
			resp.Body.Close()
			lastResponse = httpResponse{
				Body:        responseBody,
				StatusCode:  resp.StatusCode,
				ContentType: resp.Header.Get("Content-Type"),
			}
			if readErr != nil {
				if errors.Is(readErr, scraper.ErrResponseTooLarge) {
					return lastResponse, readErr
				}
				err = readErr
			} else if resp.StatusCode == http.StatusOK {
				return lastResponse, nil
			} else {
				err = fmt.Errorf("HTTP %d", resp.StatusCode)
				if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
					return lastResponse, err
				}
			}
		}
		lastErr = err
		if attempt == maxHTTPAttempts {
			break
		}
		delay := time.Duration(attempt) * 300 * time.Millisecond
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return lastResponse, ctx.Err()
		}
	}
	return lastResponse, lastErr
}

func responseDiagnostic(
	response httpResponse,
	category string,
	summary string,
) source.ResponseDiagnostic {
	hash := sha256.Sum256(response.Body)
	return source.ResponseDiagnostic{
		Category:        category,
		Summary:         summary,
		HTTPStatus:      response.StatusCode,
		ContentType:     response.ContentType,
		ResponseSize:    len(response.Body),
		ResponseSHA256:  fmt.Sprintf("%x", hash[:]),
		ResponsePreview: safeResponsePreview(response.Body),
		Retryable:       false,
		StopBatch:       true,
	}
}

func safeResponsePreview(body []byte) string {
	const maximumRunes = 1024
	withoutBOM := bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF})
	if len(withoutBOM) == 0 && len(body) > 0 {
		return "<UTF-8 BOM>"
	}
	value := strings.ToValidUTF8(string(withoutBOM), "�")
	value = strings.Map(func(character rune) rune {
		if character == '\n' || character == '\r' || character == '\t' ||
			character >= 32 {
			return character
		}
		return '�'
	}, value)
	runes := []rune(value)
	if len(runes) > maximumRunes {
		runes = runes[:maximumRunes]
	}
	return string(runes)
}

func setCommonHeaders(req *http.Request) {
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ScheduleBot/1.0; +https://github.com/SchedulerTeam/Scheduler)")
	req.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
}
