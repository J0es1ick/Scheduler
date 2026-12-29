package parserruntime

import (
	"github.com/jmoiron/sqlx"

	"github.com/SchedulerTeam/Scheduler/integrations/ivgpu"
	"github.com/SchedulerTeam/Scheduler/internal/application/ingestion"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/declarative"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/managedparser"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/delivery"
	operationsrepo "github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/operations"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/scraper/ispu"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/scraper/isuct"
)

func New(db *sqlx.DB) *ingestion.ParserService {
	groupRepo := postgres.NewGroupRepository(db)
	parserService := ingestion.NewParserService(
		postgres.NewDataSourceRepository(db),
		operationsrepo.NewParseLogRepository(db),
		groupRepo,
		postgres.NewParserSnapshotRepository(db),
		delivery.NewNotificationRepository(db),
		operationsrepo.NewParserDiagnosticRepository(db),
	)
	parserService.RegisterAdapter(isuct.UniversityID, isuct.New(""))
	parserService.RegisterAdapter(ispu.UniversityID, ispu.New(""))
	parserService.RegisterAdapterFactory("managed:"+ivgpu.ParserID, managedparser.Factory(ivgpu.New))
	parserService.RegisterAdapterFactory(declarative.AdapterType, declarative.AdapterFactory)
	return parserService
}
