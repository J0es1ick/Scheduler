package ispu

import (
	"os"
	"strings"
	"testing"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func TestPublishedExamsAcrossThreeCalendarWeeks(t *testing.T) {
	body, err := os.ReadFile("testdata/exams_2026_group_4_1.html")
	if err != nil {
		t.Fatal(err)
	}
	lessons, err := parseScheduleTable(mustDocument(t, string(body)), "ispu:group:40000:4:858", "semester", "экзамены")
	if err != nil {
		t.Fatal(err)
	}
	if len(lessons) != 8 {
		t.Fatalf("expected four exams and four consultations, got %#v", lessons)
	}
	found := false
	for _, lesson := range lessons {
		if lesson.WeekType != domain.WeekTypeDate || lesson.SpecialDate == nil || lesson.ValidFrom == nil || lesson.ValidTo == nil || !lesson.ValidFrom.Equal(*lesson.SpecialDate) || !lesson.ValidTo.Equal(*lesson.SpecialDate) {
			t.Fatalf("exam became a recurring lesson: %#v", lesson)
		}
		if lesson.Subject == "Безопасность жизнедеятельности" && lesson.Type == domain.LessonTypeExam {
			found = true
			if lesson.SpecialDate.Format("2006-01-02") != "2026-12-28" || lesson.TimeStart != "08:00" || lesson.TimeEnd != "13:15" || lesson.Room != "Д307" {
				t.Fatalf("third-week exam moved to a different date or slot: %#v", lesson)
			}
		}
	}
	if !found {
		t.Fatal("third-week exam missing")
	}
	for name, content := range map[string]string{
		"missing third-week dates": strings.ReplaceAll(string(body), `<tr id="sheduleTable" class="caption"><td>нед</td><td>Время</td><td>понедельник<br/>28.12.2026</td><td>вторник<br/>29.12.2026</td><td>среда<br/>30.12.2026</td><td>четверг<br/>31.12.2026</td><td>пятница<br/>01.01.2027</td><td>суббота<br/>02.01.2027</td><td>воскресенье<br/>03.01.2027</td></tr>`, ""),
		"invalid week number":      strings.ReplaceAll(string(body), `class="caption">3</td>`, `class="caption">0</td>`),
	} {
		t.Run(name, func(t *testing.T) {
			if content == string(body) {
				t.Fatal("fixture was not modified")
			}
			if _, err := parseScheduleTable(mustDocument(t, content), "group", "semester", "экзамены"); err == nil {
				t.Fatal("ambiguous exam date accepted")
			}
		})
	}
	if _, err := parseScheduleTable(mustDocument(t, string(body)), "group", "semester", "лекционное"); err == nil {
		t.Fatal("numbered exam weeks accepted as a recurring two-week schedule")
	}
}
