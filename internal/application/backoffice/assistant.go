package backoffice

import "errors"

type AIRights struct {
	Stats      bool `json:"stats"`
	Examples   bool `json:"examples"`
	Dictionary bool `json:"dictionary"`
}

type AIRequest struct {
	University   string   `json:"university_id"`
	Action       string   `json:"action"`
	ID           string   `json:"id"`
	Value        string   `json:"value"`
	Kind         string   `json:"kind"`
	Enabled      *bool    `json:"enabled"`
	AutoTraining *bool    `json:"auto_training"`
	Version      int64    `json:"version"`
	Surface      string   `json:"surface"`
	Threshold    int      `json:"threshold"`
	Interval     int      `json:"interval_days"`
	Rights       AIRights `json:"rights"`
}

func (in AIRequest) ValidSettings() bool {
	if in.Action == "toggle" {
		return in.Enabled != nil && in.Version > 0 && (in.Surface == "all" || in.Surface == "telegram" || in.Surface == "max" || in.Surface == "mini" || in.Surface == "auto_training")
	}
	return in.Surface == "" && in.Threshold >= 1 && in.Threshold <= 1000000 && in.Interval >= 1 && in.Interval <= 3650 && (in.Version > 0 || in.Version == 0 && in.Enabled != nil && in.AutoTraining == nil)
}

func ValidLabel(v string) bool {
	switch v {
	case "unknown", "schedule.day", "schedule.first", "schedule.last", "schedule.span", "schedule.count", "schedule.gaps", "schedule.lunch", "next_lesson.current", "next_lesson.next":
		return true
	}
	return false
}

var (
	ErrAISettings      = errors.New("invalid AI settings")
	ErrAIStaleSettings = errors.New("stale AI settings")
	ErrAIConflict      = errors.New("conflicting AI operation")
)
