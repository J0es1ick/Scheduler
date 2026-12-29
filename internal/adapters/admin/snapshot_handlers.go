package admin

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/application/ingestion"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (s *Server) handleParserSnapshots(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ParserSnapshots(
		r.Context(),
		strings.TrimSpace(r.URL.Query().Get("source")),
		strings.TrimSpace(r.URL.Query().Get("status")),
		queryInt(r, "limit", 50),
	)
	if err != nil {
		slog.Error("admin list parser snapshots failed", "err", err)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось загрузить снимки")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleParserSnapshotPreview(w http.ResponseWriter, r *http.Request) {
	preview, err := s.store.ParserSnapshotPreview(r.Context(), r.PathValue("id"))
	if errors.Is(err, backoffice.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "Снимок не найден")
		return
	}
	if err != nil {
		slog.Error("admin load parser snapshot preview failed", "snapshot", r.PathValue("id"), "err", err)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось подготовить сравнение снимка")
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleParserSnapshotSchedule(w http.ResponseWriter, r *http.Request) {
	groupID := strings.TrimSpace(r.URL.Query().Get("group"))
	if groupID == "" {
		writeAPIError(w, http.StatusBadRequest, "Укажите учебную группу")
		return
	}
	comparison, err := s.store.ParserSnapshotSchedule(
		r.Context(),
		r.PathValue("id"),
		groupID,
	)
	if errors.Is(err, backoffice.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "Снимок или группа не найдены")
		return
	}
	if err != nil {
		slog.Error(
			"admin load parser snapshot schedule failed",
			"snapshot", r.PathValue("id"),
			"group", groupID,
			"err", err,
		)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось загрузить расписание группы")
		return
	}
	writeJSON(w, http.StatusOK, comparison)
}

func (s *Server) handlePublishSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshotID := r.PathValue("id")
	var request struct {
		ReviewNote string `json:"review_note"`
	}
	if r.ContentLength > 0 {
		if err := decodeJSON(w, r, &request); err != nil {
			writeAPIError(w, http.StatusBadRequest, "Некорректный запрос")
			return
		}
	}
	identity := identityFromContext(r.Context())
	snapshot, err := s.parser.PublishSnapshot(
		r.Context(), snapshotID, identity.ID, strings.TrimSpace(request.ReviewNote),
	)
	if errors.Is(err, ingestion.ErrDataSourceBusy) {
		writeAPIError(w, http.StatusConflict, "Источник сейчас обновляется")
		return
	}
	if errors.Is(err, domain.ErrNotFound) || errors.Is(err, sql.ErrNoRows) || snapshot == nil && err == nil {
		writeAPIError(w, http.StatusNotFound, "Снимок не найден")
		return
	}
	if err != nil {
		slog.Error("admin publish parser snapshot failed", "snapshot", snapshotID, "err", err)
		writeAPIError(w, http.StatusConflict, "Снимок нельзя опубликовать: "+err.Error())
		return
	}
	auditAction := "publish_parser_snapshot"
	if snapshot.Status == domain.SnapshotStatusApproved {
		auditAction = "approve_parser_snapshot"
	}
	s.writeAudit(r.Context(), identity, auditAction, "parser_snapshot", snapshotID,
		map[string]any{
			"source_id":   snapshot.DataSourceID,
			"groups":      snapshot.GroupCount,
			"lessons":     snapshot.LessonCount,
			"review_note": request.ReviewNote,
		}, s.requestIP(r))
	writeJSON(w, http.StatusOK, snapshot)
}

func (s *Server) handleRejectSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshotID := r.PathValue("id")
	var request struct {
		ReviewNote string `json:"review_note"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "Некорректный запрос")
		return
	}
	request.ReviewNote = strings.TrimSpace(request.ReviewNote)
	if request.ReviewNote == "" {
		writeAPIError(w, http.StatusBadRequest, "Укажите причину отклонения")
		return
	}
	identity := identityFromContext(r.Context())
	if err := s.parser.RejectSnapshot(r.Context(), snapshotID, identity.ID, request.ReviewNote); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeAPIError(w, http.StatusNotFound, "Снимок не найден или уже обработан")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "Не удалось отклонить снимок")
		return
	}
	s.writeAudit(r.Context(), identity, "reject_parser_snapshot", "parser_snapshot", snapshotID,
		map[string]any{"review_note": request.ReviewNote}, s.requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": "rejected"})
}

func (s *Server) handleRollbackSource(w http.ResponseWriter, r *http.Request) {
	sourceID := r.PathValue("id")
	identity := identityFromContext(r.Context())
	snapshot, err := s.parser.RollbackSource(
		r.Context(), sourceID, identity.ID, "Откат из административной панели",
	)
	if errors.Is(err, ingestion.ErrDataSourceBusy) {
		writeAPIError(w, http.StatusConflict, "Источник сейчас обновляется")
		return
	}
	if err != nil {
		slog.Error("admin rollback source failed", "source", sourceID, "err", err)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось восстановить предыдущий снимок")
		return
	}
	if snapshot == nil {
		writeAPIError(w, http.StatusNotFound, "Предыдущий опубликованный снимок отсутствует")
		return
	}
	s.writeAudit(r.Context(), identity, "rollback_parser_snapshot", "data_source", sourceID,
		map[string]any{"snapshot_id": snapshot.ID}, s.requestIP(r))
	writeJSON(w, http.StatusOK, snapshot)
}
