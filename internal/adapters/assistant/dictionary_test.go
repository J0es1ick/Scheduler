package assistant

import (
	"testing"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
)

func TestExplicitSubjectReference(t *testing.T) {
	now := time.Now()
	m := dialogue.RememberDay("4/147", now, now)
	m.Question = dialogue.Question{Subject: "Теория вероятностей", Catalog: true}
	text := "А во сколько первая по этому предмету?"
	q := m.SubjectHint(dialogue.Question{Kind: "first"}, text, now)
	if q.Subject != m.Question.Subject || q.Kind != "first" || !q.Catalog {
		t.Fatal(q)
	}
	for _, item := range []string{"не по этому предмету", "теперь все занятия без фильтра"} {
		if q := m.SubjectHint(dialogue.Question{}, item, now); q.Catalog {
			t.Fatal(q)
		}
	}
	if q := m.SubjectHint(dialogue.Question{}, text, now.Add(dialogue.MemoryTTL)); q.Subject != "" {
		t.Fatal(q)
	}
	m.AwaitSubject = true
	if q := m.SubjectHint(dialogue.Question{}, text, now); q.Subject != "" {
		t.Fatal(q)
	}
}

func TestScopedAliases(t *testing.T) {
	entries := []conversation.Alias{
		{Alias: "граф", Value: "Графика", Kind: "subject", University: ""},
		{Alias: "граф", Value: "Инженерная графика", Kind: "subject", University: "ivgpu"},
		{Alias: "граф", Value: "Компьютерная графика", Kind: "subject", University: "ispu"},
		{Alias: "граф сетей", Value: "Теория графов", Kind: "subject", University: ""},
		{Alias: "политех", Value: "ivgpu", Kind: "university", University: ""},
	}
	for _, tc := range []struct{ school, text, want string }{
		{"ivgpu", "Пары по ГРАФ?", "Инженерная графика"},
		{"ispu", "по граф", "Компьютерная графика"},
		{"other", "по граф", "Графика"},
		{"ivgpu", "граф сетей", "Теория графов"},
		{"ivgpu", "график", ""},
		{"ispu", "политех", ""},
	} {
		if got := dictionaryMatch(entries, tc.text, "subject", tc.school); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
