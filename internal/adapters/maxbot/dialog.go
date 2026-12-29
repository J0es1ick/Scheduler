package maxbot

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/application/catalog"
	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/academicdate"
)

type option struct{ ID, Name string }
type profile struct {
	Stage, University, Role string
	Target                  option
	Choices                 []option
	LastDay                 dialogue.DayMemory `json:",omitzero"`
}

func (p *profile) menu(stage, title string, choices []option) string {
	p.Stage = stage
	p.Choices = nil
	text := title
	for i, c := range choices {
		line := fmt.Sprintf("\n%d. %s", i+1, c.Name)
		if len([]rune(text+line)) > 3800 {
			break
		}
		text += line
		p.Choices = append(p.Choices, c)
	}
	return text
}

func (p *profile) pick(input string) option {
	n, err := strconv.Atoi(input)
	if err == nil && n > 0 && n <= len(p.Choices) {
		return p.Choices[n-1]
	}
	return option{}
}

func (b *Bot) reply(ctx context.Context, p *profile, input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "/reset" {
		return localization.From(ctx).Text("Управление аккаунтом — /account"), nil
	}
	universities := b.services.Universities
	list, err := universities.GetAll(ctx)
	if err != nil {
		return "", err
	}
	if len(list) == 0 {
		return localization.From(ctx).Text("Пока нет доступных вузов. Попробуйте позже — /start"), nil
	}
	selection := p.pick(input)
	if p.Stage == "university" {
		p.University = selection.ID
	}
	var u domain.University
	var choices []option
	for _, item := range list {
		if item.ID == p.University {
			u = item
		}
		choices = append(choices, option{item.ID, item.Name})
	}
	if u.ID == "" || input == "/change" || (input == "/start" && p.Stage != "ready") {
		*p = profile{}
		return p.menu("university", localization.From(ctx).Text("Выберите вуз. Пришлите его номер.")+"\n/language en · /language ru", choices), nil
	}
	if p.Stage == "university" {
		return p.menu("role", u.Name+localization.From(ctx).Text(" · Выберите роль по номеру."), []option{{"student", localization.From(ctx).Text("Студент")}, {"teacher", localization.From(ctx).Text("Преподаватель")}}), nil
	}
	if p.Stage == "role" {
		if selection.ID == "" {
			return localization.From(ctx).Text("Пришлите 1 для студента или 2 для преподавателя."), nil
		}
		p.Role = selection.ID
		p.Stage = "search"
		p.Choices = nil
		if p.Role == "teacher" {
			return localization.From(ctx).Text("Введите фамилию или ФИО преподавателя."), nil
		}
		return localization.From(ctx).Text("Введите название группы."), nil
	}
	groups := b.services.Groups
	schedule := b.services.Schedule
	if p.Stage == "choice" && selection.ID != "" {
		input = "/today"
		p.Stage = "ready"
		p.Target = selection
		p.Choices = nil
	}
	if p.Stage != "ready" {
		choices = nil
		if p.Role == "teacher" {
			names, err := schedule.FindTeachers(ctx, u.ID, input)
			if err != nil {
				return "", err
			}
			for _, name := range names {
				choices = append(choices, option{name, name})
			}
		} else {
			group, rows, err := catalog.LookupGroup(ctx, groups, u.ID, input)
			if err != nil {
				return "", err
			}
			if group != nil {
				choices = append(choices, option{group.ID, group.Name})
			}
			for _, g := range rows {
				choices = append(choices, option{g.ID, g.Name})
			}
		}
		if len(choices) == 0 {
			p.Stage = "search"
			p.Choices = nil
			return localization.From(ctx).Text("Совпадений нет. Уточните запрос или выберите другой вуз — /change"), nil
		}
		return p.menu("choice", localization.From(ctx).Text("Подтвердите выбор номером или уточните запрос."), choices), nil
	}
	zone, err := time.LoadLocation(u.Timezone)
	if err != nil {
		return localization.From(ctx).Text("У вуза не настроен часовой пояс. Сменить вуз — /change"), nil
	}
	now := time.Now().In(zone)
	previous := p.LastDay
	day, ok := b.requestedDay(ctx, input, now, previous)
	if !ok {
		memory, prompt := previous.Clarify(day, now)
		p.LastDay = memory
		return prompt, nil
	}
	date := now.AddDate(0, 0, day.Offset)
	view, notice, err := groupView(ctx, groups, *p, day.Group)
	if err != nil || notice != "" {
		return notice, err
	}
	if day.Question.Subject != "" {
		names, err := schedule.DisciplineNames(ctx, u.ID)
		if err != nil {
			return "", err
		}
		q, prompt, err := dialogue.CheckSubject(ctx, b.Assistant, "", input, day.Question, names)
		if err != nil || prompt.Text != "" {
			return prompt.Text, err
		}
		day.Question = q
	}
	days, err := dayLessons(ctx, schedule, groups, view, date, day.Question.Until(date))
	if err != nil {
		return "", err
	}
	if days == nil {
		return localization.From(ctx).Text("Расписание недоступно. Выберите другое — /change"), nil
	}
	previous = previous.Repaired(day, now)
	group := ""
	if day.Group != "" && (p.Role != "student" || p.Target.ID != view.Target.ID) {
		group = view.Target.Name
	}
	if day.Question.Specific() {
		answer := day.Question.Answer(days, date, now, view.Role == "teacher")
		p.LastDay = previous.Continue(answer, group, day.Question, now).Observe(input, now)
		return u.Name + " · " + view.Target.Name + " · " + answer.Date.Format("02.01.2006") + "\n" + answer.Text + localization.From(ctx).Text("\n\n/today — сегодня\n/tomorrow — завтра"), nil
	}
	if b.Assistant != nil {
		p.LastDay = previous.Continue(dialogue.Answer{Date: date}, group, day.Question, now).Observe(input, now)
	}
	return dayText(u.Name, &view, date, days[academicdate.NormalizeDate(date)], localization.From(ctx)), nil
}

func dayLessons(ctx context.Context, schedule *scheduling.ScheduleService, groups conversation.Groups, view profile, from, to time.Time) (map[time.Time][]domain.Lesson, error) {
	if view.Role == "teacher" {
		return schedule.GetScheduleForTeacherRange(ctx, view.University, view.Target.Name, from, to)
	}
	g, err := groups.GetActiveGroupByID(ctx, view.Target.ID)
	if err != nil || g == nil || g.UniversityID != view.University {
		return nil, err
	}
	return schedule.GetScheduleForGroupRange(ctx, view.Target.ID, from, to)
}

func dayText(university string, p *profile, date time.Time, lessons []domain.Lesson, languages ...localization.Language) string {
	text := university + " · " + p.Target.Name + " · " + date.Format("02.01.2006")
	if len(lessons) == 0 {
		text += localization.First(languages).Text("\nЗанятий нет.")
	}
	for _, l := range lessons {
		who := l.Teacher
		if p.Role == "teacher" {
			who = l.GroupName
		}
		line := fmt.Sprintf("\n\n%.5s–%.5s  %s", l.TimeStart, l.TimeEnd, l.Subject)
		for _, detail := range []string{who, l.Room} {
			if detail != "" {
				line += " · " + detail
			}
		}
		if l.Subgroup > 0 {
			line += fmt.Sprintf(localization.First(languages).Text(" · подгруппа %d"), l.Subgroup)
		}
		if len([]rune(text+line)) > 3900 {
			text += "\n…"
			break
		}
		text += line
	}
	return text + localization.First(languages).Text("\n\n/today — сегодня\n/tomorrow — завтра\n/change — сменить расписание\n/account — управление аккаунтом")
}
