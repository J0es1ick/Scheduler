package assistant

import (
	"context"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
)

type subjectChoice struct {
	Question                             dialogue.Question
	Target, Group, Teacher, Room, Format string
	Days                                 int
}

type choiceList struct {
	Subject                          *subjectChoice `json:",omitempty"`
	University, Surface, Date, Stamp string
	Teacher, Primary, Subscribe      bool
	Options                          []string
}

func numbered(text string, options []string) Result {
	return promptResult(dialogue.Numbered(text, options))
}

func promptResult(p dialogue.Prompt) Result {
	return Result{Text: p.Text, Choices: p.Choices}
}

func (t *turn) offer(u string, r Result, teacher, primary, subscribe bool) {
	if len(r.Choices) == 0 {
		return
	}
	date, _ := requestDate(t.Text, t.now)
	t.memory = contextState{University: u, Choice: &choiceList{University: u, Surface: t.Surface, Teacher: teacher, Primary: primary, Subscribe: subscribe, Options: r.Choices, Date: date.Format(time.DateOnly), Stamp: t.acct.Stamp}}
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
		t.Target, t.Date, t.Text = pick.Target, c.Date, t.language.Text("покажи расписание")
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
		return t.propose(p, true), nil
	}
	t.Date = c.Date
	t.Text = t.language.Text("покажи расписание")
	return t.scheduleReply(ctx, u, map[string]string{key: name}, false, false)
}
