package dialogue

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue/discipline"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
)

const MinConfidence = 0.7

type DayQuery struct {
	Group         string
	Offset        int
	Question      Question
	Pending       string
	doubt         clarification
	patch         Origin
	subjectChoice bool
}

func RecognizeDay(ctx context.Context, parser Parser, text string) (DayQuery, bool) {
	request, ok := ParseDay(ctx, parser, text)
	if !ok {
		return DayQuery{}, false
	}
	return request.Resolve(time.Time{}, DayMemory{})
}

type DayRequest struct {
	group, date, discard         string
	reference                    int
	topicReference               int
	follow, own, other, sameDate bool
	sameGroup                    bool
	question                     Question
	ellipsis, askKind, ambiguous bool
	fullDay, contextual          bool
	conflict                     string
	values                       [2]string
	tracking                     *Tracking
	reviewPending                bool
	subjectChoice                bool
	origin                       *Origin
	audit                        *Origin
}

func ParseDay(ctx context.Context, parser Parser, text string) (DayRequest, bool) {
	return DayMemory{}.Parse(ctx, parser, text, time.Time{})
}

func (m DayMemory) Parse(ctx context.Context, parser Parser, text string, now time.Time) (DayRequest, bool) {
	text = strings.TrimSpace(text)
	if parser != nil && discipline.Standalone("", text) {
		return DayRequest{question: Question{Subject: text}}, true
	}
	if parser == nil || strings.HasPrefix(text, "/") || len(strings.Fields(text)) < 2 || OutsideTimetable(text) {
		return DayRequest{}, false
	}
	value := ReplyText(text)
	if live, ok := questionReply(value, DayRequest{follow: true}); ok && (live.question.Kind == "current" || live.question.Kind == "next") {
		return live, true
	}
	if AsksAboutLesson(value) {
		return DayRequest{askKind: true}, true
	}
	history := m.HistoryFor(now)
	if history != nil {
		history.Evidence = m.Evidence(text, now)
	}
	result, err := parser.Parse(ctx, Request{Text: text, Context: "free", History: history})
	source := []rune(text)
	if err != nil || !result.Valid(source) {
		return DayRequest{}, false
	}
	if result.Origin != nil {
		return result.originRequest(source), history != nil
	}
	if result.Review == "clarify" {
		key := " " + searchtext.TokenKey(text) + " "
		choice := !ContainsAny(key, " групп", " дат", " день ", " число ", " номер ") &&
			(ContainsAny(key, " предмет", " фильтр", " дисциплин") || strings.Contains(key, " по ") && ContainsAny(key, " или ", " либо ", " то ли "))
		return DayRequest{reviewPending: true, subjectChoice: choice}, history != nil
	}
	if history != nil && result.Conflict == "" && len(result.Actions) == 1 && result.Actions[0].Intent == "schedule" {
		if req, ok := m.Alternatives(text, source, result); ok {
			return req, true
		}
		if req, ok := contrast(text, result); ok {
			return req, true
		}
	}
	if result.Confidence < MinConfidence || len(result.Actions) != 1 {
		for _, action := range result.Actions {
			if action.Intent != "schedule" && action.Intent != "next_lesson" {
				return DayRequest{}, false
			}
		}
		return DayRequest{ambiguous: true}, true
	}
	intent := result.Actions[0].Intent
	if intent != "schedule" && !(intent == "next_lesson" && result.Question != "") {
		return DayRequest{}, false
	}
	if result.Conflict != "" {
		if history == nil || result.Question != history.Last {
			return DayRequest{}, false
		}
		if result.Conflict == "check_group" && sameMethod(text) {
			group := result.conflictRequest(source).values[0]
			if searchtext.LooksLikeGroup(group) {
				return DayRequest{contextual: true, follow: true, ellipsis: true, group: group}, true
			}
		}
		return result.conflictRequest(source), true
	}
	request := DayRequest{audit: result.Audit}
	if result.Question != "" {
		request.askKind = !result.ClearQuestion()
		if result.Question != "day" {
			request.question.Kind = result.Question
		}
	}
	for _, slot := range result.Actions[0].Slots {
		value := string(source[slot.Start:slot.End])
		switch slot.Name {
		case "scope":
			if result.Relation != "repair" || request.discard != "" {
				return DayRequest{}, false
			}
			request.discard = value
		case "group":
			if request.group != "" || !searchtext.LooksLikeGroup(value) {
				return DayRequest{}, false
			}
			request.group = value
		case "subject":
			if request.question.Kind == "lunch" || request.question.Kind == "gaps" {
				continue
			}
			if request.question.Subject != "" || len([]rune(value)) > 100 {
				return DayRequest{}, false
			}
			request.question.Subject = value
		case "minutes":
			if request.question.Minutes != 0 {
				return DayRequest{}, false
			}
			minutes, ok := DurationMinutes(minuteSpan(source, slot))
			if !ok {
				return DayRequest{}, false
			}
			request.question.Minutes = minutes
		case "date":
			if request.date != "" {
				return DayRequest{}, false
			}
			request.date = searchtext.Normalize(value)
			if request.date == "" {
				return DayRequest{}, false
			}
		default:
			return DayRequest{}, false
		}
		for i := slot.Start; i < slot.End; i++ {
			source[i] = ' '
		}
	}
	rest := string(source)
	if result.Review == "contrast" {
		if history == nil || searchtext.TokenKey(request.group) != searchtext.TokenKey(m.Group) {
			return DayRequest{reviewPending: true}, history != nil
		}
		request.group = ""
	}
	if strings.IndexFunc(rest, unicode.IsDigit) >= 0 {
		return DayRequest{}, false
	}
	if request.question.Minutes != 0 && request.question.Kind != "lunch" && request.question.Kind != "gaps" {
		return DayRequest{}, false
	}
	words := searchtext.Tokens(rest)
	if request.question.Kind == "lunch" || request.question.Kind == "gaps" {
		if request.question.Minutes == 0 && strings.Contains(searchtext.TokenKey(rest), "полчаса") {
			request.question.Minutes = 30
		}
	}
	for i, word := range words {
		if _, ok := weekday[word]; ok {
			return DayRequest{}, false
		}
		switch word {
		case "следующий", "следующую", "следующее":
			if intent != "next_lesson" && request.date != "" {
				return DayRequest{}, false
			}
		case "сегодня", "завтра", "послезавтра", "вчера", "неделя", "неделю", "неделе", "недели":
			return DayRequest{}, false
		case "меня", "нас":
			if i > 0 && (words[i-1] == "у" || words[i-1] == "для") {
				request.own = true
			}
		case "мою", "моя", "мое", "моих", "моей", "мои", "свою", "свое", "свой", "моему", "моим", "нашу", "нашей", "наше", "наши", "наша":
			request.own = true
		case "них", "ним":
			request.other = true
		case "они", "им", "ними", "ребят", "ребятам":
			if history != nil && history.GroupActive {
				request.other = true
			}
		}
	}
	phrase := " " + strings.Join(words, " ") + " "
	if strings.Contains(phrase, " их группы ") || strings.Contains(phrase, " их день ") || strings.Contains(phrase, " этой группы ") || strings.Contains(phrase, " этой же группы ") || strings.Contains(phrase, " той же группы ") {
		request.sameGroup = true
	}
	request.sameDate = strings.Contains(phrase, " тот же день ") || strings.Contains(phrase, " ту же дату ") || strings.Contains(phrase, " этот же день ")
	request.follow = request.sameGroup || request.other || request.sameDate || strings.Contains(phrase, " то же ") || strings.Contains(phrase, " так же ")
	if len(words) > 0 {
		switch words[0] {
		case "а", "и", "тогда", "теперь", "аналогично", "ну", "еще":
			request.follow = true
		}
	}
	request.ellipsis = request.follow && shortFollowUp(words)
	if result.Tracking != nil {
		if history == nil && result.Tracking.needsHistory() {
			return DayRequest{}, false
		}
		t := *result.Tracking
		if request.own && t.Group == "keep" && (result.Reference == 0 || t.partial()) {
			t.Group = "reset"
		}
		request.tracking = &t
		request.reference = result.Reference
		request.topicReference = result.TopicReference
		request.ellipsis = result.Relation == "carry"
		request.contextual = result.Relation != ""
	} else if result.Relation != "" {
		if history == nil || !request.applyRelation(result, *history, m) {
			return DayRequest{}, false
		}
	} else if request.sameDate && request.date != "" {
		return DayRequest{}, false
	} else if !request.question.Specific() && request.date == "" && request.group == "" && !request.askKind {
		request.fullDay = result.Question == "day" && ContainsAny(phrase, " расписани", " пары ", " заняти")
		if !request.fullDay && !request.ellipsis {
			return DayRequest{}, false
		}
	}
	request.refineTopic(phrase)
	return request, true
}
