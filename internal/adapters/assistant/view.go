package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/scheduleview"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue/discipline"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/academicdate"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
)

var ordinals = regexp.MustCompile(`(?:^|\s)(перв|втор|трет|четв[её]рт|пят|шест|седьм|восьм|[1-8])(?:[а-яё-]*)\s+(?:пар|занят)`)
var roomQuery = regexp.MustCompile(`(?i)(?:аудитори[ияю]|ауд\.?|кабинет[еа]?)\s*([а-яa-z]?-?\d{2,4}[а-яa-z]?)`)
var fioQuery = regexp.MustCompile(`(?i)(?:расписание\s+(?:преподавателя\s+)?|(?:пары|занятия)\s+у\s+)([а-яё]{3,}(?:-[а-яё]+)?(?:\s+[а-яё](?:\.\s*|\s+)[а-яё]\.?)?)(?:\s+(.+))?$`)

func teacherInRequest(text string, now time.Time) string {
	match := fioQuery.FindStringSubmatch(strings.Trim(strings.ToLower(text), " ?!."))
	if match == nil {
		return ""
	}
	name, tail := match[1], match[2]
	if _, isDate := dialogue.DateOffset(name, now); isDate || dialogue.ContainsAny(name, "недел", "месяц") {
		return ""
	}
	switch name {
	case "меня", "нас", "группы", "моей", "всех", "мое", "моё", "моих", "пар", "занятий", "преподавателя", "через", "для":
		return ""
	}
	if tail != "" {
		if _, ok := dialogue.DateOffset(tail, now); !ok && !dialogue.ContainsAny(tail, "недел", "месяц") {
			return ""
		}
	}
	return name
}

func ordinal(lower string) int {
	m := ordinals.FindStringSubmatch(lower)
	if m == nil {
		return 0
	}
	if n, err := strconv.Atoi(m[1]); err == nil {
		return n
	}
	for i, s := range strings.Fields("перв втор трет четверт пят шест седьм восьм") {
		if strings.ReplaceAll(m[1], "ё", "е") == s {
			return i + 1
		}
	}
	return 0
}

type SchedulePreview struct {
	Target domain.PersonalTarget
	Days   []scheduleview.Day
}

