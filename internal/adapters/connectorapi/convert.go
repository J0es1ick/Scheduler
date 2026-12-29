package connectorapi

import (
	connector "github.com/SchedulerTeam/Scheduler/connector/v1"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/snapshotconvert"
)

func convertSnapshot(sourceID, universityID string, input connector.Snapshot) (domain.ScheduleSnapshot, error) {
	return snapshotconvert.Convert(sourceID, universityID, input)
}
