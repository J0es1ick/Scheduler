package assistant

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
)

func auditCase(t *testing.T, tag string, want dialogue.DayQuery, now time.Time) (dialogue.DayMemory, dialogue.DayQuery) {
	t.Helper()
	parts := strings.Split(tag, ".")
	mode, field := parts[0], parts[1]
	delay, err := strconv.Atoi(parts[2])
	if err != nil || delay < 1 || delay > dialogue.HistoryLimit-2 {
		t.Fatal(tag)
	}
	start := dialogue.Answer{Date: now.AddDate(0, 0, 4)}
	current := dialogue.Question{Kind: "count"}
	group := want.Group
	clue, confirm := "", ""
	switch field {
	case "subject":
		current.Subject = want.Question.Subject
		clue = "Сколько пар по " + current.Subject + " в пятницу?"
		confirm = "и по физике тоже"
		if mode != "clean" {
			current.Subject = "физике"
		}
		if mode == "barrier" {
			want.Question.Subject = current.Subject
		}
	case "group":
		clue = "А сколько занятий у " + group + " в пятницу?"
		confirm = "теперь группа 6/902"
		if mode != "clean" {
			group = "6/902"
		}
		if mode == "barrier" {
			want.Group = group
		}
	case "date":
		clue, confirm = "что у них в пятницу по парам", "на среду давай"
		if mode != "clean" {
			start.Date = now.AddDate(0, 0, 2)
		}
		if mode == "barrier" {
			want.Offset = 2
		}
	default:
		t.Fatal(tag)
	}
	m := dialogue.RememberDay("3/119", now, now).Continue(start, group, current, now).Observe(clue, now)
	for j := 0; j < delay; j++ {
		if field != "subject" {
			current.Kind = []string{"first", "last", "count"}[j%3]
		}
		if field != "group" {
			group = fmt.Sprintf("3/%d", 327+j)
			if j == delay-1 {
				group = want.Group
			}
		}
		m = m.Continue(start, group, current, now)
		if mode == "barrier" && j == delay/2 {
			m = m.Observe(confirm, now)
		}
	}
	return m, want
}
