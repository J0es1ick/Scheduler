package dialogue

import (
	"fmt"
	"testing"
	"time"
)

func auditMemory(t *testing.T, mode string, want DayQuery, now time.Time) DayMemory {
	t.Helper()
	date := now.AddDate(0, 0, 4)
	if mode != "clean" {
		date = now.AddDate(0, 0, 2)
	}
	start := Answer{Date: date}
	m := RememberDay("3/119", now, now).Continue(start, want.Group, Question{Kind: "count"}, now).Observe("что у них в пятницу по парам", now)
	for i := range 5 {
		group := fmt.Sprintf("3/%d", 327+i)
		if i == 4 {
			group = want.Group
		}
		m = m.Continue(start, group, Question{Kind: []string{"first", "last", "count"}[i%3]}, now)
		if mode == "barrier" && i == 2 {
			m = m.Observe("на среду давай", now)
		}
	}
	return m
}

func TestAuditOnlyReplacesInheritedField(t *testing.T) {
	now := dialogueClock()
	want := DayQuery{Group: "2/736", Offset: 4, Question: Question{Kind: "last"}}
	m := auditMemory(t, "fault", want, now)
	r := DayRequest{tracking: &Tracking{"set", "keep", "reset"}, question: want.Question, group: "1/398", audit: &Origin{"date", 6, "hint"}}
	got, ok := r.Resolve(now, m)
	if !ok || got.Group != "1/398" || got.Offset != 4 || got.Question != want.Question {
		t.Fatal(got)
	}
	next := m.Repaired(got, now)
	if next.Date == m.Date || next.Group != m.Group || next.Trail[4].Date != next.Date || next.Trail[5].Date != m.Trail[5].Date {
		t.Fatal(next)
	}
	for _, mode := range []string{"clean", "barrier"} {
		safe := auditMemory(t, mode, want, now)
		if _, ok := r.Resolve(now, safe); ok {
			t.Fatal(mode)
		}
	}
	if _, ok := r.Resolve(now.Add(MemoryTTL), m); ok {
		t.Fatal("expired")
	}
	r.tracking.Date = "set"
	if _, ok := r.Resolve(now, m); ok {
		t.Fatal("explicit date overwritten")
	}
}

func TestAuditProtocol(t *testing.T) {
	text := "какие у них пары"
	a := analysis(phrase(text, "schedule"))
	a.Question, a.QuestionConfidence, a.Relation = "day", .99, "follow"
	a.Tracking = &Tracking{"keep", "keep", "reset"}
	a.Audit = &Origin{"group", 5, "hint"}
	if !a.Valid([]rune(text)) {
		t.Fatal(a)
	}
	for _, o := range []Origin{{"date", 0, "hint"}, {"group", 16, "hint"}, {"group", 3, "explicit"}, {"topic", 1, "hint"}, {"subject", 1, "hint"}} {
		a.Audit = &o
		if a.Valid([]rune(text)) {
			t.Fatal(o)
		}
	}
	a.Audit = &Origin{"group", 5, "hint"}
	a.Actions[0].Intent = "change_group"
	if a.Valid([]rune(text)) {
		t.Fatal("write")
	}
}
