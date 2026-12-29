package dialogue

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
)

var (
	ErrInvalid     = errors.New("invalid assistant request")
	ErrUnavailable = errors.New("assistant unavailable")
	ErrProtocol    = errors.New("invalid assistant response")
)

type Request struct {
	Text    string   `json:"text"`
	Context string   `json:"context,omitempty"`
	History *History `json:"history,omitempty"`
}

type Slot struct {
	Name  string `json:"name"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type Action struct {
	Intent string `json:"intent"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
	Slots  []Slot `json:"slots"`
}

type Analysis struct {
	Schema             int       `json:"schema"`
	Version            string    `json:"version"`
	Confidence         float64   `json:"confidence"`
	Reliability        *float64  `json:"reliability,omitempty"`
	Actions            []Action  `json:"actions"`
	Question           string    `json:"question,omitempty"`
	Relation           string    `json:"relation,omitempty"`
	Reference          int       `json:"reference,omitempty"`
	TopicReference     int       `json:"topic_reference,omitempty"`
	Conflict           string    `json:"conflict,omitempty"`
	QuestionConfidence float64   `json:"question_confidence,omitempty"`
	Tracking           *Tracking `json:"tracking,omitempty"`
	Transition         string    `json:"transition,omitempty"`
	Review             string    `json:"review,omitempty"`
	Origin             *Origin   `json:"origin,omitempty"`
	Audit              *Origin   `json:"audit,omitempty"`
}

type Parser interface {
	Parse(context.Context, Request) (Analysis, error)
}

func (p Analysis) ClearQuestion() bool {
	live := p.Question == "next" || p.Question == "current"
	return p.QuestionConfidence >= MinConfidence && len(p.Actions) == 1 && live == (p.Actions[0].Intent == "next_lesson")
}

func (p Analysis) Valid(text []rune) bool {
	if p.Schema != 1 || len(p.Version) != 64 || p.Confidence < 0 || p.Confidence > 1 || len(p.Actions) == 0 || len(p.Actions) > 8 {
		return false
	}
	if _, err := hex.DecodeString(p.Version); err != nil {
		return false
	}
	if p.Reliability != nil && (*p.Reliability < 0 || *p.Reliability > 1) {
		return false
	}
	if p.QuestionConfidence < 0 || p.QuestionConfidence > 1 {
		return false
	}
	if p.Relation == "recall" || p.Tracking != nil && p.Reference != 0 {
		if p.Reference < 1 || p.Reference > HistoryLimit {
			return false
		}
	} else if p.Reference != 0 {
		return false
	}
	switch p.Relation {
	case "":
	case "new", "carry", "follow", "own", "detail", "repair", "recall":
		if p.Question == "" || !p.ClearQuestion() {
			return false
		}
	default:
		return false
	}
	switch p.Question {
	case "":
		if p.QuestionConfidence != 0 {
			return false
		}
	case "day", "first", "last", "span", "count", "gaps", "lunch", "current", "next":
		if len(p.Actions) != 1 || (p.Actions[0].Intent != "schedule" && p.Actions[0].Intent != "next_lesson") {
			return false
		}
	default:
		return false
	}
	if p.Conflict != "" && !p.validConflict() {
		return false
	}
	if p.Tracking != nil && !p.validTracking() {
		return false
	}
	if p.Origin != nil && !p.validOrigin() {
		return false
	}
	if p.Audit != nil && !p.validAudit() {
		return false
	}
	if p.Review != "" {
		if len(p.Actions) != 1 || p.Actions[0].Intent != "schedule" || p.Confidence < MinConfidence || p.Conflict != "" ||
			(p.Review != "recheck" && p.Review != "contrast" && len(p.Actions[0].Slots) != 0) {
			return false
		}
		switch p.Review {
		case "contrast":
			names := map[string]bool{}
			for _, slot := range p.Actions[0].Slots {
				names[slot.Name] = true
			}
			if p.Relation != "repair" || len(p.Actions[0].Slots) != 3 || !names["scope"] || !names["date"] || !names["group"] {
				return false
			}
		case "recheck":
			if p.Tracking == nil || *p.Tracking != (Tracking{"keep", "set", "set"}) || p.Relation != "follow" || p.TopicReference != 0 || p.Reference != 0 || p.Confidence < .95 || p.QuestionConfidence < .95 {
				return false
			}
		case "accept", "revise":
			if p.Tracking == nil || p.Relation == "" {
				return false
			}
		case "clarify":
			if p.Question != "" || p.Relation != "" || p.Tracking != nil {
				return false
			}
		default:
			return false
		}
	}
	if p.TopicReference != 0 && (p.Tracking == nil || p.Relation != "follow" || p.Reference != 0 || p.TopicReference < 2 || p.TopicReference > HistoryLimit) {
		return false
	}
	if p.Transition != "" {
		if p.Tracking == nil {
			return false
		}
		switch p.Transition {
		case "restore", "partial", "repair", "carry":
			if p.Relation != "carry" {
				return false
			}
		case "switch", "refine", "request":
			if p.Relation != "follow" {
				return false
			}
		default:
			return false
		}
	}
	cursor := 0
	for _, a := range p.Actions {
		switch a.Intent {
		case "unknown", "schedule", "register", "change_group", "daily_on", "daily_off", "lesson_room", "note", "export", "reminder", "teacher", "next_lesson":
		default:
			return false
		}
		if a.Start < cursor || a.End <= a.Start || a.End > len(text) || strings.TrimSpace(string(text[cursor:a.Start])) != "" {
			return false
		}
		cursor = a.Start
		for _, s := range a.Slots {
			switch s.Name {
			case "group", "university", "teacher", "role", "date", "time", "subject", "room", "note", "format", "minutes", "scope":
			default:
				return false
			}
			if s.Start < cursor || s.End <= s.Start || s.End > a.End || strings.TrimSpace(string(text[s.Start:s.End])) == "" {
				return false
			}
			cursor = s.End
		}
		cursor = a.End
	}
	return strings.TrimSpace(string(text[cursor:])) == ""
}
