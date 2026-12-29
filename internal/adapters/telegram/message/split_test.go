package message

import (
	"slices"
	"testing"
)

func TestSplitPreservesParagraphsAndUnicode(t *testing.T) {
	for _, tc := range []struct {
		text  string
		limit int
		parts []string
	}{
		{"Утро\n\nВечер", 10, []string{"Утро", "Вечер"}},
		{"📅 Пары", 6, []string{"📅 Пары"}},
		{"абв📅де", 3, []string{"абв", "📅де"}},
		{"теория практика", 8, []string{"теория", "практика"}},
		{"пары", 0, nil},
	} {
		got := Split(tc.text, tc.limit)
		if !slices.Equal(got, tc.parts) {
			t.Errorf("Split(%q, %d) = %q, want %q", tc.text, tc.limit, got, tc.parts)
		}
	}
}
