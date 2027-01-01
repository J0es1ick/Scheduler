package assistant

import (
	"testing"
	"time"
)

func TestTeacherAndDateInSameRequest(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 5, 0, 0, time.UTC)
	for _, tc := range []struct {
		text, name string
		days       int
	}{
		{"расписание Иванов на завтра", "иванов", 1},
		{"пары у Иванова в следующую пятницу?", "иванова", 11},
		{"расписание преподавателя Иванова А. В. на среду", "иванова а. в.", 2},
		{"расписание на завтра", "", 1},
		{"расписание через два дня", "", 2},
		{"пары у меня на следующую среду", "", 9},
		{"расписание в прошлую пятницу", "", -3},
		{"расписание сегодня", "", 0},
	} {
		got, ok := requestDate(tc.text, now)
		if !ok || got.Format(time.DateOnly) != now.AddDate(0, 0, tc.days).Format(time.DateOnly) || teacherInRequest(tc.text, now) != tc.name {
			t.Errorf("%q: teacher=%q date=%v found=%v", tc.text, teacherInRequest(tc.text, now), got, ok)
		}
	}
}
