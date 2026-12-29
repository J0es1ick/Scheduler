package publicsite

import (
	"context"
	"time"
)

type Info struct {
	Universities    int            `json:"universities"`
	Groups          int            `json:"groups"`
	Lessons         int            `json:"lessons"`
	Users           int            `json:"users"`
	Subscriptions   int            `json:"subscriptions"`
	UniversityNames []string       `json:"university_names"`
	Sources         []SourceStatus `json:"sources"`
	ProjectURL      string         `json:"project_url"`
	BotURL          string         `json:"bot_url"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

type SourceStatus struct {
	UniversityName string     `json:"university_name"`
	ScheduleURL    string     `json:"schedule_url"`
	State          string     `json:"state"`
	Secure         bool       `json:"secure"`
	LastSuccessAt  *time.Time `json:"last_success_at"`
}

type Store interface {
	Ready(ctx context.Context) error
	PublicInfo(ctx context.Context, projectURL, botURL string) (*Info, error)
}