func (t *turn) scheduleReply(ctx context.Context, u domain.University, f map[string]string, personal, support bool) (Result, error) {
	lower := strings.ToLower(t.Text)
	date, explicit := requestDate(strings.TrimPrefix(lower, "/"), t.now)
	if lower == "/tomorrow" {
		date = academicdate.NormalizeDate(t.now.AddDate(0, 0, 1))
		explicit = true
	}
	m := t.memory.Day
	if t.memory.University != "" && t.memory.University != u.ID {
		m = dialogue.DayMemory{}
	}
	nextRequest, continuation := m.FollowUp(t.Text, t.now)
	continuation = continuation && !personal && !support && !dialogue.ContainsAny(lower, "по парам", "покажи расписание")
	if !continuation && searchtext.IsGroupNumber(lower) && t.Lesson == "" && t.Target == "" {
		f["group"] = lower
	} else if v, err := strconv.Atoi(lower); err == nil && !continuation {
		if v < -7 || v > 7 {
			return say(t.language.Text("Это номер группы или аудитории? Уточните запрос.")), nil
		}
		date = academicdate.NormalizeDate(t.now.AddDate(0, 0, v))
		explicit = true
	}
	if t.Date != "" && !explicit {
		d, err := time.Parse(time.DateOnly, t.Date)
		if err != nil {
			return Result{}, dialogue.ErrInvalid
		}
		date = d
		explicit = true
	}
	lessonDetail := t.memory.Lesson != "" && m.Active(t.now) && !explicit && !personal && !support &&
		(t.Target == "" || t.Target == t.memory.Target) && dialogue.AsksAboutLesson(dialogue.ReplyText(t.Text))
	follow := lessonDetail || strings.HasPrefix(lower, "а ") || dialogue.ContainsAny(lower, "здесь", "там ", "её ", "ее ", "эту пару", "к ней", "к нему", "подробнее")
	if !explicit && m.Active(t.now) && (follow || f["group"] != "" || personal || support) {
		if d, err := time.Parse(time.DateOnly, m.Date); err == nil {
			date = d
		}
	}
	if !personal && !support && f["subject"] == "" && discipline.Standalone(u.ID, t.Text) {
		f["subject"] = t.Text
	}
	query := dialogue.DayQuery{}
	recognized := false
	if t.analysis.Origin != nil || t.analysis.Audit != nil {
		continuation = false
	}
	if continuation && !lessonDetail {
		query, recognized = nextRequest.Resolve(t.now, m)
	} else if !lessonDetail && len(t.analysis.Actions) > 0 {
		if req, ok := m.Parse(ctx, cachedParse(t.analysis), t.Text, t.now); ok {
			query, recognized = req.Resolve(t.now, m)
		}
	}
	if t.selected != nil {
		query = dialogue.DayQuery{Question: t.selected.Question, Group: t.selected.Group}
		recognized = true
	}
	if !recognized && query.Pending != "" && !personal && !support && f["teacher"] == "" {
		next, prompt := m.Clarify(query, t.now)
		t.memory.Day = next
		return say(prompt), nil
	}
	if recognized && !personal && !support {
		if t.analysis.Origin != nil || t.analysis.Audit != nil {
			explicit = false
			f["group"] = query.Group
			f["subject"] = query.Question.Subject
			follow = false
		}
		if !explicit || t.Date == "" && (f["date"] != "" || t.analysis.Tracking != nil || continuation) {
			date = academicdate.NormalizeDate(t.now.AddDate(0, 0, query.Offset))
		}
		if f["group"] == "" || t.analysis.Tracking != nil || query.Group != "" && (continuation || t.analysis.Relation == "repair") {
			f["group"] = query.Group
		}
		if t.analysis.Tracking != nil && (t.analysis.Tracking.Group == "reset" || query.Group == "" && m.Group != "") {
			follow = false
		}
	}
	if dialogue.ContainsAny(lower, "чо по парам", "что по парам", "че по парам", "чё по парам") {
		query.Question = dialogue.Question{}
		recognized = true
	}
	if t.analysis.Conflict != "" && !recognized {
		return say(t.language.Text("Вижу разные варианты. Уточните группу и дату.")), nil
	}
	group := f["group"]
	if t.Lesson != "" && (personal || support) {
		if dialogue.GroupMatch(t.Text) != nil {
			return say(t.language.Text("Снимите выбор занятия перед сменой группы.")), nil
		}
		group = ""
	}
	if !personal && !support && f["teacher"] == "" && group == "" && f["subject"] == "" && query.Question.Subject == "" {
		f["teacher"] = teacherInRequest(lower, t.now)
	}
	targets, err := t.services.Schedule.PersonalTargets(ctx, t.acct.Owner)
	if err != nil {
		return Result{}, err
	}
	targetID := t.Target
	if targetID == "" {
		targetID = t.acct.Target
		if (follow || personal || support) && t.memory.University == u.ID && t.memory.Target != "" && !dialogue.ContainsAny(lower, "мою", "мои ", "у меня") {
			targetID = t.memory.Target
		}
	}
	format := ""
	for _, v := range []string{"png", "ics", "csv", "json"} {
		if dialogue.ContainsAny(lower, v) {
			format = v
		}
	}
	if dialogue.ContainsAny(lower, "для календар", "в календар", "для импорт") {
		format = "ics"
	}
	if format == "" && dialogue.ContainsAny(lower, "экспорт", "файлом", "скачат") {
		return say(t.language.Text("Выберите формат файла — PNG, ICS, CSV или JSON.")), nil
	}
	days := 1
	if dialogue.ContainsAny(lower, "недел", "/week") {
		days = 7
		if dialogue.ContainsAny(lower, "две", "2 недел") {
			days = 14
		}
		if dialogue.ContainsAny(lower, "следующ", "эту недел") {
			d := (int(t.now.Weekday()) + 6) % 7
			if dialogue.ContainsAny(lower, "следующ") {
				d -= 7
			}
			date = academicdate.NormalizeDate(t.now.AddDate(0, 0, -d))
		}
	}
	if dialogue.ContainsAny(lower, "месяц") {
		date = time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, time.UTC)
		if dialogue.ContainsAny(lower, "следующ") {
			date = date.AddDate(0, 1, 0)
		}
		days = date.AddDate(0, 1, -1).Day()
	}
	pick := scheduleChoice{Question: query.Question, Target: t.Target, Days: days, Format: format}
	if f["subject"] != "" && pick.Question.Subject == "" {
		pick.Question.Subject = f["subject"]
	}
	if t.selected != nil {
		days, format = t.selected.Days, t.selected.Format
	}
	var target domain.PersonalTarget
	if group != "" {
		g, choices, err := t.group(ctx, u.ID, group)
		if err != nil || g == nil {
			if err == nil && group == lower && searchtext.IsGroupNumber(lower) && len(choices.Choices) == 0 {
				return say(t.language.Text("Это номер группы или аудитории? Уточните запрос.")), nil
			}
			if !personal && !support {
				t.offerSchedule(u.ID, choices, false, date, pick)
			}
			return choices, err
		}
		targetID = g.ID
		target = domain.PersonalTarget{ID: g.ID, UniversityID: u.ID, Name: g.Name, Role: domain.RoleStudent}
	}
	own := false
	for _, item := range targets {
		if item.ID == targetID && item.UniversityID == u.ID {
			target = item
			own = true
			break
		}
	}
	teacher := f["teacher"]
	if teacher == "" && follow && group == "" && !dialogue.ContainsAny(lower, "у меня", "мои ") {
		teacher = t.memory.Teacher
	}
	if teacher != "" && !personal && !support {
		name, choices, err := t.teacher(ctx, u.ID, teacher)
		if err != nil || name == "" {
			t.offerSchedule(u.ID, choices, true, date, pick)
			return choices, err
		}
		if target.Role != domain.RoleTeacher || target.Name != name {
			own = false
			target = domain.PersonalTarget{Name: name, Role: domain.RoleTeacher, UniversityID: u.ID}
		}
	}
	room := ""
	if t.selected != nil && t.selected.Room != "" {
		room = t.selected.Room
		own = false
		target = domain.PersonalTarget{Name: t.language.Text("Аудитория ") + room}
	}
	if match := roomQuery.FindStringSubmatch(lower); match != nil && !personal && !support {
		if dialogue.ContainsAny(lower, "друг", "перенесли", "вместо", "теперь") {
			return say(t.language.Text("Изменить аудиторию только у вас или сообщить в поддержку?")), nil
		}
		room = match[1]
		own = false
		target = domain.PersonalTarget{Name: t.language.Text("Аудитория ") + room}
	}
	if target.Name == "" {
		return say(t.language.Text("Расписание недоступно. Проверьте привязку через /start.")), nil
	}
	info := dialogue.ContainsAny(lower, "источник", "обновлял", "актуаль", "подробнее")
	if info {
		fresh, err := t.services.Universities.GetSourceFreshness(ctx, u.ID)
		if err != nil {
			return Result{}, err
		}
		text := u.Name + " · " + target.Name + "\n" + u.ScheduleURL
		if fresh != nil && fresh.LastSuccess != nil {
			text += t.language.Text("\nОпубликовано ") + fresh.LastSuccess.In(t.now.Location()).Format("02.01.2006 15:04")
		} else {
			text += t.language.Text("\nДата публикации неизвестна")
		}
		attempt, err := t.Store.LastAttempt(ctx, u.ID)
		if err != nil {
			return Result{}, err
		}
		if attempt != nil {
			text += t.language.Text("\nПоследняя попытка ") + attempt.In(t.now.Location()).Format("02.01.2006 15:04")
		}
		return say(text), nil
	}
	lesson := t.Lesson
	if lesson == "" && (follow || personal || support) && !explicit && t.memory.Target == target.ID {
		lesson = t.memory.Lesson
	}
	index := ordinal(lower)
	if recognized && !personal && !support && (query.Question.LessonAt != "" || index == 1 && query.Question.Kind == "first") {
		index, lesson = 0, ""
	}
	if explicit && index > 0 {
		lesson = ""
	}
	if dialogue.ContainsAny(lower, "другой аудитории", "другой аудит.", "перенесли") && !personal && !support {
		return say(t.language.Text("Исправить только у вас или сообщить об ошибке в поддержку?")), nil
	}
	if query.Question.LessonAt == "" && lesson == "" && index == 0 && dialogue.ContainsAny(lower, "здесь", "к ней", "к нему", "её ведёт", "ее ведет") && !explicit && f["subject"] == "" {
		return say(t.language.Text("Уточните занятие и дату.")), nil
	}
	if personal || support || index > 0 || lesson != "" || t.Lesson != "" {
		if !own {
			return say(t.language.Text("Выберите занятие из своего расписания.")), nil
		}
		return t.lessonReply(ctx, target, date, lesson, index, f, personal, support)
	}
	if !recognized && f["subject"] == "" && group == "" && teacher == "" && room == "" && !explicit && days == 1 && format == "" && !dialogue.ContainsAny(lower, "расписание", "пары", "парам", "занятия", "/today", "/tomorrow") {
		if t.Surface == "telegram" {
			return Result{}, nil
		}
		return say(t.language.Text("Уточните запрос. Например, «Сколько пар завтра?»")), nil
	}
	q := query.Question
	if t.selected != nil {
		m.AwaitSubject = false
	} else if f["subject"] != "" && teacher == "" && f["subject"] != q.Subject {
		q.Subject, q.Catalog = f["subject"], false
	}
	if t.selected == nil && teacher == "" && room == "" && t.analysis.Conflict == "" && t.analysis.Origin == nil && t.analysis.Audit == nil {
		q = m.SubjectHint(q, t.Text, t.now)
		if title := f["dictionary_subject"]; title != "" && q.Kind != "gaps" && q.Kind != "lunch" {
			q.Subject, q.Catalog = title, true
			m.AwaitSubject = false
		}
	}
	until := date.AddDate(0, 0, days-1)
	if days == 1 && q.Specific() && format == "" {
		until = q.Until(date)
	}
	data := map[time.Time][]domain.Lesson{}
	if own {
		var agenda *scheduling.PersonalAgenda
		agenda, err = t.services.Schedule.PersonalAgenda(ctx, t.acct.Owner, target.ID, date, until)
		if err == nil {
			for _, d := range agenda.Days {
				at, _ := time.Parse(time.DateOnly, d.Date)
				for _, item := range d.Lessons {
					if !item.Cancelled {
						data[at] = append(data[at], item.Lesson)
					}
				}
			}
		}
	} else if room != "" {
		data, err = t.services.Schedule.GetScheduleForRoomRange(ctx, u.ID, room, date, until)
	} else if target.Role == domain.RoleTeacher {
		data, err = t.services.Schedule.GetScheduleForTeacherRange(ctx, u.ID, target.Name, date, until)
	} else {
		data, err = t.services.Schedule.GetScheduleForGroupRange(ctx, target.ID, date, until)
	}
	if err != nil {
		return Result{}, err
	}
	if q.Subject != "" {
		names, err := t.services.Schedule.DisciplineNames(ctx, u.ID)
		if err != nil {
			return Result{}, err
		}
		var prompt dialogue.Prompt
		var scheduled []string
		if days == 1 && format == "" {
			scheduled = dialogue.ScheduledSubjects(data, date)
		}
		q, prompt, err = m.VerifySchedule(ctx, t.Parser, t.analysis.Version, t.Text, q, names, scheduled, u.ID)
		if err != nil {
			return Result{}, err
		}
		if prompt.Text != "" {
			t.memory.Day.AwaitSubject = m.AwaitSubject
			if len(prompt.Choices) > 0 {
				pick := &scheduleChoice{Question: q, Target: target.ID, Group: group, Teacher: teacher, Room: room, Days: days, Format: format}
				pick.Question.Subject = ""
				t.memory.Choice = &choiceList{Subject: pick, University: u.ID, Surface: t.Surface, Options: prompt.Choices, Date: date.Format(time.DateOnly), Stamp: t.acct.Stamp}
			}
			return promptResult(prompt), nil
		}
	}
	query.Question = q
	m = m.Repaired(query, t.now)
	heading := u.Name + " · " + target.Name
	t.memory = contextState{University: u.ID, Target: target.ID}
	if !own && target.Role == domain.RoleTeacher {
		t.memory.Teacher = target.Name
	}
	if target.Primary {
		group = ""
	} else if target.Role == domain.RoleStudent {
		group = target.Name
	}
	if q.Catalog {
		heading += " · " + q.Subject
	}
	if days == 1 && format == "" && q.Specific() {
		answer := q.Answer(data, date, t.now, target.Role == domain.RoleTeacher)
		t.memory.Day = m.Continue(answer, group, q, t.now).Observe(t.Text, t.now)
		return say(heading + " · " + answer.Date.Format("02.01.2006") + "\n" + answer.Text), nil
	}
	t.memory.Day = m.Continue(dialogue.Answer{Date: date}, group, dialogue.Question{Subject: q.Subject, Catalog: q.Catalog}, t.now).Observe(t.Text, t.now)
	request := scheduleview.Request{Language: t.language, University: u.Name, Group: target.Name, From: date, Days: days, ShowGroupNames: target.Role == domain.RoleTeacher || room != ""}
	for i := 0; i < days; i++ {
		d := date.AddDate(0, 0, i)
		lessons := data[d]
		if q.Subject != "" {
			var filtered []domain.Lesson
			for _, l := range lessons {
				if q.MatchesSubject(l.Subject) {
					filtered = append(filtered, l)
				}
			}
			lessons = filtered
		}
		request.Schedule = append(request.Schedule, scheduleview.Day{Date: d, Lessons: lessons})
	}
	if format != "" {
		request.From = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, t.now.Location())
		out, err := export(ctx, request, format)
		out.University = u.ID
		return out, err
	}
	if q.Catalog {
		request.Group += " · " + q.Subject
	}
	out := say(render(request))
	if t.Surface == "telegram" && room == "" && q.Subject == "" && (days == 1 || days == 7 || days == 14) {
		target.UniversityName = u.Name
		out.Schedule = &SchedulePreview{Target: target, Days: request.Schedule}
	}
	if group != "" || target.Primary && f["group"] != "" {
		if t.acct.Role == "student" && !target.Primary {
			if !own {
				out.Choices = append(out.Choices, t.language.Text("Подписаться ")+target.Name)
			}
			out.Choices = append(out.Choices, t.language.Text("Сделать основной ")+target.Name)
		}
		out.Choices = append(out.Choices, t.language.Text("Подробнее ")+target.Name)
	}
	return out, nil
}

