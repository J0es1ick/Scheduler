package admin

import (
	"net/http"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (s *Server) handleEditorPreview(w http.ResponseWriter, r *http.Request) {
	var request struct {
		LessonID string                `json:"lesson_id"`
		Lesson   lessonMutationRequest `json:"lesson"`
		From     string                `json:"from"`
		Days     int                   `json:"days"`
	}
	if err := decodeJSON(w, r, &request); err != nil {
		writeAPIError(w, 400, "Некорректный запрос")
		return
	}
	from, err := time.Parse(time.DateOnly, request.From)
	if err != nil || request.Days < 1 || request.Days > 112 {
		writeAPIError(w, 400, "Выберите диапазон от 1 до 112 дней")
		return
	}
	lesson, err := request.Lesson.lesson(false)
	if err != nil {
		writeAPIError(w, 400, err.Error())
		return
	}
	start, err := s.store.PreviewRule(r.Context(), &lesson, request.LessonID)
	if err != nil {
		writeEditorError(w, err)
		return
	}
	value := domain.Lesson{DayOfWeek: lesson.DayOfWeek, SpecialDate: lesson.SpecialDate,
		WeekType: domain.WeekType(lesson.WeekType), ValidFrom: lesson.ValidFrom, ValidTo: lesson.ValidTo, Recurrence: *lesson.Recurrence}
	dates := []string{}
	for index := 0; index < request.Days; index++ {
		date := from.AddDate(0, 0, index)
		if scheduling.LessonMatchesDate(value, date, &start) {
			dates = append(dates, date.Format(time.DateOnly))
		}
	}
	writeJSON(w, 200, map[string]any{"dates": dates, "recurrence": lesson.Recurrence})
}
