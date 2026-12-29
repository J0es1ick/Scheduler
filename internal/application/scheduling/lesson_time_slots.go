package scheduling

import (
	"context"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (s *ScheduleService) GetTimeSlots(ctx context.Context, universityID string, from, to time.Time) ([]domain.LessonTimeSlot, error) {
	if ok, err := s.scope.Allows(ctx, universityID); err != nil || !ok {
		return nil, err
	}
	return s.lessonRepo.GetTimeSlots(ctx, universityID, from, to)
}
