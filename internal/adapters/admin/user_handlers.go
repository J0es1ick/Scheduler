package admin

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Server) handleUsers(w http.ResponseWriter, r *http.Request) {
	filter := r.URL.Query().Get("role")
	switch filter {
	case "", "all", "admin", "student", "teacher":
	default:
		writeAPIError(w, http.StatusBadRequest, "Проверьте запрос")
		return
	}
	query := strings.TrimPrefix(strings.TrimSpace(r.URL.Query().Get("q")), "@")
	users, err := s.store.Users(r.Context(), query, filter, queryInt(r, "page", 1), queryInt(r, "page_size", queryInt(r, "limit", 100)))
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Не удалось загрузить пользователей")
		return
	}
	writeJSON(w, http.StatusOK, users)
}

func (s *Server) handleSupportRequests(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.SupportRequests(
		r.Context(),
		strings.TrimSpace(r.URL.Query().Get("status")),
		strings.TrimSpace(r.URL.Query().Get("type")),
		strings.TrimSpace(r.URL.Query().Get("q")),
		queryInt(r, "limit", 200),
	)
	if err != nil {
		slog.Error("admin list support requests failed", "err", err)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось загрузить обращения")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleResolveSupportRequest(w http.ResponseWriter, r *http.Request) {
	requestID := r.PathValue("id")
	var request struct {
		Status     string `json:"status"`
		ReviewNote string `json:"review_note"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "Некорректный запрос")
		return
	}
	request.Status = strings.TrimSpace(request.Status)
	request.ReviewNote = strings.TrimSpace(request.ReviewNote)
	if request.Status != "approved" && request.Status != "rejected" {
		writeAPIError(w, http.StatusBadRequest, "Допустимо принять или отклонить обращение")
		return
	}
	if len([]rune(request.ReviewNote)) > 1000 {
		writeAPIError(w, http.StatusBadRequest, "Комментарий не должен превышать 1000 символов")
		return
	}
	if request.Status == "rejected" && request.ReviewNote == "" {
		writeAPIError(w, http.StatusBadRequest, "Укажите причину отклонения")
		return
	}

	identity := identityFromContext(r.Context())
	err := s.store.ResolveSupportRequest(r.Context(), requestID, request.Status, request.ReviewNote, identity.ID)
	if errors.Is(err, backoffice.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "Обращение не найдено")
		return
	}
	if errors.Is(err, backoffice.ErrConflict) {
		writeAPIError(w, http.StatusConflict, "Обращение уже рассмотрено")
		return
	}
	if err != nil {
		slog.Error("admin resolve support request failed", "request_id", requestID, "err", err)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось обработать обращение")
		return
	}
	s.writeAudit(r.Context(), identity, "resolve_support_request", "support_request", requestID,
		map[string]any{"status": request.Status, "review_note": request.ReviewNote}, s.requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": request.Status})
}

func (s *Server) handleDeleteSupportRequest(w http.ResponseWriter, r *http.Request) {
	requestID := r.PathValue("id")
	status := r.URL.Query().Get("status")
	if status != "pending" && status != "approved" && status != "rejected" {
		writeAPIError(w, http.StatusBadRequest, "Укажите текущий статус обращения")
		return
	}
	err := s.store.DeleteSupportRequest(r.Context(), requestID, status, identityFromContext(r.Context()), s.requestIP(r))
	switch {
	case errors.Is(err, backoffice.ErrNotFound):
		writeAPIError(w, http.StatusNotFound, "Обращение уже удалено")
	case errors.Is(err, backoffice.ErrConflict):
		writeAPIError(w, http.StatusConflict, "Статус обращения изменился. Проверьте его перед удалением")
	case err != nil:
		slog.Error("admin delete support request failed", "request_id", requestID, "err", err)
		writeAPIError(w, http.StatusInternalServerError, "Не удалось удалить обращение")
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"deleted": true})
	}
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	var request struct {
		IsAdmin   *bool  `json:"is_admin"`
		AdminRole string `json:"admin_role"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "Некорректный запрос")
		return
	}
	identity := identityFromContext(r.Context())
	role := strings.TrimSpace(request.AdminRole)
	if role == "" && request.IsAdmin != nil {
		role = "none"
		if *request.IsAdmin {
			role = "owner"
		}
	}
	allowedRoles := map[string]bool{
		"none": true, "read_only": true, "support": true, "editor": true,
		"reviewer": true, "operator": true, "owner": true,
	}
	if !allowedRoles[role] {
		writeAPIError(w, http.StatusBadRequest, "Неизвестная административная роль")
		return
	}
	if identity.ID == userID && role != "owner" {
		writeAPIError(w, http.StatusBadRequest, "Нельзя снять роль администратора у текущей сессии")
		return
	}
	if err := s.store.UpdateUserAdminRole(r.Context(), userID, role); err != nil {
		if errors.Is(err, backoffice.ErrNotFound) {
			writeAPIError(w, http.StatusNotFound, "Пользователь не найден")
			return
		}
		if errors.Is(err, backoffice.ErrConflict) {
			writeAPIError(w, http.StatusConflict, "В системе должен оставаться хотя бы один владелец")
			return
		}
		writeAPIError(w, http.StatusInternalServerError, "Не удалось изменить роль")
		return
	}
	s.writeAudit(r.Context(), identity, "update_admin_role", "user", userID,
		map[string]any{"admin_role": role}, s.requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"status": "updated"})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.AuditLogs(r.Context(), queryInt(r, "limit", 100))
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Не удалось загрузить аудит")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
