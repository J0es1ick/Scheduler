package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	tgbotapi "gopkg.in/telebot.v3"

	botpkg "github.com/SchedulerTeam/Scheduler/internal/adapters/telegram"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/state"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/telegramlimit"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/worker"
	"github.com/SchedulerTeam/Scheduler/internal/buildinfo"
	"github.com/SchedulerTeam/Scheduler/internal/config"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/database"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/logging"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/delivery"
	operationsrepo "github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/operations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	slog.Info("starting scheduler bot", "build", buildinfo.Values())

	cfg, err := config.InitConfig()
	if err != nil {
		slog.Error("config init failed", "err", err)
		os.Exit(1)
	}
	slog.SetDefault(logging.NewJSONLogger(
		os.Stdout,
		slog.LevelInfo,
		cfg.BotToken,
		cfg.Database.Password,
		cfg.Admin.AccessToken,
		cfg.Admin.MetricsToken,
	))
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := database.NewDatabase(cfg)
	if err != nil {
		slog.Error("database connect failed", "err", err)
		os.Exit(1)
	}
	verifyCtx, verifyCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := database.VerifyMigrations(verifyCtx, db.DB); err != nil {
		verifyCancel()
		slog.Error("database schema verification failed", "err", err)
		os.Exit(1)
	}
	verifyCancel()
	defer func() {
		if err := db.Close(); err != nil {
			slog.Error("db close failed", "err", err)
		}
	}()

	telegramLimiter := telegramlimit.New(
		telegramlimit.DefaultGlobalInterval,
		telegramlimit.DefaultRecipientInterval,
	)
	stateManager := state.NewManagerWithTTL(time.Duration(cfg.BotStateTTLMinutes) * time.Minute)
	app := newTelegramRuntime(db.DB, cfg, stateManager, telegramLimiter)
	telegramHTTPClient := newTelegramHTTPClient(telegramLimiter)
	bot, err := tgbotapi.NewBot(tgbotapi.Settings{
		URL:     cfg.BotTelegramAPIURL,
		Token:   cfg.BotToken,
		OnError: telegramErrorHandler(telegramLimiter, botpkg.EnforceUserRestrictions(ctx, app.users, stateManager)),
		Client:  telegramHTTPClient,
	})
	if err != nil {
		slog.Error("telegram bot init failed", "err", err)
		os.Exit(1)
	}
	botUsername, err := botpkg.ConfigureIdentity(bot, cfg.BotUsername, cfg.BotPublicURL)
	if err != nil {
		slog.Error("telegram bot identity configuration failed", "err", err)
		os.Exit(1)
	}
	slog.Info("telegram bot identity configured", "username", botUsername)

	reminderRepo := delivery.NewReminderRepository(db.DB)
	workerStatusRepo := operationsrepo.NewWorkerStatusRepository(db.DB)
	notificationRepo := delivery.NewNotificationRepository(db.DB)
	stateCleanupDone := stateManager.StartCleanup(ctx, time.Minute)
	handlerTracker := botpkg.NewHandlerTracker()
	bot.Use(
		botpkg.RecoverPanics(),
		requireTelegram(ctx, app.scope),
		botpkg.EnforceUserRestrictions(ctx, app.users, stateManager),
		handlerTracker.Middleware(),
		botpkg.SerializeBySender(cfg.BotMaxPendingPerSender),
		botpkg.LimitConcurrent(cfg.BotMaxConcurrentHandlers),
		botpkg.EnforceUserRestrictions(ctx, app.users, stateManager),
		botpkg.CommandStatePolicy(stateManager, "language"),
		botpkg.LimitOutboundByRecipient(ctx, telegramLimiter, app.users),
	)
	commandsReady := botpkg.Register(ctx, bot, app.handler)

	workerMonitor := worker.NewMonitor()
	workerMonitor.Register(worker.DailyWorkerName, 2*time.Minute)
	workerMonitor.Register(worker.ReminderWorkerName, 2*time.Minute)
	workerMonitor.Register(worker.NotificationWorkerName, 2*time.Minute)
	health := botpkg.NewHealth(db.DB, workerMonitor)
	healthListener, err := net.Listen("tcp", ":"+cfg.BotHealthPort)
	if err != nil {
		slog.Error("bot health listener failed", "port", cfg.BotHealthPort, "err", err)
		os.Exit(1)
	}
	healthServer := &http.Server{
		Handler:           health.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	healthErrors := make(chan error, 1)
	go func() {
		slog.Info("bot health server started", "port", cfg.BotHealthPort)
		if serveErr := healthServer.Serve(healthListener); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			healthErrors <- serveErr
		}
	}()
	go func() {
		select {
		case <-commandsReady:
			health.SetCommandsConfigured(true)
		case <-ctx.Done():
		}
	}()

	dailyDone := worker.NewDailyWorker(delivery.NewDailyRepository(db.DB), workerStatusRepo).Start(ctx, workerMonitor)
	reminderWorker := worker.NewReminderWorker(
		reminderRepo,
		workerStatusRepo,
		app.schedule,
		30*time.Second,
	)
	reminderDone := reminderWorker.Start(ctx, workerMonitor)
	notificationWorker := worker.NewNotificationWorker(notificationRepo, bot,
		time.Duration(cfg.NotificationPollSeconds)*time.Second,
		worker.NotificationOptions{
			DailySchedule:   app.handler.PrepareDailySchedule,
			DescribeChanges: app.schedule.DescribeNotifications,
			Schedule:        app.schedule,
			BatchSize:       cfg.NotificationBatchSize,
			MaxBatches:      cfg.NotificationMaxBatches,
			Limiter:         telegramLimiter,
		})
	notificationDone := notificationWorker.Start(ctx, workerMonitor)
	go keepAdminMenusConfigured(ctx, bot, app.users, cfg.Admin.PublicURL, telegramLimiter, app.scope)

	health.SetPolling(true)
	go func() {
		slog.Info("bot started")
		bot.Start()
		health.SetPolling(false)
		if ctx.Err() == nil {
			slog.Error("Telegram polling stopped unexpectedly")
			cancel()
		}
	}()

	select {
	case <-ctx.Done():
	case healthErr := <-healthErrors:
		slog.Error("bot health server stopped unexpectedly", "err", healthErr)
		cancel()
	}
	slog.Info("shutdown signal received, stopping...")
	health.SetPolling(false)
	handlerTracker.StopAccepting()
	bot.Stop()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := handlerTracker.Wait(shutdownCtx); err != nil {
		slog.Warn("Telegram handlers did not stop before deadline", "err", err)
	}
	if err := waitForBackgroundTasks(shutdownCtx, reminderDone, notificationDone, dailyDone, stateCleanupDone); err != nil {
		slog.Warn("background tasks did not stop before deadline", "err", err)
	}
	if err := healthServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("bot health server shutdown failed", "err", err)
	}
	slog.Info("bot stopped")
}

func waitForBackgroundTasks(ctx context.Context, tasks ...<-chan struct{}) error {
	for _, done := range tasks {
		if done == nil {
			continue
		}
		select {
		case <-done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}
