package handlers

import (
	"strings"
	"testing"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
)

func TestAssistantChoicesKeepMainKeyboard(t *testing.T) {
	id := "f25be986-8f72-456b-8536-fc35610fbc58"
	result := assistant.Result{ChoiceID: id, Choices: []string{strings.Repeat("Фамилия", 10), "Иванова А. В."}}
	markup := assistantKeyboard(result, localization.English)
	if markup == nil || len(markup.ReplyKeyboard) > 0 || markup.OneTimeKeyboard || len(markup.InlineKeyboard) != 3 {
		t.Fatalf("expected inline choices, got %+v", markup)
	}
	for i, row := range markup.InlineKeyboard {
		button := row[0]
		if button.Unique != "ai_choice" || button.Data != []string{"1|", "2|", "/cancel|"}[i]+id || len(button.Unique)+len(button.Data)+2 > 64 {
			t.Fatalf("invalid callback: %+v", button)
		}
	}
	if markup.InlineKeyboard[2][0].Text != "Cancel" || markup.InlineKeyboard[0][0].Text != result.Choices[0] {
		t.Fatal("incorrect choice labels")
	}
	if assistantKeyboard(assistant.Result{}, localization.Russian) != nil {
		t.Fatal("unexpected reply keyboard")
	}
	result.Ticket = id
	confirm := assistantKeyboard(result, localization.English).InlineKeyboard[0][0]
	if confirm.Unique != "ai_answer" || confirm.Data != "да|"+id || confirm.Text != "Confirm" {
		t.Fatal(confirm)
	}
}
