package isuct

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
)

func (a *Adapter) getFormBuildID(ctx context.Context) (string, error) {
	a.mu.RLock()
	token := a.formBuildID
	a.mu.RUnlock()
	if token != "" {
		return token, nil
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if a.formBuildID != "" {
		return a.formBuildID, nil
	}
	body, err := a.do(ctx, http.MethodGet, a.scheduleURL, nil, nil)
	if err != nil {
		return "", err
	}
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	form := doc.Find("#studschedule-form")
	token, _ = form.Find(`input[name="form_build_id"]`).Attr("value")
	formID, _ := form.Find(`input[name="form_id"]`).Attr("value")
	if token == "" || formID != "studschedule_form" {
		return "", errors.New("schedule form token not found")
	}
	a.formBuildID = token
	return token, nil
}

func (a *Adapter) invalidateFormBuildID(token string) {
	a.mu.Lock()
	if a.formBuildID == token {
		a.formBuildID = ""
	}
	a.mu.Unlock()
}

func (a *Adapter) postScheduleAJAX(ctx context.Context, extID, groupName, formBuildID string) (string, error) {
	form := url.Values{}
	form.Set("type", "currentstudentsgroups")
	form.Set("idgr", groupName)
	form.Set("idaud", "")
	form.Set("idprep", "")
	form.Set("idprepid", "")
	form.Set("idaudid", "")
	form.Set("idgrid", extID)
	form.Set("op", "Показать расписание")
	form.Set("form_build_id", formBuildID)
	form.Set("form_id", "studschedule_form")
	form.Set("_triggering_element_name", "op")
	form.Set("_triggering_element_value", "Показать расписание")
	form.Set("ajax_page_state[theme]", "isuct")

	response, err := a.doResponse(ctx, http.MethodPost, a.ajaxURL, form, func(req *http.Request) {
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Referer", a.scheduleURL)
		req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	})
	if err != nil {
		if response.StatusCode > 0 {
			return "", source.NewDiagnosticError(
				err,
				responseDiagnostic(
					response,
					"isuct.ajax.http_status",
					fmt.Sprintf(
						"ИГХТУ вернул HTTP %d вместо расписания",
						response.StatusCode,
					),
				),
			)
		}
		return "", err
	}
	fragment, err := parseAJAXScheduleFragment(response.Body)
	if err == nil {
		return fragment, nil
	}
	category := "isuct.ajax.invalid_response"
	summary := "ИГХТУ вернул некорректный AJAX-ответ вместо расписания"
	if errors.Is(err, errEmptyAJAXResponse) {
		category = "isuct.ajax.empty_response"
		summary = "ИГХТУ вернул пустой AJAX-ответ вместо расписания"
	}
	return "", source.NewDiagnosticError(
		err,
		responseDiagnostic(response, category, summary),
	)
}

type ajaxCommand struct {
	Command string `json:"command"`
	Data    string `json:"data"`
}

func parseAJAXScheduleFragment(body []byte) (string, error) {
	body = bytes.TrimPrefix(bytes.TrimSpace(body), []byte{0xEF, 0xBB, 0xBF})
	if len(body) == 0 {
		return "", errEmptyAJAXResponse
	}
	var commands []ajaxCommand
	if err := json.Unmarshal(body, &commands); err != nil {
		return "", fmt.Errorf("decode AJAX JSON: %w", err)
	}
	if len(commands) == 0 {
		return "", errEmptyAJAXResponse
	}
	for _, command := range commands {
		if command.Command != "insert" {
			continue
		}
		if strings.Contains(command.Data, `class="schedule"`) {
			return command.Data, nil
		}
		if strings.Contains(command.Data, "form-ajax-node-content") {
			return "", nil
		}
	}
	return "", errors.New("schedule fragment not found in AJAX response")
}
