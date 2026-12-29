package scheduletext

import (
	"sort"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func OrderedDays(data map[time.Time][]domain.Lesson) []dto.DaySchedule {
	var result []dto.DaySchedule

	for date, lessons := range data {
		if len(lessons) == 0 {
			continue
		}

		result = append(result, dto.DaySchedule{
			Date:    date,
			Lessons: lessons,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Date.Before(result[j].Date)
	})

	return result
}
