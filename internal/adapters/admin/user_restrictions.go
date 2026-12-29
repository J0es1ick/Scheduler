package admin

import (
	"errors"
	"net/http"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
)

func (s *Server) handleUserRestrictions(w http.ResponseWriter, r *http.Request) {
	var patch backoffice.UserRestrictionsPatch
	if err := decodeJSON(w, r, &patch); err != nil || (patch.BotBlocked == nil && patch.SupportBlocked == nil) {
		writeAPIError(w, http.StatusBadRequest, "Укажите ограничение и его новое состояние")
		return
	}
	result, err := s.store.UpdateUserRestrictions(r.Context(), r.PathValue("id"), patch, identityFromContext(r.Context()), s.requestIP(r))
	if errors.Is(err, backoffice.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "Пользователь не найден")
		return
	}
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, "Не удалось изменить ограничения пользователя")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
