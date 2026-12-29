package isuct

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/scraper"
)

const (
	UniversityID = "isuct"

	defaultBaseURL = "https://www.isuct.ru"
	httpTimeout    = 45 * time.Second

	autocompleteLimit       = 15
	autocompleteConcurrency = 4
	maxHTTPAttempts         = 3
	maxScheduleAttempts     = 3
	maxAutocompleteDepth    = 8
	maxAutocompletePrefixes = 5000
	maxGroupsPerRun         = 10000
	maxRequestsPerRun       = 12000
)

var (
	cssToLessonType = map[string]domain.LessonType{
		"type-lk":   domain.LessonTypeLecture,
		"type-pz":   domain.LessonTypePractice,
		"type-lab":  domain.LessonTypeLab,
		"type-sem":  domain.LessonTypeSeminar,
		"type-kons": domain.LessonTypeConsultation,
	}
	colToDayOfWeek = []int{1, 2, 3, 4, 5, 6}

	reDates   = regexp.MustCompile(`(?i)с\s+(\d{2}\.\d{2}\.\d{4})\s+по\s+(\d{2}\.\d{2}\.\d{4})`)
	reTime    = regexp.MustCompile(`^\s*(\d{2}:\d{2})\s*[-–—]\s*(\d{2}:\d{2})\s*$`)
	reTeacher = regexp.MustCompile(`\s+([А-ЯЁ][а-яёА-ЯЁ-]+(?:\s+[А-ЯЁ]\.[А-ЯЁ]\.)+(?:,\s*[А-ЯЁ][а-яёА-ЯЁ-]+(?:\s+[А-ЯЁ]\.[А-ЯЁ]\.)+)*)$`)
	reSpaces  = regexp.MustCompile(`\s{2,}`)
	reTags    = regexp.MustCompile(`<[^>]+>`)

	typeAbbrevs = []string{" пр.з. ", " лаб. ", " лк. ", " сем. ", " конс. "}

	errEmptyAJAXResponse = errors.New("isuct: empty AJAX response")
)

type Adapter struct {
	client          *http.Client
	baseURL         string
	scheduleURL     string
	autocompleteURL string
	ajaxURL         string

	mu           sync.RWMutex
	semesterID   string
	groupNames   map[string]string
	formBuildID  string
	requestCount atomic.Int64
}

var _ source.Adapter = (*Adapter)(nil)

func New(semesterID string) *Adapter {
	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Timeout:       httpTimeout,
		Jar:           jar,
		CheckRedirect: scraper.SameHostRedirectPolicy(5),
	}
	return newAdapter(defaultBaseURL, semesterID, client)
}

func newAdapter(baseURL, semesterID string, client *http.Client) *Adapter {
	baseURL = strings.TrimRight(baseURL, "/")
	return &Adapter{
		client:          client,
		baseURL:         baseURL,
		scheduleURL:     baseURL + "/student/schedule",
		autocompleteURL: baseURL + "/index.php?q=student/schedule/currentstudentsgroups",
		ajaxURL:         baseURL + "/system/ajax",
		semesterID:      semesterID,
		groupNames:      make(map[string]string),
	}
}

func (a *Adapter) SetSemesterID(id string) {
	a.mu.Lock()
	a.semesterID = id
	a.mu.Unlock()
}

func (a *Adapter) Name() string         { return "ИГХТУ" }
func (a *Adapter) UniversityID() string { return UniversityID }

func (a *Adapter) FetchSchedule(ctx context.Context, gid string) ([]domain.Lesson, error) {
	extID := extractExtID(gid)
	if extID == "" {
		return nil, fmt.Errorf("isuct FetchSchedule: invalid groupID=%q", gid)
	}

	a.mu.RLock()
	groupName := a.groupNames[extID]
	semesterID := a.semesterID
	a.mu.RUnlock()
	if groupName == "" {
		groupName = extID
	}

	var lastErr error
	for attempt := 1; attempt <= maxScheduleAttempts; attempt++ {
		formBuildID, err := a.getFormBuildID(ctx)
		if err != nil {
			return nil, fmt.Errorf("isuct FetchSchedule: get form token: %w", err)
		}
		fragment, err := a.postScheduleAJAX(ctx, extID, groupName, formBuildID)
		if err == nil {
			lessons, parseErr := parseScheduleTable(fragment, gid, semesterID)
			if parseErr == nil {
				return lessons, nil
			}
			err = fmt.Errorf("parse schedule table: %w", parseErr)
		}
		lastErr = err
		if errors.Is(err, errEmptyAJAXResponse) {
			a.invalidateFormBuildID(formBuildID)
		}
		if attempt < maxScheduleAttempts {
			select {
			case <-time.After(time.Duration(attempt) * 400 * time.Millisecond):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return nil, fmt.Errorf("isuct FetchSchedule group=%s: %w", groupName, lastErr)
}
