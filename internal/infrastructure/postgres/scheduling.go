package postgres

import (
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
)

func NewScheduleService(db *sqlx.DB, scope messenger.Scope) *scheduling.ScheduleService {
	return scheduling.NewScheduleService(
		scope,
		NewLessonRepository(db),
		NewSemesterRepository(db),
		NewGroupRepository(db),
		NewPersonalScheduleRepository(db),
	)
}
