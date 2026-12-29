package localization

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tele "gopkg.in/telebot.v3"
)

func TestLanguageContent(t *testing.T) {
	if From(WithLanguage(t.Context(), "fr")) != Russian || From(WithLanguage(t.Context(), "en")) != English {
		t.Fatal("unexpected fallback")
	}
	if English.Text("  Сегодня\n") != "  Today\n" || English.Text("ИГЭУ 1-ЭЭ-В") != "ИГЭУ 1-ЭЭ-В" || Russian.Text("Сегодня") != "Сегодня" {
		t.Fatal("text changed unexpectedly")
	}
	args := regexp.MustCompile(`%[.0-9+]*[dsfvtxq%]`)
	commands := regexp.MustCompile(`(?:^|\s)/[a-z_]+`)
	for key, value := range english {
		if strings.TrimSpace(value) == "" || !slices.Equal(args.FindAllString(key, -1), args.FindAllString(value, -1)) {
			t.Errorf("format mismatch for %q", key)
		}
		for _, cmd := range commands.FindAllString(key, -1) {
			if !strings.Contains(value, strings.TrimSpace(cmd)) {
				t.Errorf("command %q lost in %q", cmd, value)
			}
		}
	}
}

func TestMarkupKeepsCallbackAndData(t *testing.T) {
	m := &tele.ReplyMarkup{}
	m.Inline(m.Row(m.Data("Назад", "cancel", "nonce"), m.Data("Сегодня", "select_university", "id")))
	en := English.Markup(m)
	b := en.InlineKeyboard[0][0]
	if b.Text != "Back" || b.Data != "nonce" || b.Unique != "cancel" || en.InlineKeyboard[0][1].Text != "Сегодня" || m.InlineKeyboard[0][0].Text != "Назад" {
		t.Fatal(en.InlineKeyboard)
	}
	if English.AssistantInput("Subscribe ИВТ-21") != "Подписаться ИВТ-21" || English.AssistantInput("Cancel") != "Отмена" || Russian.AssistantInput("Cancel") != "Cancel" {
		t.Fatal("invalid assistant control")
	}
}

func TestLabelsWithParameters(t *testing.T) {
	for _, tc := range []struct{ action, source, want string }{
		{"schedule_week", "← Неделя", "← Week"},
		{"schedule_period_date", "Ср 30.12", "Wed 30.12"},
		{"set_reminder", "● 15 мин.", "● 15 min"},
		{"set_subscription_subgroup", "Подгруппа 2", "Subgroup 2"},
		{"open_subscription", "ИГХТУ · 4/147 · неактивна", "ИГХТУ · 4/147 · inactive"},
	} {
		if got := English.buttonText(tc.action, tc.source); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.action, got, tc.want)
		}
	}
}
