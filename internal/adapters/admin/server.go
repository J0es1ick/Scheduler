package admin

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/maxbot"
	"github.com/SchedulerTeam/Scheduler/internal/adminui"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/ingestion"
	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/adminstore"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/aistore"
	managed "github.com/SchedulerTeam/Scheduler/parser/v1"
)

const (
	requestIDHeader       = "X-Request-ID"
	internalAdminIDHeader = "X-Scheduler-Admin-ID"
)

type ServerOptions struct {
	Assistant         dialogue.Parser
	MaxBot            *maxbot.Bot
	BotUsername       string
	ServiceLogs       serviceLogReader
	MetricsToken      string
	TrustedProxyCIDRs string
	ConnectorHandler  http.Handler
	ManagedParsers    []managed.Manifest
	WorkerReadiness   interface{ Checks() map[string]bool }
}

type Server struct {
	ai               *assistant.Engine
	maxBot           *maxbot.Bot
	botUsername      string
	personalAuth     *AuthManager
	personalSchedule *scheduling.ScheduleService
	serviceLogs      serviceLogReader
	store            *adminstore.Store
	auth             *AuthManager
	parser           *ingestion.ParserService
	logins           *loginGuard
	globalLogins     *loginGuard
	metricsToken     string
	trustedProxies   []*net.IPNet
	managedParsers   map[string]managed.Manifest
	workerReadiness  interface{ Checks() map[string]bool }

	runningMu     sync.RWMutex
	running       map[string]bool
	backgroundCtx context.Context
	backgroundWG  sync.WaitGroup
	handler       http.Handler
}

