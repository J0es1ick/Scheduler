package assistant

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
)

type scheduleChoice struct {
	Question                             dialogue.Question
	Target, Group, Teacher, Room, Format string
	Days                                 int
}

type choiceList struct {
	ID       string
	Actions  bool
	Daily    *string         `json:",omitempty"`
	Reminder *int            `json:",omitempty"`
	Extra    string          `json:",omitempty"`
	Schedule *scheduleChoice `json:",omitempty"`

	Subject                          *scheduleChoice `json:",omitempty"`
	University, Surface, Date, Stamp string
	Teacher, Primary, Subscribe      bool
	Options                          []string
}

func (t *turn) bindChoices(out *Result) {
	if t.memory.Choice == nil {
		options := make([]string, len(out.Choices))
		for i, name := range out.Choices {
			options[i] = t.language.AssistantInput(name)
		}
		t.memory.Choice = &choiceList{Actions: true, Options: options, Surface: t.Surface, Stamp: t.acct.Stamp, University: t.memory.University, Date: t.memory.Day.Date}
	}
	out.ChoiceID = uuid.NewString()
	t.memory.Choice.ID = out.ChoiceID
}

func (t *turn) acceptsChoice(c *choiceList) bool {
	if c == nil || c.Actions || c.Surface != t.Surface || t.Lesson != "" {
		return false
	}
	if t.Target == "" {
		return true
	}
	if c.Subject != nil {
		return c.Subject.Target == t.Target
	}
	return c.Schedule != nil && c.Schedule.Target == t.Target
}

func (t *turn) resolveChoice() bool {
	c := t.memory.Choice
	if c == nil || c.ID != t.ChoiceID || c.Surface != t.Surface || c.Stamp != t.acct.Stamp || t.Ticket != "" {
		return false
	}
	if t.Text == "/cancel" {
		return true
	}
	index, err := strconv.Atoi(t.Text)
	if err != nil || index < 1 || index > len(c.Options) {
		return false
	}
	if c.Actions {
		t.Text = c.Options[index-1]
		t.Date = c.Date
		t.Lesson, t.Target = "", ""
		if !t.acct.Enabled && t.Text != "Отключить обучение" && t.Text != "Помогать улучшать Scheduler AI" {
			return false
		}
	} else if !t.acct.Enabled || !t.acceptsChoice(c) {
		return false
	}
	return true
}

func numbered(text string, options []string) Result {
	return promptResult(dialogue.Numbered(text, options))
}

func promptResult(p dialogue.Prompt) Result {
	return Result{Text: p.Text, Choices: p.Choices}
}

func (t *turn) offerBinding(r Result, p *proposal, teacher, subscribe bool, settings []string) {
	if len(r.Choices) == 0 {
		return
	}
	t.memory = contextState{University: p.University, Choice: &choiceList{
		University: p.University, Surface: t.Surface, Teacher: teacher, Primary: p.Primary, Subscribe: subscribe,
		Options: r.Choices, Stamp: t.acct.Stamp, Daily: p.Daily, Reminder: p.Reminder, Extra: strings.Join(settings, "\n"),
	}}
}

func (t *turn) offerSchedule(u string, r Result, teacher bool, date time.Time, pick scheduleChoice) {
	if len(r.Choices) == 0 {
		return
	}
	t.memory = contextState{University: u, Choice: &choiceList{University: u, Surface: t.Surface, Teacher: teacher, Options: r.Choices, Date: date.Format(time.DateOnly), Stamp: t.acct.Stamp, Schedule: &pick}}
}

func (t *turn) choose(ctx context.Context, c choiceList, index int) (Result, error) {
	if c.Stamp != t.acct.Stamp {
		return say(t.language.Text("Профиль изменился. Повторите поиск.")), nil
	}
	ok, err := t.services.Scope.Allows(ctx, c.University)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return say(restricted), nil
	}
	u, err := t.Store.ActiveUniversity(ctx, c.University)
	if err != nil {
		return Result{}, err
	}
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		return Result{}, err
	}
	t.now = t.now.In(loc)
	name := c.Options[index]
	if pick := c.Subject; pick != nil {
		t.selected = pick
		pick.Question.Subject, pick.Question.Catalog = name, true
		t.Target, t.Date, t.Text = pick.Target, c.Date, "покажи расписание"
		return t.scheduleReply(ctx, u, map[string]string{"group": pick.Group, "teacher": pick.Teacher}, false, false)
	}
	key := "group"
	p := &proposal{University: u.ID, Primary: c.Primary}
	if c.Teacher {
		key = "teacher"
		match, _, err := t.teacher(ctx, u.ID, name)
		if err != nil {
			return Result{}, err
		}
		if match != name {
			return say(t.language.Text("Список преподавателей изменился. Повторите поиск.")), nil
		}
		p.Teacher = name
		p.Summary = t.language.Text("Преподаватель · ") + name + " · " + u.Name
		p.Publication, err = t.Store.PublicationRevision(ctx, u.ID)
		if err != nil {
			return Result{}, err
		}
	} else {
		group, _, err := t.group(ctx, u.ID, name)
		if err != nil {
			return Result{}, err
		}
		if group == nil || group.Name != name {
			return say(t.language.Text("Группа больше не найдена. Повторите поиск.")), nil
		}
		p.Group = group.ID
		p.Summary = t.language.Text("Основная группа студента ") + name + " · " + u.Name
		if c.Subscribe {
			p.Summary = t.language.Text("Подписка на группу ") + name + " · " + u.Name
		}
	}
	if c.Primary || c.Subscribe {
		p.Daily, p.Reminder = c.Daily, c.Reminder
		if c.Extra != "" {
			p.Summary += "\n" + c.Extra
		}
		return t.propose(p, true), nil
	}
	if c.Schedule != nil {
		t.selected = c.Schedule
		if c.Teacher {
			t.selected.Teacher = name
		} else {
			t.selected.Group = name
		}
	}
	t.Date = c.Date
	t.Text = "покажи расписание"
	return t.scheduleReply(ctx, u, map[string]string{key: name}, false, false)
}
