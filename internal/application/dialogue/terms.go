package dialogue

import (
	"regexp"
	"strings"
)

var groupPattern = regexp.MustCompile(`(?i)(?:^|[^\pL\d])((?:[\pL]{1,6}[-/]\d{1,5}[\pL]?|\d{1,3}[-/ ]\d{2,5}[\pL]?))(?:$|[^\pL\d])`)

func UseHistory(lower, modelContext string) bool {
	if modelContext != "free" || ContainsAny(lower, "преподавател", "присылай", "я студент", "я препод", "напоминай", "переведи", "отмени", "запиши", "поддержк") {
		return false
	}
	if ContainsAny(lower, "смени") && !ContainsAny(lower, "смени предмет", "смени дисциплин", "смени фильтр") {
		return false
	}
	if ContainsAny(lower, "фильтр", "по этому предмет", "по этому же предмет", "по этой дисциплин", "по этой же дисциплин", "по тому же предмет", "по той же дисциплин", "смени предмет", "смени дисциплин") {
		return true
	}
	if ContainsAny(lower, "по парам") {
		return false
	}
	return !ContainsAny(lower, "расписание ", "покажи расписание") ||
		ContainsAny(lower, "у них", "для них", "им ", "ребят", "этот день", "тот же", "этот предмет", "по нему", "по ней", "предыдущ", "прежн")
}

func ContainsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func GroupMatch(text string) []string { return groupPattern.FindStringSubmatch(text) }
