package isuct

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (a *Adapter) FetchGroups(ctx context.Context) ([]domain.Group, error) {
	a.requestCount.Store(0)
	frontier := make([]string, 10)
	for i := range frontier {
		frontier[i] = fmt.Sprint(i)
	}
	seenPrefixes := make(map[string]bool, 128)
	for _, prefix := range frontier {
		seenPrefixes[prefix] = true
	}

	discovered := make(map[string]autocompleteItem, 256)
	for len(frontier) > 0 {
		if len(seenPrefixes) > maxAutocompletePrefixes {
			return nil, fmt.Errorf("isuct FetchGroups: autocomplete request budget exceeded (%d prefixes)", maxAutocompletePrefixes)
		}
		results := a.fetchPrefixBatch(ctx, frontier)
		next := make([]string, 0)
		for _, result := range results {
			if result.err != nil {
				return nil, fmt.Errorf("isuct FetchGroups prefix=%q: %w", result.prefix, result.err)
			}
			for _, item := range result.items {
				if item.Value != "" && item.Label != "" {
					discovered[item.Value] = item
				}
			}
			if len(result.items) < autocompleteLimit {
				continue
			}
			if len([]rune(result.prefix)) >= maxAutocompleteDepth {
				return nil, fmt.Errorf("isuct FetchGroups: autocomplete remained truncated at maximum prefix depth %d", maxAutocompleteDepth)
			}
			for _, suffix := range "0123456789/" {
				child := result.prefix + string(suffix)
				if !seenPrefixes[child] {
					seenPrefixes[child] = true
					next = append(next, child)
				}
			}
		}
		frontier = next
		if len(discovered) > maxGroupsPerRun {
			return nil, fmt.Errorf("isuct FetchGroups: discovered group budget exceeded (%d)", maxGroupsPerRun)
		}
	}

	if len(discovered) == 0 {
		return nil, errors.New("isuct FetchGroups: autocomplete returned no groups")
	}

	now := time.Now()
	groups := make([]domain.Group, 0, len(discovered))
	groupNames := make(map[string]string, len(discovered))
	for extID, item := range discovered {
		groupNames[extID] = item.Label
		groups = append(groups, domain.Group{
			ID:           groupID(extID),
			UniversityID: UniversityID,
			Name:         item.Label,
			IsActive:     true,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })

	a.mu.Lock()
	a.groupNames = groupNames
	a.mu.Unlock()
	return groups, nil
}

type prefixResult struct {
	prefix string
	items  []autocompleteItem
	err    error
}

func (a *Adapter) fetchPrefixBatch(ctx context.Context, prefixes []string) []prefixResult {
	results := make([]prefixResult, len(prefixes))
	sem := make(chan struct{}, autocompleteConcurrency)
	var wg sync.WaitGroup
	for i, prefix := range prefixes {
		i, prefix := i, prefix
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				results[i] = prefixResult{prefix: prefix, err: ctx.Err()}
				return
			}
			items, err := a.fetchGroupsByPrefix(ctx, prefix)
			results[i] = prefixResult{prefix: prefix, items: items, err: err}
		}()
	}
	wg.Wait()
	return results
}

func (a *Adapter) fetchGroupsByPrefix(ctx context.Context, prefix string) ([]autocompleteItem, error) {
	form := url.Values{"search": []string{prefix}}
	body, err := a.do(ctx, http.MethodPost, a.autocompleteURL, form, func(req *http.Request) {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	})
	if err != nil {
		return nil, err
	}
	items, err := parseAutocompleteResponse(body)
	if err != nil {
		return nil, fmt.Errorf("parse autocomplete JSON: %w", err)
	}
	return items, nil
}

type autocompleteItem struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func parseAutocompleteResponse(body []byte) ([]autocompleteItem, error) {
	body = bytes.TrimPrefix(bytes.TrimSpace(body), []byte{0xEF, 0xBB, 0xBF})
	if len(body) == 0 {
		return nil, errors.New("empty response")
	}

	var arr []autocompleteItem
	if err := json.Unmarshal(body, &arr); err == nil && arr != nil {
		result := make([]autocompleteItem, 0, len(arr))
		for _, item := range arr {
			if normalized, ok := normalizeAutocompleteItem(item.Label, item.Value); ok {
				result = append(result, normalized)
			}
		}
		return result, nil
	}

	var obj map[string]string
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, err
	}
	result := make([]autocompleteItem, 0, len(obj))
	for key, value := range obj {
		if item, ok := normalizeAutocompleteItem(value, key); ok {
			result = append(result, item)
		}
	}
	return result, nil
}

func normalizeAutocompleteItem(label, value string) (autocompleteItem, bool) {
	label = strings.TrimSpace(label)
	value = strings.TrimSpace(value)
	if idx := strings.LastIndex(value, "|"); idx >= 0 {
		left := strings.TrimSpace(value[:idx])
		right := strings.TrimSpace(value[idx+1:])
		if label == "" || strings.Contains(label, "|") {
			label = left
		}
		if right != "" {
			return autocompleteItem{Value: right, Label: label}, label != ""
		}
	}
	if idx := strings.Index(label, "|"); idx >= 0 {
		left := strings.TrimSpace(label[:idx])
		right := strings.TrimSpace(label[idx+1:])
		return autocompleteItem{Value: left, Label: right}, left != "" && right != ""
	}
	if label != "" && value != "" {
		return autocompleteItem{Value: value, Label: label}, true
	}
	return autocompleteItem{}, false
}

func groupID(extID string) string { return fmt.Sprintf("%s:group:%s", UniversityID, extID) }

func extractExtID(gid string) string {
	parts := strings.SplitN(gid, ":", 3)
	if len(parts) == 3 && parts[0] == UniversityID && parts[1] == "group" {
		return parts[2]
	}
	return ""
}
