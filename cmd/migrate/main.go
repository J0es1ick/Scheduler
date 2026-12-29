package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/SchedulerTeam/Scheduler/internal/buildinfo"
	"github.com/SchedulerTeam/Scheduler/internal/config"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/database"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	logger.Info("starting scheduler migrator", "build", buildinfo.Values())

	cfg, err := config.InitSiteConfig()
	if err != nil {
		logger.Error("migrator config init failed", "err", err)
		os.Exit(1)
	}
	db, err := database.NewDatabase(cfg)
	if err != nil {
		logger.Error("migrator database connect failed", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(rootCtx, 45*time.Minute)
	defer cancel()
	if err = database.ApplyMigrations(ctx, db.DB); err != nil {
		logger.Error("database migrations failed", "err", err)
		os.Exit(1)
	}
	if os.Getenv("DATABASE_APPLY_RUNTIME_GRANTS") == "true" {
		if err = database.ApplyRuntimeGrants(
			ctx,
			db.DB,
			os.Getenv("DATABASE_BOT_USER"),
			os.Getenv("DATABASE_ADMIN_USER"),
			os.Getenv("DATABASE_PARSER_USER"),
			os.Getenv("DATABASE_PRIVACY_USER"),
			os.Getenv("DATABASE_AI_USER"),
		); err != nil {
			logger.Error("runtime database permissions failed", "err", err)
			os.Exit(1)
		}
	}
	reconciled, err := postgres.NewParserSnapshotRepository(db.DB).ReconcilePendingPublications(ctx)
	if err != nil {
		logger.Error("publication reconciliation failed", "err", err)
		os.Exit(1)
	}
	logger.Info("scheduler migrations and reconciliation completed", "restored_universities", reconciled)
}
