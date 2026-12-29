package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/SchedulerTeam/Scheduler/internal/bootstrap/parserruntime"
	"github.com/SchedulerTeam/Scheduler/internal/config"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/database"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.InitWorkerConfig()
	if err != nil {
		logger.Error("config init failed", "err", err)
		os.Exit(1)
	}
	db, err := database.NewDatabase(cfg)
	if err != nil {
		logger.Error("database connect failed", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	if err = database.VerifyMigrations(ctx, db.DB); err != nil {
		logger.Error("database schema verification failed", "err", err)
		os.Exit(1)
	}
	if err = postgres.NewParserSnapshotRepository(db.DB).EnsureNoPendingPublicationReconciliations(ctx); err != nil {
		logger.Error("publication reconciliation verification failed", "err", err)
		os.Exit(1)
	}

	parserService := parserruntime.New(db.DB)

	sources := os.Args[1:]
	if len(sources) == 0 {
		sources = []string{"isuct-main", "ispu-main"}
	}
	totalLessons := 0
	for _, sourceID := range sources {
		lessons, runErr := parserService.RunDataSource(ctx, sourceID)
		if runErr != nil {
			logger.Error("schedule synchronization failed", "source", sourceID, "err", runErr)
			os.Exit(1)
		}
		totalLessons += lessons
		logger.Info("data source synchronization completed", "source", sourceID, "lessons", lessons)
	}
	logger.Info("schedule synchronization completed", "sources", len(sources), "lessons", totalLessons)
}