func NewServer(store *adminstore.Store, auth *AuthManager, parser *ingestion.ParserService, options ...ServerOptions) (*Server, error) {
	var opts ServerOptions
	if len(options) > 0 {
		opts = options[0]
	}
	trustedProxies, err := parseTrustedProxies(opts.TrustedProxyCIDRs)
	if err != nil {
		return nil, err
	}
	catalog := make(map[string]managed.Manifest, len(opts.ManagedParsers))
	for _, item := range opts.ManagedParsers {
		item = managed.NormalizeManifest(item)
		if err := managed.ValidateManifest(item); err != nil {
			return nil, fmt.Errorf("managed parser catalog %q: %w", item.ParserID, err)
		}
		if _, exists := catalog[item.ParserID]; exists {
			return nil, fmt.Errorf("managed parser %q is registered twice", item.ParserID)
		}
		catalog[item.ParserID] = item
	}
	server := &Server{
		botUsername:     strings.TrimPrefix(strings.TrimSpace(opts.BotUsername), "@"),
		maxBot:          opts.MaxBot,
		serviceLogs:     opts.ServiceLogs,
		store:           store,
		auth:            auth,
		parser:          parser,
		logins:          newLoginGuard(),
		globalLogins:    newLoginGuard(50),
		metricsToken:    strings.TrimSpace(opts.MetricsToken),
		trustedProxies:  trustedProxies,
		managedParsers:  catalog,
		workerReadiness: opts.WorkerReadiness,
		running:         make(map[string]bool),
		backgroundCtx:   context.Background(),
	}
	assets, err := adminui.Files()
	if err != nil {
		return nil, fmt.Errorf("admin UI assets: %w", err)
	}
	index, err := adminui.Index()
	if err != nil {
		return nil, fmt.Errorf("admin UI index: %w", err)
	}

	mux := http.NewServeMux()
	if opts.MaxBot != nil {
		mux.Handle("POST "+maxbot.WebhookPath, opts.MaxBot)
	}
	if store != nil && store.DB() != nil {
		server.personalAuth = NewAuthManager(auth.botToken, "", false, auth.cookieSecure)
		server.personalAuth.sessionCookie = "scheduler_personal_session"
		server.personalAuth.UseSessionStore(store.PersonalSessions())
		server.personalSchedule = postgres.NewScheduleService(store.DB(), messenger.Scope{})
		server.ai = &assistant.Engine{Store: aistore.New(store.DB()), Parser: opts.Assistant}
		server.registerPersonalRoutes(mux)
		server.registerAIRoutes(mux)
	}
	mux.HandleFunc("GET /api/health", server.handleHealth)
	mux.HandleFunc("GET /api/ready", server.handleReady)
	mux.HandleFunc("GET /metrics", server.handleMetrics)
	mux.HandleFunc("GET /api/auth/config", server.handleAuthConfig)
	mux.HandleFunc("POST /api/auth/access-key", server.handleAccessKeyLogin)
	mux.HandleFunc("POST /api/auth/telegram", server.handleTelegramLogin)
	if opts.ConnectorHandler != nil {
		mux.Handle("/api/v1/connector-spec", opts.ConnectorHandler)
		mux.Handle("/api/v1/connectors/", opts.ConnectorHandler)
	}
	server.protected(mux, "GET /api/auth/me", server.handleMe)
	server.protected(mux, "POST /api/auth/logout", server.handleLogout)
	server.protected(mux, "POST /api/editor/preview", server.handleEditorPreview)
	server.protected(mux, "GET /api/editor/calendar", server.handleEditorCalendar)
	server.protected(mux, "POST /api/client-errors", server.handleClientError)
	server.protected(mux, "GET /api/dashboard", server.handleDashboard)
	server.protected(mux, "GET /api/sources", server.handleSources)
	server.protected(mux, "PATCH /api/sources/{id}", server.handleUpdateSource)
	server.protected(mux, "DELETE /api/sources/{id}", server.handleDeleteSource)
	server.protected(mux, "POST /api/sources/{id}/restore", server.handleRestoreSource)
	server.protected(mux, "POST /api/sources/{id}/sync", server.handleSyncSource)
	server.protected(mux, "POST /api/sources/{id}/rollback", server.handleRollbackSource)
	server.protected(
		mux,
		"POST /api/sources/{id}/group-identity-conflicts/{conflict}/resolve",
		server.handleResolveGroupIdentityConflict,
	)
	server.protected(mux, "GET /api/connectors", server.handleConnectors)
	server.protected(mux, "GET /api/connectors/catalog", server.handleConnectorCatalog)
	server.protected(mux, "POST /api/connectors", server.handleCreateConnector)
	server.protected(mux, "PATCH /api/connectors/{id}", server.handleUpdateConnector)
	server.protected(mux, "POST /api/connectors/{id}/rotate-key", server.handleRotateConnectorKey)
	server.protected(mux, "GET /api/connectors/{id}/runs", server.handleConnectorRuns)
	server.protected(mux, "GET /api/connectors/{id}/activation", server.handleConnectorActivationPreview)
	server.protected(mux, "GET /api/parser-snapshots", server.handleParserSnapshots)
	server.protected(mux, "GET /api/parser-snapshots/{id}/preview", server.handleParserSnapshotPreview)
	server.protected(mux, "GET /api/parser-snapshots/{id}/schedule", server.handleParserSnapshotSchedule)
	server.protected(mux, "POST /api/parser-snapshots/{id}/publish", server.handlePublishSnapshot)
	server.protected(mux, "POST /api/parser-snapshots/{id}/reject", server.handleRejectSnapshot)
	server.protected(mux, "GET /api/operations", server.handleOperations)
	server.protected(mux, "GET /api/logs", server.handleLogs)
	server.protected(mux, "GET /api/service-logs", server.handleServiceLogs)
	server.protected(mux, "GET /api/universities", server.handleUniversities)
	server.protected(mux, "GET /api/groups", server.handleGroups)
	server.protected(mux, "PATCH /api/groups/{id}", server.handleUpdateGroup)
	server.protected(mux, "DELETE /api/groups/{id}", server.handleDeleteGroup)
	server.protected(mux, "GET /api/lessons", server.handleLessons)
	server.protected(mux, "GET /api/editor/schedule", server.handleEditorSchedule)
	server.protected(mux, "POST /api/editor/lessons", server.handleCreateEditorLesson)
	server.protected(mux, "PUT /api/editor/lessons/{id}", server.handleUpdateEditorLesson)
	server.protected(mux, "DELETE /api/editor/lessons/{id}", server.handleDeleteEditorLesson)
	server.protected(mux, "POST /api/editor/lessons/{id}/restore", server.handleRestoreEditorLesson)
	server.protected(mux, "GET /api/support-requests", server.handleSupportRequests)
	server.protected(mux, "PATCH /api/support-requests/{id}", server.handleResolveSupportRequest)
	server.protected(mux, "DELETE /api/support-requests/{id}", server.handleDeleteSupportRequest)
	server.protected(mux, "GET /api/users", server.handleUsers)
	server.protected(mux, "PATCH /api/users/{id}", server.handleUpdateUser)
	server.protected(mux, "PATCH /api/users/{id}/restrictions", server.handleUserRestrictions)
	server.protected(mux, "GET /api/audit", server.handleAudit)
	server.protected(mux, "GET /api/broadcasts", server.handleBroadcastList)
	server.protected(mux, "GET /api/messengers", server.handleMessengers)
	server.protected(mux, "PUT /api/messengers/{channel}", server.handleSaveMessenger)
	server.protected(mux, "POST /api/messengers/max/webhook", server.handleMaxWebhook)
	server.protected(mux, "POST /api/broadcasts", server.handleBroadcastCreate)
	server.protected(mux, "POST /api/broadcasts/audience", server.handleBroadcastAudience)
	server.protected(mux, "GET /api/broadcasts/{id}", server.handleBroadcastGet)
	server.protected(mux, "PUT /api/broadcasts/{id}", server.handleBroadcastSave)
	server.protected(mux, "DELETE /api/broadcasts/{id}", server.handleBroadcastDelete)
	server.protected(mux, "POST /api/broadcasts/{id}/preview", server.handleBroadcastPreview)
	server.protected(mux, "POST /api/broadcasts/{id}/send", server.handleBroadcastSend)
	server.protected(mux, "POST /api/broadcasts/{id}/stop", server.handleBroadcastStop)
	server.protected(mux, "POST /api/broadcasts/{id}/attachments", server.handleBroadcastUpload)
	server.protected(mux, "GET /api/broadcasts/{id}/attachments/{attachment}", server.handleBroadcastAttachment)
	server.protected(mux, "DELETE /api/broadcasts/{id}/attachments/{attachment}", server.handleBroadcastAttachmentDelete)
	mux.Handle("/", spaHandler(assets, index))

	server.handler = server.requestContext(server.requestLog(server.recoverPanic(server.securityHeaders(mux))))
	return server, nil
}

func (s *Server) UseBackgroundContext(ctx context.Context) {
	if ctx != nil {
		s.backgroundCtx = ctx
	}
}

func (s *Server) WaitBackground(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		s.backgroundWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) Handler() http.Handler { return s.handler }
