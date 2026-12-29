package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/SchedulerTeam/Scheduler/integrations/ivgpu"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/admin"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/connectorapi"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/maxbot"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/worker"
	"github.com/SchedulerTeam/Scheduler/internal/bootstrap/parserruntime"
	"github.com/SchedulerTeam/Scheduler/internal/buildinfo"
	"github.com/SchedulerTeam/Scheduler/internal/config"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/database"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/logging"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/adminstore"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/aistore"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/connectors"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/maxstore"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/servicelogs"
	managed "github.com/SchedulerTeam/Scheduler/parser/v1"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)
	logger.Info("starting scheduler admin", "build", buildinfo.Values())

	cfg, err := config.InitAdminConfig()
	if err != nil {
		logger.Error("admin config init failed", "err", err)
		os.Exit(1)
	}
	logger = logging.NewJSONLogger(
		os.Stdout,
		slog.LevelInfo,
		cfg.BotToken,
		cfg.MaxBotToken, cfg.MaxWebhookSecret,
		cfg.Database.Password,
		cfg.Admin.AccessToken,
		cfg.Admin.MetricsToken,
	)
	slog.SetDefault(logger)
	db, err := database.NewDatabase(cfg)
	if err != nil {
		logger.Error("admin database connect failed", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err = database.VerifyMigrations(ctx, db.DB); err != nil {
		cancel()
		logger.Error("admin database schema verification failed", "err", err)
		os.Exit(1)
	}
	cancel()

	snapshotRepo := postgres.NewParserSnapshotRepository(db.DB)
	reconciliationCtx, reconciliationCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err = snapshotRepo.EnsureNoPendingPublicationReconciliations(reconciliationCtx); err != nil {
		reconciliationCancel()
		logger.Error("publication reconciliation verification failed", "err", err)
		os.Exit(1)
	}
	reconciliationCancel()
	parserService := parserruntime.New(db.DB)
	connectorRepository := connectors.NewConnectorRepository(db.DB)
	connectorService := connectorapi.NewService(connectorRepository, parserService)
	connectorServer := connectorapi.NewServer(connectorRepository)

	store := adminstore.NewStore(db.DB)
	cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = store.PurgeAccessKeySessions(cleanupCtx)
	cleanupCancel()
	if err != nil {
		logger.Error("admin access-key session cleanup failed", "err", err)
		os.Exit(1)
	}
	auth := admin.NewAuthManager(
		cfg.BotToken,
		cfg.Admin.AccessToken,
		cfg.Admin.AccessKeyLoginEnabled,
		cfg.Admin.CookieSecure,
	)
	auth.UseSessionStore(store)
	workerMonitor := worker.NewMonitor()
	workerMonitor.Register(worker.ConnectorWorkerName, 35*time.Minute)
	maxBot := maxbot.New(maxstore.New(db.DB), aistore.New(db.DB), cfg.MaxBotToken, cfg.MaxWebhookSecret, cfg.Admin.PublicURL)
	model := assistant.Connect(cfg.AssistantPort, cfg.AssistantSocket)
	if maxBot != nil {
		maxBot.Assistant = model
	}
	if maxBot != nil && cfg.MaxCACertPEM != "" {
		if err := maxBot.AddTrustedCA(cfg.MaxCACertPEM); err != nil {
			logger.Error("MAX custom certificate unavailable", "err", err)
			maxBot = nil
		}
	}
	adminServer, err := admin.NewServer(store, auth, parserService, admin.ServerOptions{
		Assistant:         model,
		MaxBot:            maxBot,
		BotUsername:       cfg.BotUsername,
		ServiceLogs:       servicelogs.NewClient(cfg.Admin.LogSocket),
		MetricsToken:      cfg.Admin.MetricsToken,
		TrustedProxyCIDRs: cfg.Admin.TrustedProxyCIDRs,
		ConnectorHandler:  connectorServer.Handler(),
		ManagedParsers:    []managed.Manifest{ivgpu.Manifest()},
		WorkerReadiness:   workerMonitor,
	})
	if err != nil {
		logger.Error("admin server init failed", "err", err)
		os.Exit(1)
	}
	if !auth.AccessKeyEnabled() {
		logger.Info("standalone access-key login is disabled")
	}

	httpServer := &http.Server{
		Addr:              ":" + cfg.Admin.Port,
		Handler:           adminServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	adminServer.UseBackgroundContext(rootCtx)
	maxDone := make(chan struct{})
	go func() {
		defer close(maxDone)
		if maxBot != nil {
			maxBot.Run(rootCtx)
		}
	}()
	connectorDone := worker.NewConnectorWorker(connectorService, 2*time.Second).Start(rootCtx, workerMonitor)
	retentionDone := startAdminRetention(rootCtx, store)
	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("admin server started", "address", httpServer.Addr, "public_url", cfg.Admin.PublicURL)
		serverErrors <- httpServer.ListenAndServe()
	}()

	select {
	case <-rootCtx.Done():
		logger.Info("admin shutdown signal received")
	case err = <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("admin server failed", "err", err)
			os.Exit(1)
		}
	}
	stop()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err = httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("admin graceful shutdown failed", "err", err)
	}
	if err = adminServer.WaitBackground(shutdownCtx); err != nil {
		logger.Warn("admin background work did not stop before deadline", "err", err)
	}
	select {
	case <-connectorDone:
	case <-shutdownCtx.Done():
		logger.Warn("connector worker did not stop before deadline", "err", shutdownCtx.Err())
	}
	select {
	case <-maxDone:
	case <-shutdownCtx.Done():
		logger.Warn("MAX worker did not stop before deadline")
	}
	select {
	case <-retentionDone:
	case <-shutdownCtx.Done():
		logger.Warn("admin retention did not stop before deadline", "err", shutdownCtx.Err())
	}
}

func startAdminRetention(ctx context.Context, store *adminstore.Store) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			retentionCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
			_, err := store.RunRetention(retentionCtx)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.Error("admin retention failed", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return done
}
