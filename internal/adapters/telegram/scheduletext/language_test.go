package scheduletext

import (
	"strings"
	"testing"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func TestLocalizedDayPreservesUniversityData(t *testing.T) {
	day := dto.DaySchedule{Date: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)}
	if !strings.Contains(Day(day, false), "Занятий нет.") || !strings.Contains(Day(day, false, localization.English), "No classes.") {
		t.Fatal("wrong empty day")
	}
	day.Lessons = []domain.Lesson{{Subject: "Математика", GroupName: "ИВТ-21", Teacher: "Иванова", Type: domain.LessonTypeLecture, Subgroup: 2}}
	text := Day(day, true, localization.English)
	for _, part := range []string{"Monday", "Математика", "ИВТ-21", "Иванова", "subgroup 2", "lecture"} {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in %s", part, text)
		}
	}
}
