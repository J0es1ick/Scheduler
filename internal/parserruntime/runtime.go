package parserruntime

import (
	"github.com/SchedulerTeam/Scheduler/integrations/ivgpu"
	"github.com/SchedulerTeam/Scheduler/internal/declarative"
	"github.com/SchedulerTeam/Scheduler/internal/managedparser"
	"github.com/SchedulerTeam/Scheduler/internal/repository"
	operationsrepo "github.com/SchedulerTeam/Scheduler/internal/repository/operations"
	"github.com/SchedulerTeam/Scheduler/internal/scraper/ispu"
	"github.com/SchedulerTeam/Scheduler/internal/scraper/isuct"
	"github.com/SchedulerTeam/Scheduler/internal/service"
	"github.com/jmoiron/sqlx"
)

func New(db *sqlx.DB) *service.ParserService {
	groupRepo := repository.NewGroupRepository(db)
	scheduleService := service.NewScheduleService(
		repository.NewLessonRepository(db),
		repository.NewSemesterRepository(db),
		groupRepo,
	)
	parserService := service.NewParserService(
		repository.NewDataSourceRepository(db),
		operationsrepo.NewParseLogRepository(db),
		groupRepo,
		scheduleService,
		repository.NewParserSnapshotRepository(db),
		repository.NewNotificationRepository(db),
		operationsrepo.NewParserDiagnosticRepository(db),
	)
	parserService.RegisterAdapter(isuct.UniversityID, isuct.New(""))
	parserService.RegisterAdapter(ispu.UniversityID, ispu.New(""))
	parserService.RegisterAdapterFactory("managed:"+ivgpu.ParserID, managedparser.Factory(ivgpu.New))
	parserService.RegisterAdapterFactory(declarative.AdapterType, declarative.AdapterFactory)
	return parserService
}
