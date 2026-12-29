package conversation

import (
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
)

type Proposal struct {
	Stamp, University, Publication, Group, Teacher, Support, Summary string
	Primary                                                          bool
	Daily                                                            *string
	Reminder, Subgroup                                               *int
	Consent                                                          *bool
	Change                                                           *scheduling.PersonalChangeInput
	Note                                                             *scheduling.PersonalNoteInput
	RemoveChange, RemoveNote                                         bool
}

func (p *Proposal) Sections() []string {
	var result []string
	if p.Group != "" || p.Teacher != "" || p.Subgroup != nil {
		result = append(result, "profile", "schedule")
	}
	if p.Daily != nil || p.Reminder != nil {
		result = append(result, "notifications")
	}
	if p.Change != nil {
		result = append(result, "schedule")
	}
	if p.Note != nil {
		result = append(result, "notes")
	}
	if p.Support != "" {
		result = append(result, "support")
	}
	if p.Consent != nil {
		result = append(result, "privacy")
	}
	return result
}
