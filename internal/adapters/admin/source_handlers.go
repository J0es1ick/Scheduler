package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/adminstore"
	"github.com/SchedulerTeam/Scheduler/internal/infrastructure/postgres/connectors"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	dashboard, err := s.store.Dashboard(r.Context())
	if err != nil {
		slog.Error("admin dashboard failed", "err", err)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось загрузить обзор")
		return
	}
	s.enrichRunning(dashboard.Sources)
	writeJSON(w, http.StatusOK, dashboard)
}

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	sources, err := s.store.Sources(r.Context(), true)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Не удалось загрузить источники")
		return
	}
	s.enrichRunning(sources)
	writeJSON(w, http.StatusOK, map[string]any{"items": sources})
}

func (s *Server) handleRestoreSource(w http.ResponseWriter, r *http.Request) {
	sourceID := strings.TrimSpace(r.PathValue("id"))
	if sourceID == "" {
		writeAPIError(w, http.StatusBadRequest, "Источник не указан")
		return
	}
	lifecycle, err := s.store.RestoreSource(r.Context(), sourceID)
	if err != nil {
		switch {
		case errors.Is(err, backoffice.ErrNotFound):
			writeAPIError(w, http.StatusNotFound, "Архивный источник не найден")
		case errors.Is(err, adminstore.ErrSourceBusy):
			writeAPIError(w, http.StatusConflict, "Источник сейчас обновляется")
		case errors.Is(err, connectors.ErrActiveSourceConflict):
			writeAPIError(w, http.StatusConflict, "У этого вуза уже есть активный источник. Сначала приостановите его")
		default:
			slog.Error("admin restore source failed", "source", sourceID, "err", err)
			writeAPIError(w, http.StatusInternalServerError, "Не удалось восстановить источник")
		}
		return
	}
	identity := identityFromContext(r.Context())
	s.writeAudit(r.Context(), identity, "restore_source", "data_source", sourceID,
		map[string]any{"lifecycle_status": lifecycle, "enabled": false}, s.requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": "restored", "lifecycle_status": lifecycle})
}

func (s *Server) handleOperations(w http.ResponseWriter, r *http.Request) {
	operations, err := s.store.OperationalHealth(r.Context())
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Не удалось проверить состояние сервиса")
		return
	}
	writeJSON(w, http.StatusOK, operations)
}

func (s *Server) handleUpdateSource(w http.ResponseWriter, r *http.Request) {
	sourceID := r.PathValue("id")
	var request struct {
		UpdateInterval *int  `json:"update_interval"`
		IsEnabled      *bool `json:"is_enabled"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "Некорректный запрос")
		return
	}
	if request.UpdateInterval == nil && request.IsEnabled == nil {
		writeAPIError(w, http.StatusBadRequest, "Не указаны настройки источника")
		return
	}
	if request.UpdateInterval != nil && (*request.UpdateInterval < 300 || *request.UpdateInterval > 604800) {
		writeAPIError(w, http.StatusBadRequest, "Интервал должен быть от 5 минут до 7 дней")
		return
	}
	if err := s.store.UpdateSourceSettings(
		r.Context(), sourceID, request.UpdateInterval, request.IsEnabled,
	); err != nil {
		if errors.Is(err, backoffice.ErrNotFound) {
			writeAPIError(w, http.StatusNotFound, "Источник не найден")
			return
		}
		if errors.Is(err, adminstore.ErrSourceLifecycle) {
			writeAPIError(w, http.StatusConflict, "Сначала переведите источник в активное состояние")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "Не удалось изменить интервал")
		return
	}
	identity := identityFromContext(r.Context())
	details := map[string]any{}
	action := "update_interval"
	if request.UpdateInterval != nil {
		details["update_interval"] = *request.UpdateInterval
	}
	if request.IsEnabled != nil {
		details["is_enabled"] = *request.IsEnabled
		if *request.IsEnabled {
			action = "enable_source"
		} else {
			action = "disable_source"
		}
	}
	s.writeAudit(r.Context(), identity, action, "data_source", sourceID, details, s.requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

func (s *Server) handleDeleteSource(w http.ResponseWriter, r *http.Request) {
	sourceID := strings.TrimSpace(r.PathValue("id"))
	if sourceID == "" {
		writeAPIError(w, http.StatusBadRequest, "Источник не указан")
		return
	}
	if err := s.store.DeleteSource(r.Context(), sourceID); err != nil {
		switch {
		case errors.Is(err, backoffice.ErrNotFound):
			writeAPIError(w, http.StatusNotFound, "Источник не найден")
		case errors.Is(err, adminstore.ErrSourceBusy):
			writeAPIError(w, http.StatusConflict, "Источник сейчас обновляется")
		default:
			slog.Error("admin delete source failed", "source", sourceID, "err", err)
			writeAPIError(w, http.StatusInternalServerError, "Не удалось удалить источник")
		}
		return
	}
	identity := identityFromContext(r.Context())
	s.writeAudit(r.Context(), identity, "delete_source", "data_source", sourceID,
		map[string]any{"published_schedule_preserved": true}, s.requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func (s *Server) handleSyncSource(w http.ResponseWriter, r *http.Request) {
	sourceID := r.PathValue("id")
	if sourceID == "" {
		writeAPIError(w, http.StatusBadRequest, "Источник не указан")
		return
	}
	_, err := s.store.SourceEnabled(r.Context(), sourceID)
	if errors.Is(err, backoffice.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "Источник не найден")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Не удалось проверить источник")
		return
	}
	if !s.beginSync(sourceID) {
		writeAPIError(w, http.StatusConflict, "Этот источник уже обновляется")
		return
	}
	identity := identityFromContext(r.Context())
	ipAddress := s.requestIP(r)
	s.writeAudit(r.Context(), identity, "sync_requested", "data_source", sourceID, map[string]any{}, ipAddress)
	s.backgroundWG.Add(1)
	go func() {
		defer s.backgroundWG.Done()
		defer s.finishSync(sourceID)
		ctx, cancel := context.WithTimeout(s.backgroundCtx, 30*time.Minute)
		defer cancel()
		records, err := s.parser.RunDataSourceManual(ctx, sourceID)
		details := map[string]any{"records": records}
		action := "sync_completed"
		if err != nil {
			action = "sync_failed"
			details["error"] = err.Error()
			slog.Error("admin manual sync failed", "source", sourceID, "err", err)
		} else {
			slog.Info("admin manual sync complete", "source", sourceID, "records", records)
		}
		auditCtx, auditCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer auditCancel()
		s.writeAudit(auditCtx, identity, action, "data_source", sourceID, details, ipAddress)
	}()
	writeJSON(w, http.StatusAccepted, map[string]any{"status": "started", "source_id": sourceID})
}

func (s *Server) beginSync(sourceID string) bool {
	s.runningMu.Lock()
	defer s.runningMu.Unlock()
	if s.running[sourceID] {
		return false
	}
	s.running[sourceID] = true
	return true
}

func (s *Server) finishSync(sourceID string) {
	s.runningMu.Lock()
	delete(s.running, sourceID)
	s.runningMu.Unlock()
}

func (s *Server) enrichRunning(sources []backoffice.SourceView) {
	s.runningMu.RLock()
	defer s.runningMu.RUnlock()
	for i := range sources {
		if s.running[sources[i].ID] {
			sources[i].Running = true
			sources[i].Health = "running"
		}
	}
}
