package ispu

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/source"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/scraper"
)

const (
	UniversityID = "ispu"

	defaultBaseURL     = "http://schedule.ispu.ru"
	httpTimeout        = 45 * time.Second
	maxHTTPAttempts    = 3
	maxRequestsPerRun  = 12000
	maxSchedulesPerRun = 250
	maxGroupsPerRun    = 10000

	scheduleControl = "ctl00$ContentPlaceHolder1$ddlSchedule"
	facultyControl  = "ctl00$ContentPlaceHolder1$ddlSubDivision"
	courseControl   = "ctl00$ContentPlaceHolder1$ddlCorse"
	groupControl    = "ctl00$ContentPlaceHolder1$ddlObjectValue"
	subgroupControl = "ctl00$ContentPlaceHolder1$rblSubGroup"
)

var (
	reDate          = regexp.MustCompile(`\b(\d{2}\.\d{2}\.\d{4})\b`)
	reScheduleRange = regexp.MustCompile(`(?i)начало\s*:\s*(\d{2}\.\d{2}\.\d{4})([^()]*)\s*[-–—]\s*окончание\s*:\s*(\d{2}\.\d{2}\.\d{4})`)
	reStartWeek     = regexp.MustCompile(`(?:^|\s)([12])\s+недел[ияи](?:\s|$)`)
	reTime          = regexp.MustCompile(`^\s*(\d{1,2})[\.:](\d{2})\s*[-–—]\s*(\d{1,2})[\.:](\d{2})\s*$`)
	reSpaces        = regexp.MustCompile(`\s+`)
	reLessonMarker  = regexp.MustCompile(`(?i)(?:^|\s)(пр\.\s*з\.|пр\.з\.|пр\.|пз\.|лаб\.|лек\.|лк\.|сем\.|конс\.|экз\.|зач\.)(?:\s|$)`)
	reTeacherPrefix = regexp.MustCompile(`^(([А-ЯЁ][А-Яа-яЁё-]+\s+[А-ЯЁ]\.\s*[А-ЯЁ]\.)(?:\s*,\s*[А-ЯЁ][А-Яа-яЁё-]+\s+[А-ЯЁ]\.\s*[А-ЯЁ]\.)*)(?:\s+(.+))?$`)
	reTeacherTail   = regexp.MustCompile(`\s+(([А-ЯЁ][А-Яа-яЁё-]+\s+[А-ЯЁ]\.\s*[А-ЯЁ]\.)(?:\s*,\s*[А-ЯЁ][А-Яа-яЁё-]+\s+[А-ЯЁ]\.\s*[А-ЯЁ]\.)*)(?:\s+(.+))?$`)
)

type Adapter struct {
	client      *http.Client
	scheduleURL string

	mu           sync.RWMutex
	semesterID   string
	groups       map[string]groupDescriptor
	requestCount atomic.Int64
}

var _ source.Adapter = (*Adapter)(nil)

func New(semesterID string) *Adapter {
	client := &http.Client{
		Timeout:       httpTimeout,
		CheckRedirect: scraper.SameHostRedirectPolicy(5),
	}
	return newAdapter(defaultBaseURL, semesterID, client)
}

func newAdapter(baseURL, semesterID string, client *http.Client) *Adapter {
	return &Adapter{
		client:      client,
		scheduleURL: strings.TrimRight(baseURL, "/") + "/",
		semesterID:  semesterID,
		groups:      make(map[string]groupDescriptor),
	}
}

func (a *Adapter) Name() string         { return "ИГЭУ" }
func (a *Adapter) UniversityID() string { return UniversityID }

func (a *Adapter) SetSemesterID(id string) {
	a.mu.Lock()
	a.semesterID = id
	a.mu.Unlock()
}

func (a *Adapter) pageForOption(ctx context.Context, current *webFormsPage, control string, item option) (*webFormsPage, error) {
	if item.selected {
		return current, nil
	}
	return a.postSelection(ctx, current.form, control, control, item.value)
}

func (a *Adapter) FetchSchedule(ctx context.Context, gid string) ([]domain.Lesson, error) {
	extID := extractExtID(gid)
	if extID == "" {
		return nil, fmt.Errorf("ispu FetchSchedule: invalid groupID=%q", gid)
	}

	a.mu.RLock()
	descriptor, ok := a.groups[extID]
	semesterID := a.semesterID
	a.mu.RUnlock()
	if !ok || len(descriptor.paths) == 0 {
		return nil, fmt.Errorf("ispu FetchSchedule: group %s was not discovered", gid)
	}

	var combined []domain.Lesson
	for _, path := range descriptor.paths {
		var err error
		groupPage := path.selectedPage
		if groupPage == nil {
			groupPage, err = a.postSelection(ctx, path.form, groupControl, groupControl, path.groupValue)
			if err != nil {
				return nil, fmt.Errorf("ispu FetchSchedule group=%s schedule=%q: %w", descriptor.name, path.scheduleLabel, err)
			}
		}

		subgroups := radioOptions(groupPage.doc, subgroupControl)
		if len(subgroups) == 0 {
			lessons, err := parseScheduleTable(groupPage.doc, gid, semesterID, path.scheduleLabel)
			if err != nil {
				return nil, fmt.Errorf("ispu FetchSchedule group=%s: %w", descriptor.name, err)
			}
			combined = append(combined, lessons...)
			continue
		}

		pages := make([][]domain.Lesson, len(subgroups))
		for i, subgroup := range subgroups {
			page := groupPage
			if !subgroup.selected {
				eventTarget := subgroupControl + "$" + strconv.Itoa(i)
				page, err = a.postSelection(ctx, groupPage.form, eventTarget, subgroupControl, subgroup.value)
				if err != nil {
					return nil, fmt.Errorf("ispu FetchSchedule group=%s subgroup=%q: %w", descriptor.name, subgroup.label, err)
				}
			}
			pages[i], err = parseScheduleTable(page.doc, gid, semesterID, path.scheduleLabel)
			if err != nil {
				return nil, fmt.Errorf("ispu FetchSchedule group=%s subgroup=%q: %w", descriptor.name, subgroup.label, err)
			}
		}
		combined = append(combined, mergeSubgroupPages(pages)...)
	}

	combined = deduplicateLessons(combined)
	for i := range combined {
		combined[i].ID = lessonStableID(combined[i])
	}
	sort.SliceStable(combined, func(i, j int) bool {
		leftDate, rightDate := lessonSortDate(combined[i]), lessonSortDate(combined[j])
		if !leftDate.Equal(rightDate) {
			return leftDate.Before(rightDate)
		}
		if combined[i].TimeStart != combined[j].TimeStart {
			return combined[i].TimeStart < combined[j].TimeStart
		}
		return combined[i].Subject < combined[j].Subject
	})
	return combined, nil
}

func normalizeText(value string) string {
	return strings.TrimSpace(reSpaces.ReplaceAllString(value, " "))
}
