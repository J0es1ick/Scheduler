package dialogue

import (
	"strings"
	"time"
	"unicode/utf8"
)

func analysis(actions ...Action) Analysis {
	return Analysis{Schema: 1, Version: strings.Repeat("1", 64), Confidence: .95, Actions: actions}
}

func phrase(text, intent string, fields ...string) Action {
	a := Action{Intent: intent, End: utf8.RuneCountInString(text)}
	for i := 0; i < len(fields); i += 2 {
		value := fields[i+1]
		pos := utf8.RuneCountInString(text[:strings.Index(text, value)])
		a.Slots = append(a.Slots, Slot{Name: fields[i], Start: pos, End: pos + utf8.RuneCountInString(value)})
	}
	return a
}

func dialogueClock() time.Time {
	return time.Date(2026, 12, 21, 10, 5, 0, 0, time.FixedZone("MSK", 3*3600))
}
