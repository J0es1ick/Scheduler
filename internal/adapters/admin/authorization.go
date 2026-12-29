package admin

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Server) protected(mux *http.ServeMux, pattern string, handler http.HandlerFunc) {
	protectedHandler := http.Handler(handler)
	requiredRole := roleForPattern(pattern)
	nextByRole := protectedHandler
	protectedHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity := identityFromContext(r.Context())
		if !roleAllows(identity.Role, requiredRole) {
			writeAPIError(w, http.StatusForbidden, "Недостаточно прав для этого действия")
			return
		}
		nextByRole.ServeHTTP(w, r)
	})
	if isMutationPattern(pattern) && pattern != "POST /api/client-errors" {
		next := protectedHandler
		protectedHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			identity := identityFromContext(r.Context())
			details := map[string]any{
				"method":     r.Method,
				"path":       pattern,
				"request_id": r.Header.Get(requestIDHeader),
			}
			if err := s.store.WriteAudit(
				r.Context(), identity, "mutation_requested", "http_request", pattern, details, s.requestIP(r),
			); err != nil {
				slog.Error("admin mutation audit precondition failed", "pattern", pattern, "admin_id", identity.ID, "err", err)
				writeAPIError(w, http.StatusServiceUnavailable, "Не удалось зафиксировать административное действие")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	mux.Handle(pattern, s.auth.Require(s.store, protectedHandler))
}

func roleForPattern(pattern string) string {
	if strings.Contains(pattern, " /api/broadcasts") || strings.Contains(pattern, " /api/messengers") {
		return "owner"
	}
	if pattern == "POST /api/auth/logout" || pattern == "POST /api/ai/manage" {
		return "read_only"
	}
	switch {
	case strings.HasPrefix(pattern, "GET /api/service-logs"):
		return "operator"
	case strings.HasPrefix(pattern, "GET /api/users"):
		return "owner"
	case strings.HasPrefix(pattern, "GET /api/audit"):
		return "operator"
	case strings.HasPrefix(pattern, "GET /api/support-requests"):
		return "support"
	case strings.HasPrefix(pattern, "GET /api/parser-snapshots"):
		return "reviewer"
	case strings.HasPrefix(pattern, "GET /api/connectors"):
		return "operator"
	}
	if strings.HasPrefix(pattern, "GET ") || strings.HasPrefix(pattern, "HEAD ") {
		return "read_only"
	}
	switch {
	case strings.HasPrefix(pattern, "PATCH /api/users/"):
		return "owner"
	case strings.Contains(pattern, "/connectors"), strings.Contains(pattern, "/sources"):
		return "operator"
	case strings.Contains(pattern, "/parser-snapshots/"):
		return "reviewer"
	case strings.Contains(pattern, "/editor/"):
		return "editor"
	case strings.Contains(pattern, "/support-requests/"):
		return "support"
	default:
		return "operator"
	}
}

func roleAllows(actual, required string) bool {
	if actual == "owner" {
		return true
	}
	if required == "read_only" {
		return actual != "" && actual != "none"
	}
	permissions := map[string]map[string]bool{
		"support":  {"support": true},
		"editor":   {"editor": true},
		"reviewer": {"reviewer": true, "editor": true},
		"operator": {"operator": true, "reviewer": true, "editor": true, "support": true},
	}
	return permissions[actual][required]
}

func isMutationPattern(pattern string) bool {
	return !strings.HasPrefix(pattern, http.MethodGet+" ") &&
		!strings.HasPrefix(pattern, http.MethodHead+" ") &&
		!strings.HasPrefix(pattern, http.MethodOptions+" ")
}

func (s *Server) writeAudit(
	ctx context.Context,
	identity backoffice.AdminIdentity,
	action, objectType, objectID string,
	details any,
	ipAddress string,
) {
	if err := s.store.WriteAudit(ctx, identity, action, objectType, objectID, details, ipAddress); err != nil {
		slog.Error(
			"admin audit write failed",
			"action", action,
			"object_type", objectType,
			"object_id", objectID,
			"admin_id", identity.ID,
			"err", err,
		)
	}
}
