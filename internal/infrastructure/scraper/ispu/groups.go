package ispu

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type groupDescriptor struct {
	name  string
	paths []groupPath
}

type groupPath struct {
	form          url.Values
	selectedPage  *webFormsPage
	scheduleLabel string
	facultyLabel  string
	courseLabel   string
	groupValue    string
}

func (a *Adapter) FetchGroups(ctx context.Context) ([]domain.Group, error) {
	a.requestCount.Store(0)
	root, err := a.getPage(ctx)
	if err != nil {
		return nil, fmt.Errorf("ispu FetchGroups: open schedule: %w", err)
	}

	schedules := selectOptions(root.doc, scheduleControl)
	if len(schedules) == 0 {
		return nil, errors.New("ispu FetchGroups: schedule options not found")
	}
	if len(schedules) > maxSchedulesPerRun {
		return nil, fmt.Errorf("ispu FetchGroups: schedule budget exceeded (%d)", maxSchedulesPerRun)
	}

	discovered := make(map[string]groupDescriptor, 256)
	pathKeys := make(map[string]map[string]bool, 256)
	for _, scheduleOption := range schedules {
		schedulePage, err := a.pageForOption(ctx, root, scheduleControl, scheduleOption)
		if err != nil {
			return nil, fmt.Errorf("ispu FetchGroups: select schedule %q: %w", scheduleOption.label, err)
		}
		faculties := selectOptions(schedulePage.doc, facultyControl)
		if len(faculties) == 0 {
			return nil, fmt.Errorf("ispu FetchGroups: no faculties for schedule %q", scheduleOption.label)
		}

		for _, facultyOption := range faculties {
			facultyPage, err := a.pageForOption(ctx, schedulePage, facultyControl, facultyOption)
			if err != nil {
				return nil, fmt.Errorf("ispu FetchGroups: select faculty %q in %q: %w", facultyOption.label, scheduleOption.label, err)
			}
			courses := selectOptions(facultyPage.doc, courseControl)
			for _, courseOption := range courses {
				coursePage, err := a.pageForOption(ctx, facultyPage, courseControl, courseOption)
				if err != nil {
					return nil, fmt.Errorf("ispu FetchGroups: select course %q, faculty %q: %w", courseOption.label, facultyOption.label, err)
				}
				groupOptions := selectOptions(coursePage.doc, groupControl)
				for _, groupOption := range groupOptions {
					groupValue := strings.TrimSpace(groupOption.value)
					if groupValue == "" || strings.TrimSpace(groupOption.label) == "" {
						continue
					}
					extID := groupSourceKey(facultyOption.value, courseOption.value, groupValue)
					descriptor := discovered[extID]
					if descriptor.name == "" {
						descriptor.name = displayGroupName(courseOption.label, groupOption.label)
					}
					pathKey := strings.Join([]string{scheduleOption.value, facultyOption.value, courseOption.value}, "|")
					if pathKeys[extID] == nil {
						pathKeys[extID] = make(map[string]bool)
					}
					if !pathKeys[extID][pathKey] {
						pathKeys[extID][pathKey] = true
						var selectedPage *webFormsPage
						if groupOption.selected {
							selectedPage = coursePage
						}
						descriptor.paths = append(descriptor.paths, groupPath{
							form:          cloneValues(coursePage.form),
							selectedPage:  selectedPage,
							scheduleLabel: scheduleOption.label,
							facultyLabel:  facultyOption.label,
							courseLabel:   courseOption.label,
							groupValue:    groupValue,
						})
					}
					discovered[extID] = descriptor
				}
			}
		}
	}

	if len(discovered) == 0 {
		return nil, errors.New("ispu FetchGroups: no groups found in published schedules")
	}
	if len(discovered) > maxGroupsPerRun {
		return nil, fmt.Errorf("ispu FetchGroups: group budget exceeded (%d)", maxGroupsPerRun)
	}
	makeGroupNamesUnique(discovered)

	now := time.Now()
	groups := make([]domain.Group, 0, len(discovered))
	for extID, descriptor := range discovered {
		groups = append(groups, domain.Group{
			ID:           groupID(extID),
			UniversityID: UniversityID,
			Name:         descriptor.name,
			IsActive:     true,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}
	sort.Slice(groups, func(i, j int) bool { return naturalLess(groups[i].Name, groups[j].Name) })

	a.mu.Lock()
	a.groups = discovered
	a.mu.Unlock()
	return groups, nil
}

func displayGroupName(course, group string) string {
	course = normalizeText(course)
	group = normalizeText(group)
	if course == "" || strings.HasPrefix(group, course+"-") || strings.HasPrefix(group, course+"/") {
		return group
	}
	return course + "-" + group
}

func makeGroupNamesUnique(groups map[string]groupDescriptor) {
	byName := make(map[string][]string)
	for extID, descriptor := range groups {
		byName[descriptor.name] = append(byName[descriptor.name], extID)
	}
	for name, ids := range byName {
		if len(ids) <= 1 {
			continue
		}
		for _, extID := range ids {
			descriptor := groups[extID]
			faculty := ""
			if len(descriptor.paths) > 0 {
				faculty = descriptor.paths[0].facultyLabel
			}
			if faculty == "" {
				faculty = extID
			}
			descriptor.name = fmt.Sprintf("%s (%s)", name, faculty)
			groups[extID] = descriptor
		}
	}
}

func naturalLess(left, right string) bool {
	leftParts := strings.FieldsFunc(left, func(r rune) bool { return r == '-' || r == '/' })
	rightParts := strings.FieldsFunc(right, func(r rune) bool { return r == '-' || r == '/' })
	for i := 0; i < len(leftParts) && i < len(rightParts); i++ {
		leftNumber, leftErr := strconv.Atoi(leftParts[i])
		rightNumber, rightErr := strconv.Atoi(rightParts[i])
		if leftErr == nil && rightErr == nil && leftNumber != rightNumber {
			return leftNumber < rightNumber
		}
		if leftParts[i] != rightParts[i] {
			return leftParts[i] < rightParts[i]
		}
	}
	return left < right
}

func groupID(extID string) string { return fmt.Sprintf("%s:group:%s", UniversityID, extID) }

func groupSourceKey(faculty, course, group string) string {
	return strings.Join([]string{url.QueryEscape(faculty), url.QueryEscape(course), url.QueryEscape(group)}, ":")
}

func extractExtID(gid string) string {
	parts := strings.SplitN(gid, ":", 3)
	if len(parts) == 3 && parts[0] == UniversityID && parts[1] == "group" {
		return parts[2]
	}
	return ""
}
