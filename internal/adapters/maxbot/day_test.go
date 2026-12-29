package maxbot

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type dayParser struct {
	calls   int
	history *dialogue.History
}

func (p *dayParser) Parse(_ context.Context, input dialogue.Request) (dialogue.Analysis, error) {
	p.calls++
	p.history = input.History
	if input.Text == "4/148 или 4/149" {
		return dialogue.Analysis{Schema: 1, Version: strings.Repeat("1", 64), Confidence: .99, Question: "count", QuestionConfidence: .99, Relation: "carry", Conflict: "ask_group",
			Actions: []dialogue.Action{{Intent: "schedule", End: len([]rune(input.Text)), Slots: []dialogue.Slot{{Name: "group", Start: 0, End: 5}, {Name: "group", Start: 10, End: 15}}}}}, nil
	}
	if input.Text == "вернемся к количеству" {
		return dialogue.Analysis{Schema: 1, Version: strings.Repeat("1", 64), Confidence: .99, Question: "count", QuestionConfidence: .99, Relation: "recall", Reference: 3,
			Actions: []dialogue.Action{{Intent: "schedule", End: len([]rune(input.Text))}}}, nil
	}
	if input.Text == "а завтра что?" {
		return dialogue.Analysis{Schema: 1, Version: strings.Repeat("1", 64), Confidence: .95, Actions: []dialogue.Action{
			{Intent: "schedule", End: len([]rune(input.Text)), Slots: []dialogue.Slot{{Name: "date", Start: 2, End: 8}}},
		}}, nil
	}
	if input.Text != "покажи 4/148 на завтра" {
		return dialogue.Analysis{}, dialogue.ErrUnavailable
	}
	return dialogue.Analysis{Schema: 1, Version: strings.Repeat("a", 64), Confidence: .9, Actions: []dialogue.Action{
		{Intent: "schedule", End: len([]rune(input.Text)), Slots: []dialogue.Slot{
			{Name: "group", Start: 7, End: 12}, {Name: "date", Start: 13, End: 22},
		}},
	}}, nil
}

func TestClarifyGroup(t *testing.T) {
	parser := &dayParser{}
	bot := Bot{Assistant: parser}
	now := time.Now()
	m := dialogue.RememberDay("4/141", now.AddDate(0, 0, 2), now)
	m.Question.Kind = "count"
	pending, ok := bot.requestedDay(t.Context(), "4/148 или 4/149", now, m)
	next, prompt := m.Clarify(pending, now)
	if ok || !strings.Contains(prompt, "1. 4/148") || next.Group != m.Group {
		t.Fatal(prompt)
	}
	chosen, ok := bot.requestedDay(t.Context(), "вторая", now, next)
	if !ok || chosen.Group != "4/149" || chosen.Offset != 2 || chosen.Question != m.Question || parser.calls != 1 {
		t.Fatal(chosen)
	}
}

type dayGroups struct{}

func (dayGroups) GetGroupByName(_ context.Context, university, name string) (*domain.Group, error) {
	if name != "4/148" || university != "chem" {
		return nil, nil
	}
	return &domain.Group{ID: "secondary", UniversityID: "chem", Name: name, IsActive: true}, nil
}
func (dayGroups) FindActiveByName(context.Context, string, string) ([]domain.Group, error) {
	return []domain.Group{{ID: "other", UniversityID: "other", Name: "4/174", IsActive: true}, {ID: "secondary", UniversityID: "chem", Name: "4/148", IsActive: true}}, nil
}

func TestDayPreviewDoesNotOverwriteProfile(t *testing.T) {
	parser := &dayParser{}
	bot := &Bot{Assistant: parser}
	for _, tc := range []struct {
		input, group string
		offset       int
	}{
		{"/tomorrow", "", 1}, {"завтра", "", 1}, {"4/148", "4/148", 0}, {"покажи 4/148 на завтра", "4/148", 1}, {"сервис недоступен", "", 0},
	} {
		got, ok := bot.requestedDay(t.Context(), tc.input, time.Now(), dialogue.DayMemory{})
		if ok != (tc.input != "сервис недоступен") {
			t.Errorf("%q resolved = %v", tc.input, ok)
		}
		if got.Group != tc.group || got.Offset != tc.offset {
			t.Errorf("%q => %+v", tc.input, got)
		}
	}
	if parser.calls != 2 {
		t.Fatal(parser.calls)
	}
	now := time.Now()
	previous := dialogue.RememberDay("4/148", now, now)
	next, ok := bot.requestedDay(t.Context(), "а завтра?", now.Add(time.Minute), previous)
	if !ok || next.Group != "4/148" || next.Offset != 1 || parser.calls != 2 {
		t.Fatal(next, ok, parser.calls)
	}
	next, ok = bot.requestedDay(t.Context(), "а завтра что?", now.Add(time.Minute), previous)
	if !ok || next.Group != "4/148" || next.Offset != 1 || parser.history == nil || parser.history.Last != "day" {
		t.Fatal(next, ok)
	}
	next, ok = bot.requestedDay(t.Context(), "/tomorrow", now.Add(time.Minute), previous)
	if !ok || next.Group != "" || next.Offset != 1 {
		t.Fatal(next, ok)
	}
	tomorrow := now.AddDate(0, 0, 1)
	memory := dialogue.Answer{Date: tomorrow, Pending: "minutes"}.Memory("4/148", dialogue.Question{Kind: "lunch"}, now)
	calls := parser.calls
	next, ok = bot.requestedDay(t.Context(), "35", now, memory)
	if !ok || next.Group != "4/148" || next.Offset != 1 || next.Question.Kind != "lunch" || next.Question.Minutes != 35 || parser.calls != calls {
		t.Fatal(next, ok, parser.calls)
	}
	earlier := dialogue.Answer{Date: tomorrow}.Memory("4/148", dialogue.Question{Kind: "count"}, now)
	earlier = earlier.Continue(dialogue.Answer{Date: now}, "", dialogue.Question{Kind: "first"}, now)
	earlier = earlier.Continue(dialogue.Answer{Date: now}, "", dialogue.Question{}, now)
	recall, ok := bot.requestedDay(t.Context(), "вернемся к количеству", now, earlier)
	if !ok || recall.Group != "4/148" || recall.Offset != 1 || recall.Question.Kind != "count" || len(parser.history.Topics) != 3 {
		t.Fatal(recall, parser.history)
	}
	for _, role := range []string{"student", "teacher"} {
		saved := profile{Stage: "ready", Role: role, Target: option{"old", "основное"}, University: "chem"}
		found, notice, err := groupView(t.Context(), dayGroups{}, saved, "4/148")
		if err != nil || notice != "" || found.Target.ID != "secondary" || found.Role != "student" {
			t.Fatal(found, notice, err)
		}
		original, notice, err := groupView(t.Context(), dayGroups{}, saved, "")
		if err != nil || notice != "" || original.Target.ID != "old" || original.Role != role {
			t.Fatal(original, notice, err)
		}
		unchanged, notice, err := groupView(t.Context(), dayGroups{}, saved, "4/184")
		if err != nil || unchanged.Target.ID != "old" || !strings.Contains(notice, "4/148") || strings.Contains(notice, "4/174") {
			t.Fatal(unchanged, notice, err)
		}
	}
}
