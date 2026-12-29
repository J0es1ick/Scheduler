package admin

import (
	"errors"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"net/http"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
)

func (s *Server) registerAIRoutes(mux *http.ServeMux) {
	s.personalRoute(mux, "POST /api/personal/chat", s.handleChat)
	mux.HandleFunc("POST /api/account/access", s.handleAccount)
	s.protected(mux, "GET /api/ai/overview", s.aiOverview)
	s.protected(mux, "POST /api/ai/manage", s.aiManage)
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var in assistant.Input
	if decodeJSON(w, r, &in) != nil {
		writeAPIError(w, 400, "Проверьте запрос")
		return
	}
	in.User = identityFromContext(r.Context()).ID
	in.Surface = "mini"
	ctx := localization.WithLanguage(r.Context(), r.Header.Get("Accept-Language"))
	out, err := s.ai.Talk(ctx, in)
	if errors.Is(err, dialogue.ErrInvalid) {
		writeAPIError(w, 400, "Проверьте текст сообщения")
		return
	}
	if err != nil {
		s.personalError(w, err)
		return
	}
	if out.Text == "" {
		out.Text = localization.From(ctx).Text(assistant.DisabledMessage)
	}
	writeJSON(w, 200, out)
}

func (s *Server) aiOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	data, showStats, err := s.store.AIOverview(ctx, identityFromContext(ctx))
	if err != nil {
		s.personalError(w, err)
		return
	}
	data["configured"] = s.ai.Parser != nil
	if showStats {
		if client, ok := s.ai.Parser.(*assistant.Client); ok {
			version, err := client.Health(ctx)
			if err == nil {
				data["loaded_version"] = version
			}
		}
	}
	writeJSON(w, 200, data)
}

func (s *Server) aiManage(w http.ResponseWriter, r *http.Request) {
	user := identityFromContext(r.Context())
	var in backoffice.AIRequest
	if decodeJSON(w, r, &in) != nil || len(in.ID) > 200 || len(in.Value) > 2048 {
		writeAPIError(w, 400, "Проверьте параметры")
		return
	}
	ctx := r.Context()
	if user.Role == "owner" && in.Action == "compare" {
		client, ok := s.ai.Parser.(*assistant.Client)
		if !ok {
			writeAPIError(w, 503, "Сервис модели недоступен")
			return
		}
		version, err := s.store.ComparisonVersion(ctx, in.ID)
		if err != nil {
			writeAPIError(w, 409, "Версия недоступна")
			return
		}
		out, err := client.Compare(ctx, in.Value, version)
		if err != nil {
			writeAPIError(w, 503, "Версия модели не загружена")
			return
		}
		writeJSON(w, 200, out)
		return
	}
	err := s.store.ManageAI(ctx, user, in)
	switch {
	case errors.Is(err, backoffice.ErrAISettings):
		writeAPIError(w, 400, "Проверьте параметры Scheduler AI")
	case errors.Is(err, backoffice.ErrForbidden):
		writeAPIError(w, 403, "Действие недоступно")
	case errors.Is(err, backoffice.ErrAIStaleSettings):
		writeAPIError(w, 409, "Настройки уже изменились. Обновите данные.")
	case errors.Is(err, backoffice.ErrAIConflict):
		writeAPIError(w, 409, "Данные изменились или версия не прошла обязательные проверки")
	case err != nil:
		s.personalError(w, err)
	default:
		writeJSON(w, 200, map[string]bool{"ok": true})
	}
}
