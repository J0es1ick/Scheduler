package admin

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func bearerToken(r *http.Request) string {
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(value) < 7 || !strings.EqualFold(value[:7], "Bearer ") {
		return ""
	}
	return strings.TrimSpace(value[7:])
}

func constantTimeTokenEqual(actual, expected string) bool {
	actualHash := sha256.Sum256([]byte(actual))
	expectedHash := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(actualHash[:], expectedHash[:]) == 1
}

func (s *Server) handleAccessKeyLogin(w http.ResponseWriter, r *http.Request) {
	if !s.auth.AccessKeyEnabled() {
		http.NotFound(w, r)
		return
	}
	ip := s.requestIP(r)
	now := time.Now()
	if allowed, retryAfter := s.logins.allowed(ip, now); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
		writeAPIError(w, http.StatusTooManyRequests, "Слишком много попыток входа. Повторите позже.")
		return
	}
	if allowed, retryAfter := s.globalLogins.allowed("access-key", now); !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
		writeAPIError(w, http.StatusTooManyRequests, "Вход по аварийному ключу временно заблокирован.")
		return
	}
	var request struct {
		AccessKey string `json:"access_key"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "Некорректный запрос")
		return
	}
	identity, err := s.auth.LoginWithAccessKey(request.AccessKey)
	if err != nil {
		now = time.Now()
		s.logins.failed(ip, now)
		s.globalLogins.failed("access-key", now)
		writeAPIError(w, http.StatusUnauthorized, "Неверный ключ администратора")
		return
	}
	s.logins.succeeded(ip)
	s.globalLogins.succeeded("access-key")
	identity, err = s.auth.IssueSession(w, identity)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Не удалось создать сессию")
		return
	}
	s.writeAudit(r.Context(), identity, "login", "session", "", map[string]any{"method": "access_key"}, ip)
	writeJSON(w, http.StatusOK, map[string]any{"user": identity})
}

func (s *Server) handleAuthConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"access_key_enabled": s.auth.AccessKeyEnabled(),
	})
}

func (s *Server) handleClientError(w http.ResponseWriter, r *http.Request) {
	var report struct {
		Message string `json:"message"`
		Stack   string `json:"stack"`
		URL     string `json:"url"`
	}
	if err := decodeJSON(w, r, &report); err != nil {
		writeAPIError(w, http.StatusBadRequest, "Некорректный отчёт об ошибке")
		return
	}
	identity := identityFromContext(r.Context())
	slog.Error("admin client error",
		"admin_id", identity.ID,
		"message", truncateReportField(report.Message, 1000),
		"stack", truncateReportField(report.Stack, 4000),
		"url", truncateReportField(report.URL, 500),
	)
	w.WriteHeader(http.StatusNoContent)
}

func truncateReportField(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}

func (s *Server) handleTelegramLogin(w http.ResponseWriter, r *http.Request) {
	var request struct {
		InitData string `json:"init_data"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeAPIError(w, http.StatusBadRequest, "Некорректный запрос")
		return
	}
	identity, err := s.auth.LoginWithTelegram(r.Context(), s.store, request.InitData)
	if err != nil {
		switch {
		case errors.Is(err, backoffice.ErrUnauthorized):
			writeAPIError(w, http.StatusUnauthorized, "Данные входа Telegram истекли или недействительны. Откройте приложение заново.")
		case errors.Is(err, backoffice.ErrForbidden):
			writeAPIError(w, http.StatusForbidden, "Этот Telegram-пользователь не является администратором")
		default:
			writeAPIError(w, http.StatusServiceUnavailable, "Сервис авторизации временно недоступен. Повторите вход позже.")
		}
		return
	}
	identity, err = s.auth.IssueSession(w, identity)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Не удалось создать сессию")
		return
	}
	s.writeAudit(r.Context(), identity, "login", "session", "", map[string]any{"method": "telegram"}, s.requestIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"user": identity})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user":               identityFromContext(r.Context()),
		"access_key_enabled": s.auth.AccessKeyEnabled(),
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	identity := identityFromContext(r.Context())
	s.writeAudit(r.Context(), identity, "logout", "session", "", map[string]any{}, s.requestIP(r))
	if err := s.auth.Logout(w, r); err != nil {
		slog.Error("admin logout failed", "admin_id", identity.ID, "err", err)
		writeAPIError(w, http.StatusServiceUnavailable, "Не удалось завершить сессию")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
