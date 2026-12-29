package groupidentity

import (
	"fmt"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type ConflictError struct {
	ExternalGroupID string
	ExistingGroupID string
	ExistingName    string
	IncomingName    string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf(
		"source group id %s changed name from %q to %q",
		e.ExternalGroupID,
		e.ExistingName,
		e.IncomingName,
	)
}

func CanonicalizeSnapshotGroupIDs(
	payload domain.ScheduleSnapshot,
	existing []domain.Group,
) (domain.ScheduleSnapshot, int, error) {
	return CanonicalizeSnapshotGroupIDsWithMappings(payload, existing, nil)
}

func CanonicalizeSnapshotGroupIDsWithMappings(
	payload domain.ScheduleSnapshot,
	existing []domain.Group,
	mappings map[string]domain.GroupSourceIdentityMapping,
) (domain.ScheduleSnapshot, int, error) {
	payload, remapped, _, err := Resolve(payload, existing, mappings)
	return payload, remapped, err
}

func Resolve(
	payload domain.ScheduleSnapshot,
	existing []domain.Group,
	mappings map[string]domain.GroupSourceIdentityMapping,
) (domain.ScheduleSnapshot, int, map[string]domain.GroupSourceIdentityMapping, error) {
	byName := make(map[string]domain.Group, len(existing))
	byID := make(map[string]domain.Group, len(existing))
	for _, group := range existing {
		byName[strings.TrimSpace(group.Name)] = group
		byID[group.ID] = group
	}

	remapped := 0
	discovered := make(map[string]domain.GroupSourceIdentityMapping, len(payload.Groups))
	for index := range payload.Groups {
		group := &payload.Groups[index]
		group.Name = strings.TrimSpace(group.Name)
		originalID := strings.TrimSpace(group.ID)
		externalID := strings.TrimSpace(group.ExternalID)
		if externalID == "" {
			externalID = originalID
		}
		group.ExternalID = externalID
		canonicalID := originalID
		if mapping, ok := mappings[externalID]; ok {
			current, exists := byID[mapping.GroupID]
			if !exists || current.Name != group.Name || mapping.ExpectedName != group.Name {
				existingName := mapping.ExpectedName
				if exists {
					existingName = current.Name
				}
				return payload, remapped, discovered, &ConflictError{
					ExternalGroupID: externalID,
					ExistingGroupID: mapping.GroupID,
					ExistingName:    existingName,
					IncomingName:    group.Name,
				}
			}
			canonicalID = mapping.GroupID
		} else if current, ok := byName[group.Name]; ok {
			canonicalID = current.ID
		} else if current, ok := byID[externalID]; ok {
			if current.Name != group.Name {
				return payload, remapped, discovered, &ConflictError{
					ExternalGroupID: externalID,
					ExistingGroupID: current.ID,
					ExistingName:    current.Name,
					IncomingName:    group.Name,
				}
			}
			canonicalID = current.ID
		} else if current, ok := byID[originalID]; ok && current.Name != group.Name {
			return payload, remapped, discovered, &ConflictError{
				ExternalGroupID: externalID,
				ExistingGroupID: current.ID,
				ExistingName:    current.Name,
				IncomingName:    group.Name,
			}
		}
		if canonicalID != originalID {
			remapped++
			group.ID = canonicalID
		}
		discovered[externalID] = domain.GroupSourceIdentityMapping{
			ExternalGroupID: externalID,
			GroupID:         canonicalID,
			ExpectedName:    group.Name,
		}
		for lessonIndex := range group.Lessons {
			group.Lessons[lessonIndex].GroupID = canonicalID
		}
	}
	return payload, remapped, discovered, nil
}
