package admin

import (
	"errors"
	"net/http"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/backoffice"
	profileservice "github.com/SchedulerTeam/Scheduler/internal/application/profiles"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (s *Server) handlePersonalNotifications(w http.ResponseWriter, r *http.Request) {
	userID := identityFromContext(r.Context()).ID
	users := s.store.Accounts
	if r.Method == http.MethodPut {
		var input domain.NotificationPreferences
		if err := decodeJSON(w, r, &input); err != nil {
			writeAPIError(w, http.StatusBadRequest, "Некорректные настройки")
			return
		}
		if err := profileservice.NewUserService(users).SaveNotificationPreferences(r.Context(), userID, input); err != nil {
			if errors.Is(err, domain.ErrPersonalConflict) {
				writeAPIError(w, http.StatusConflict, "Настройки уже изменились. Загрузите сохранённые настройки и повторите")
			} else {
				s.personalError(w, err)
			}
			return
		}
	}
	user, err := users.GetUserByID(r.Context(), userID)
	if err != nil {
		s.personalError(w, err)
		return
	}
	if user == nil {
		s.personalError(w, backoffice.ErrUnauthorized)
		return
	}
	targets, err := s.personalSchedule.PersonalTargets(r.Context(), userID)
	if err != nil {
		s.personalError(w, err)
		return
	}
	p := user.NotificationPreferences()
	zone := "Europe/Moscow"
	preview := []scheduling.PlannedNotification{}
	for _, target := range targets {
		if !target.Primary {
			continue
		}
		zone = target.Timezone
		location, err := time.LoadLocation(zone)
		if err != nil {
			s.personalError(w, err)
			return
		}
		now := time.Now().In(location)
		agenda, err := s.personalSchedule.PersonalAgenda(r.Context(), userID, target.ID, now, now.AddDate(0, 0, 7))
		if err != nil {
			s.personalError(w, err)
			return
		}
		preview = scheduling.PreviewNotifications(p, agenda, now)
		break
	}
	writeJSON(w, http.StatusOK, map[string]any{"preferences": p, "timezone": zone, "preview": preview})
}

func (s *Server) handlePersonalAgenda(w http.ResponseWriter, r *http.Request) {
	userID := identityFromContext(r.Context()).ID
	targets, err := s.personalSchedule.PersonalTargets(r.Context(), userID)
	if err != nil {
		s.personalError(w, err)
		return
	}
	for _, target := range targets {
		if target.ID != r.URL.Query().Get("target") {
			continue
		}
		location, err := time.LoadLocation(target.Timezone)
		if err != nil {
			s.personalError(w, err)
			return
		}
		now := time.Now().In(location)
		agenda, err := s.personalSchedule.PersonalAgenda(r.Context(), userID, target.ID, now, now.AddDate(0, 0, 7))
		if err != nil {
			s.personalError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, agenda)
		return
	}
	writeAPIError(w, http.StatusNotFound, "Расписание недоступно")
}