func render(req scheduleview.Request) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s", req.University, req.Group)
	for _, day := range req.Schedule {
		fmt.Fprintf(&b, "\n\n%s", day.Date.Format("02.01.2006"))
		if len(day.Lessons) == 0 {
			b.WriteString(req.Language.Text("\nЗанятий нет."))
		}
		for _, l := range day.Lessons {
			who := l.Teacher
			if req.ShowGroupNames {
				who = l.GroupName
			}
			fmt.Fprintf(&b, "\n%.5s–%.5s · %s", l.TimeStart, l.TimeEnd, l.Subject)
			for _, v := range []string{l.Room, who} {
				if v != "" {
					b.WriteString(" · " + v)
				}
			}
		}
	}
	return b.String()
}

func export(ctx context.Context, r scheduleview.Request, format string) (Result, error) {
	result := say("Ваше расписание · " + strings.ToUpper(format))
	for i := 0; i < r.Days; {
		part := r
		part.From = r.From.AddDate(0, 0, i)
		part.Days = r.Days - i
		if format == "png" {
			part.Days = min(7, part.Days)
		}
		part.Schedule = r.Schedule[i : i+part.Days]
		var data []byte
		var err error
		switch format {
		case "png":
			data, err = scheduleview.RenderPNGContext(ctx, part)
		case "json":
			data, err = scheduleview.RenderJSON(part)
		case "csv":
			data, err = scheduleview.RenderCSV(part)
		case "ics":
			data, err = scheduleview.RenderICS(part)
		default:
			return Result{}, dialogue.ErrInvalid
		}
		if err != nil {
			return Result{}, err
		}
		result.Files = append(result.Files, File{Name: "scheduler-" + part.From.Format(time.DateOnly) + "." + format, Data: data})
		i += part.Days
	}
	return result, nil
}
