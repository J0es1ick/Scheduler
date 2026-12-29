package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
)

var editRoom = regexp.MustCompile(`(?i)(?:поставь|здесь|аудитори[яюи]|ауд\.?|в|на)\s+(?:аудитори[ию]\s+)?([а-яa-z]?-?\d{2,4}[а-яa-z]?)(?:-й|-ю)?(?:[,\s.!?]|$)`)
var editTimes = regexp.MustCompile(`(\d{1,2}:\d\d)\s*(?:до|[–—-])\s*(\d{1,2}:\d\d)`)
var noteBody = regexp.MustCompile(`(?i)(?:запиши|добавь|исправь текст|замени текст|измени задание)\s*(?:к (?:нему|ней)\s*)?(?:задание|заметку|дз|домашку)?\s*[:—-]?\s*(.+)$`)
var due = regexp.MustCompile(`(?i)(?:срок|до|к)\s+(\d{4}-\d\d-\d\d|\d\d\.\d\d\.\d{4}|завтра|послезавтра|сегодня)$`)
var repeatDates = regexp.MustCompile(`\d{4}-\d\d-\d\d`)

func (t *turn) lessonReply(ctx context.Context, target domain.PersonalTarget, date time.Time, lesson string, index int, f map[string]string, personal, support bool) (Result, error) {
	lower := strings.ToLower(t.Text)
	schedule, err := t.services.Schedule.PersonalSchedule(ctx, t.acct.Owner, target.ID, date, date)
	if err != nil {
		return Result{}, err
	}
	if t.memory.Lesson != "" && lesson == t.memory.Lesson && t.memory.Publication != schedule.Publication {
		return say(t.language.Text("Публикация обновилась. Выберите занятие заново.")), nil
	}
	items := schedule.Days[0].Lessons
	if len(items) == 0 {
		return say(t.language.Text("В этот день занятий нет. Выберите другую дату.")), nil
	}
	var selected []scheduling.PersonalLesson
	for i, l := range items {
		switch {
		case index > 0:
			if i+1 == index {
				selected = append(selected, l)
			}
		case lesson != "":
			if l.Original.ID == lesson || l.Original.PersonalKey == lesson {
				selected = append(selected, l)
			}
		case f["dictionary_subject"] != "":
			if searchtext.TokenKey(l.Lesson.Subject) == searchtext.TokenKey(f["dictionary_subject"]) {
				selected = append(selected, l)
			}
		default:
			subject := searchtext.TokenKey(l.Lesson.Subject)
			if len(items) == 1 || strings.Contains(searchtext.TokenKey(lower), subject) || f["subject"] != "" && strings.Contains(subject, searchtext.TokenKey(f["subject"])) || dialogue.ContainsAny(lower, "матан") && dialogue.ContainsAny(subject, "математический анализ", "матан") {
				selected = append(selected, l)
			}
		}
	}
	if len(selected) != 1 {
		text := t.language.Text("Уточните занятие и повторите просьбу с его номером.")
		for i, l := range items {
			text += fmt.Sprintf("\n%d. %.5s · %s", i+1, l.Lesson.TimeStart, l.Lesson.Subject)
		}
		return say(text), nil
	}
	item := selected[0]
	l := item.Lesson
	day := date.Format(time.DateOnly)
	key := item.Original.PersonalKey
	if key == "" {
		key = item.Original.ID
	}
	t.memory = contextState{University: target.UniversityID, Day: dialogue.RememberDay("", date, t.now), Target: target.ID, Lesson: key, Publication: schedule.Publication}
	title := fmt.Sprintf("%s · %s · %s · %.5s–%.5s · %s", target.UniversityName, target.Name, date.Format("02.01.2006"), l.TimeStart, l.TimeEnd, l.Subject)
	p := &proposal{University: target.UniversityID, Publication: schedule.Publication, Summary: title}
	if support {
		p.Support = title + "\n" + t.Text
		p.Summary = t.language.Text("Отправить в поддержку?\n") + p.Support + t.language.Text("\n\nЧтобы заменить описание, напишите «Исправь описание …».")
		return t.propose(p, true), nil
	}
	if !personal {
		text := title + "\n" + l.Room + " · " + l.Teacher
		if item.Cancelled {
			text += t.language.Text("\nОтменено в личном расписании")
		}
		return say(text), nil
	}
	c := scheduling.PersonalChangeInput{TargetID: target.ID, LessonID: key, Date: day, Scope: "day", Publication: &schedule.Publication}
	if dialogue.ContainsAny(lower, "до конца семестра", "все повторы", "всех повторах", "каждую неделю", "на повторы") {
		if !item.CanRepeat {
			return say(t.language.Text("Повторы не подтверждены. Можно изменить одну дату.")), nil
		}
		c.Scope = "semester"
		var dates []string
		for _, rep := range item.Repeats {
			dates = append(dates, rep.Date)
		}
		if dialogue.ContainsAny(lower, "на повторы ") {
			if requested := repeatDates.FindAllString(lower, -1); len(requested) > 0 {
				c.Scope = "selected"
				dates = requested
				c.Dates = dates
			}
		}
		p.Summary += t.language.Text("\nДаты — ") + strings.Join(dates, ", ")
	}
	for _, change := range item.Changes {
		if change.Scope == c.Scope && change.ValidFrom.Format(time.DateOnly) == day {
			c.ID = change.ID
			c.Version = change.Version
			c.Cancelled = change.Cancelled
			if err = json.Unmarshal(change.Patch, &c.Patch); err != nil {
				return Result{}, err
			}
		}
	}
	edit := false
	part := lower
	if j := noteBody.FindStringIndex(t.Text); j != nil {
		part = strings.ToLower(t.Text[:j[0]])
	}
	if dialogue.ContainsAny(part, "сними правку", "верни исходн", "верни пару") {
		if len(item.Changes) != 1 {
			return say(t.language.Text("Выберите конкретную правку в личном расписании.")), nil
		}
		old := item.Changes[0]
		c.ID = old.ID
		c.Version = old.Version
		p.RemoveChange = true
		edit = true
		p.Summary += t.language.Text("\nСнять правку за период ") + old.ValidFrom.Format(time.DateOnly) + " — " + old.ValidTo.Format(time.DateOnly)
	} else if dialogue.ContainsAny(part, "отмени ") {
		c.Cancelled = true
		edit = true
		p.Summary += t.language.Text("\nОтменить только у вас")
	} else {
		room := f["room"]
		if match := editRoom.FindStringSubmatch(part); match != nil {
			room = strings.ToUpper(match[1])
		}
		if room != "" {
			p.Summary += t.language.Text("\nАудитория ") + l.Room + " → " + room
			c.Patch.Room = &room
			edit = true
		}
		if match := editTimes.FindStringSubmatch(part); match != nil {
			start, end := clockText(match[1]), clockText(match[2])
			if start == "" || end <= start {
				return say(t.language.Text("Проверьте время начала и окончания.")), nil
			}
			c.Patch.TimeStart = &start
			c.Patch.TimeEnd = &end
			p.Summary += t.language.Text("\nВремя → ") + start + "–" + end
			edit = true
		}
		for _, kind := range []string{t.language.Text("преподавателя"), "дисциплину", "название", "тип"} {
			_, value, ok := strings.Cut(part, kind+" на ")
			if !ok {
				continue
			}
			value = strings.TrimSpace(value)
			if value == "" {
				return say(t.language.Text("Уточните новое значение.")), nil
			}
			switch kind {
			case "преподавателя":
				name, choice, err := t.teacher(ctx, target.UniversityID, value)
				if err != nil || name == "" {
					return choice, err
				}
				value = name
				c.Patch.Teacher = &name
			case "дисциплину", "название":
				v := []rune(t.Text)
				i := len([]rune(part)) - len([]rune(value))
				value = string(v[i : i+len([]rune(value))])
				c.Patch.Subject = &value
			case "тип":
				v := map[string]domain.LessonType{"лекцию": domain.LessonTypeLecture, "практику": domain.LessonTypePractice, t.language.Text("лабораторную"): domain.LessonTypeLab, "семинар": domain.LessonTypeSeminar, "экзамен": domain.LessonTypeExam, "зачёт": domain.LessonTypeCredit, t.language.Text("консультацию"): domain.LessonTypeConsultation}[value]
				if v == "" {
					return say(t.language.Text("Уточните тип занятия.")), nil
				}
				c.Patch.Type = &v
			}
			edit = true
			p.Summary += "\n" + kind + " → " + value
		}
	}
	if edit {
		p.Change = &c
	}
	match := noteBody.FindStringSubmatch(t.Text)
	if match != nil || dialogue.ContainsAny(lower, "задани", "заметк", "срок", "выполнил", "задачи ") {
		n := scheduling.PersonalNoteInput{TargetID: target.ID, LessonID: key, Date: day}
		if match == nil || dialogue.ContainsAny(lower, "исправь текст", "замени текст", "измени задание") {
			notes, err := t.services.Schedule.PersonalNotes(ctx, t.acct.Owner)
			if err != nil {
				return Result{}, err
			}
			var candidates []scheduling.PersonalNoteView
			for _, v := range notes {
				if v.TargetID == target.ID && v.CurrentDate == day && (v.CurrentLessonID == item.Original.ID || v.CurrentLessonID == key) {
					candidates = append(candidates, v)
				}
			}
			if len(candidates) == 0 {
				return say(t.language.Text("Не нашёл задания к этой паре. Проверьте привязку заметки.")), nil
			}
			if match == nil && !dialogue.ContainsAny(lower, "удали", "выполнил", "отметь", "срок") {
				text := title
				for _, v := range candidates {
					text += "\n• " + v.Body
				}
				return say(text), nil
			}
			if len(candidates) > 1 {
				var named []scheduling.PersonalNoteView
				for _, v := range candidates {
					if strings.Contains(lower, strings.ToLower(v.Body)) {
						named = append(named, v)
					}
				}
				if len(named) != 1 {
					return say(t.language.Text("У этой пары несколько заданий. Укажите текст нужного задания.")), nil
				}
				candidates = named
			}
			v := candidates[0]
			n.ID = v.ID
			n.Version = v.Version
			n.Body = v.Body
			n.Completed = v.Completed
			if v.DueDate != nil {
				n.DueDate = v.DueDate.Format(time.DateOnly)
			}
			if dialogue.ContainsAny(lower, "удали") {
				p.RemoveNote = true
				p.Summary += t.language.Text("\nУдалить задание")
			} else if dialogue.ContainsAny(lower, "отметь", "выполнил") {
				n.Completed = true
				p.Summary += t.language.Text("\nОтметить выполненным")
			}
		}
		if match != nil {
			n.Body = strings.TrimSpace(match[1])
		}
		if end := due.FindStringSubmatch(lower); end != nil {
			d, err := time.Parse(time.DateOnly, end[1])
			if err != nil {
				var ok bool
				d, ok = requestDate(end[1], t.now)
				if !ok {
					return say(t.language.Text("Уточните срок задания.")), nil
				}
			}
			n.DueDate = d.Format(time.DateOnly)
			n.Body = strings.TrimSpace(due.ReplaceAllString(n.Body, ""))
		}
		if n.Body == "" {
			return say(t.language.Text("Напишите текст задания.")), nil
		}
		p.Note = &n
		p.Summary += t.language.Text("\nЗадание — ") + n.Body
		if n.DueDate != "" {
			p.Summary += t.language.Text("\nСрок — ") + n.DueDate
		}
	}
	if p.Note == nil && p.Change == nil {
		return say(t.language.Text("Уточните изменение. Например, «Поставь здесь 305-ю» или «Запиши задание: задачи 5 и 6».")), nil
	}
	return t.propose(p, true), nil
}
