package assistant

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/catalog"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/academicdate"
	"github.com/SchedulerTeam/Scheduler/internal/domain/searchtext"
)

const restricted = "Расписание вашего вуза временно недоступно в этом мессенджере. Сохранённые данные останутся в профиле."
const intro = "Привет! Я Scheduler AI. Могу найти пары, настроить напоминания или изменить личное расписание. Попробуйте «Что завтра?», «Присылай расписание в 07:00» или «Отмени вторую пару завтра»."

var timePattern = regexp.MustCompile(`(?:^|[^\d])(\d{1,2}:\d\d)(?:[^\d]|$)`)
var minutesPattern = regexp.MustCompile(`(?i)(\d{1,3})\s*мин`)
var subgroupPattern = regexp.MustCompile(`подгрупп[ауы]?\s*(\d{1,2})`)
var refusal = regexp.MustCompile(`(?:^|[^\pL])(не|нет|отмена|передумал[аи]?|никогда|запрещаю|нельзя)(?:[^\pL]|$)`)

type cachedParse dialogue.Analysis

func (a cachedParse) Parse(context.Context, dialogue.Request) (dialogue.Analysis, error) {
	return dialogue.Analysis(a), nil
}

func (t *turn) respond(ctx context.Context) (Result, error) {
	lower := strings.ToLower(t.Text)
	choice := t.memory.Choice
	t.memory.Choice = nil
	command := strings.Trim(lower, "!?. ")
	switch command {
	case "начать заново", "сбросить контекст", "/new":
		t.reset = true
		return say(t.language.Text("Контекст сброшен. Личные данные не изменились.")), nil
	case "отмена", "отменить", "нет", "/cancel":
		t.memory.Day.AwaitSubject = false
		return say(t.language.Text("Отменено. Ничего не изменилось.")), nil
	case "да", "подтверждаю", "подтвердить":
		return t.confirm(ctx)
	case "привет", "приветик", "здравствуй", "здравствуйте", "хай", "ку", "здарова", "добрый день", "что ты умеешь", "помощь", "/ai":
		return say(t.language.Text(intro)), nil
	case "спасибо", "спс", "благодарю":
		return say(t.language.Text("Пожалуйста!")), nil
	case "отключить обучение", "помогать улучшать scheduler ai":
		on := command != "отключить обучение"
		summary := t.language.Text("Участие отключено. Примеры удалены из следующих обучений. Веса действующей модели сохраняются.")
		if on {
			summary = t.language.Text("Проверяющие увидят очищенные запросы вроде «сколько пар завтра». Мы отбираем проблемные запросы и до 1% успешных. Для отзыва напишите «Отключить обучение». Удалим примеры из будущих обучений. Обученные веса сохранятся.")
		}
		return t.propose(&proposal{Consent: &on, Summary: summary}, on), nil
	case "конфиденциальность", "/privacy":
		status := "выключено"
		if t.acct.Consent {
			status = "включено"
		}
		return Result{Text: t.language.Text("Участие в обучении Scheduler AI ") + t.language.Text(status) + ".", Choices: []string{t.language.Text("Помогать улучшать Scheduler AI"), t.language.Text("Отключить обучение")}}, nil
	}
	if !t.acct.Enabled && !strings.HasPrefix(lower, "/") && !(len(strings.Fields(lower)) == 1 && searchtext.LooksLikeGroup(t.Text)) {
		return Result{}, nil
	}
	if strings.HasPrefix(lower, "/") && lower != "/today" && lower != "/tomorrow" && lower != "/week" {
		return Result{}, nil
	}
	if t.acct.Enabled && t.acceptsChoice(choice) {
		n, err := strconv.Atoi(lower)
		if err != nil {
			for i, name := range choice.Options {
				if strings.EqualFold(name, t.Text) {
					n = i + 1
					break
				}
			}
		}
		if n > 0 && n <= len(choice.Options) {
			return t.choose(ctx, *choice, n-1)
		}
	}
	if looksSensitive(lower) {
		return say(t.language.Text("Не отправляйте коды и контактные данные в чат. Для управления доступом откройте настройки аккаунта.")), nil
	}
	if dialogue.OutsideTimetable(t.Text) {
		return say(t.language.Text("Могу проверить расписание, найти перерыв или подсказать, когда закончатся занятия.")), nil
	}
	if t.pending != nil && t.pending.Support != "" && strings.HasPrefix(lower, "исправь описание ") {
		if ok, err := t.services.Scope.Allows(ctx, t.pending.University); err != nil {
			return Result{}, err
		} else if !ok {
			return say(restricted), nil
		}
		heading, _, _ := strings.Cut(t.pending.Support, "\n")
		text := strings.TrimSpace(string([]rune(t.Text)[len([]rune("исправь описание ")):]))
		if text == "" || t.pending.Stamp != t.acct.Stamp {
			return say(t.language.Text("Составьте обращение заново.")), nil
		}
		t.pending.Support = heading + "\n" + text
		t.pending.Summary = t.language.Text("Отправить в поддержку?\n") + t.pending.Support
		return t.propose(t.pending, true), nil
	}
	list, err := t.services.Universities.GetAll(ctx)
	if err != nil {
		return Result{}, err
	}
	aliases, err := t.Store.Dictionary(ctx)
	if err != nil {
		return Result{}, err
	}
	var u domain.University
	uid := t.acct.University
	if t.ChoiceID != "" && choice != nil && choice.Actions && choice.University != "" {
		uid = choice.University
	}
	if uid == "" && len(list) == 1 {
		uid = list[0].ID
	}
	if t.memory.University != "" && t.memory.University != uid {
		if ok, err := t.services.Scope.Allows(ctx, t.memory.University); err != nil {
			return Result{}, err
		} else if !ok {
			t.memory = contextState{}
			return say(restricted), nil
		}
	}
	if t.Target != "" {
		targets, err := t.services.Schedule.PersonalTargets(ctx, t.acct.Owner)
		if err != nil {
			return Result{}, err
		}
		uid = ""
		for _, target := range targets {
			if target.ID == t.Target {
				uid = target.UniversityID
			}
		}
		if uid == "" {
			return say(restricted), nil
		}
	}
	for _, item := range list {
		if item.ID == uid {
			u = item
		}
	}
	if uid != "" && u.ID == "" {
		message := restricted
		if t.channel == "max" && !strings.HasPrefix(t.acct.Owner, "max:") {
			var available bool
			if available, err = t.Store.CatalogContains(ctx, messenger.Telegram, uid); err != nil {
				return Result{}, err
			}
			if available {
				message = t.language.Text("Расписание вашего вуза временно недоступно в MAX. Вы можете продолжить в Telegram.")
			}
		}
		return say(message), nil
	}
	if u.ID != "" {
		if loc, err := time.LoadLocation(u.Timezone); err == nil {
			t.now = t.now.In(loc)
		} else {
			return Result{}, err
		}
	}
	memory := t.memory.Day
	fields := map[string]string{}
	intents := map[string]bool{}
	setup := t.acct.Target == ""
	modelContext := "free"
	if setup {
		modelContext = "setup"
	} else if t.Lesson != "" {
		modelContext = "lesson"
	}
	exactGroup := false
	if match := dialogue.GroupMatch(t.Text); match != nil && match[1] == t.Text {
		exactGroup = true
	}
	cardAction := strings.HasPrefix(lower, "сделать основной ") || strings.HasPrefix(lower, "подписаться ") || strings.HasPrefix(lower, "подробнее ")
	if t.acct.Enabled && !cardAction && !exactGroup && !dialogue.ContainsAny(lower, "сообщи об ошибке", "напиши в поддержку", "сообщить об ошибке", "отправь в поддержку", "создай обращение") && t.Parser != nil && len(strings.Fields(lower)) >= 2 && !strings.HasPrefix(lower, "/") {
		h := memory.HistoryFor(t.now)
		if h != nil {
			h.Evidence = memory.Evidence(t.Text, t.now)
		}
		if !dialogue.UseHistory(lower, modelContext) {
			h = nil
		}
		a, err := t.Parser.Parse(ctx, dialogue.Request{Text: t.Text, Context: modelContext, History: h})
		if err != nil || !a.Valid([]rune(t.Text)) {
			return say(t.language.Text("Распознавание временно недоступно. Ничего не сохранено. Используйте меню или /today.")), nil
		}
		t.analysis = a
		if a.Review == "clarify" {
			return say(dialogue.ReviewPrompt), nil
		}
		if a.Confidence >= dialogue.MinConfidence {
			for _, act := range a.Actions {
				intents[act.Intent] = true
				for _, slot := range act.Slots {
					if a.Conflict != "" {
						continue
					}
					if _, ok := fields[slot.Name]; ok {
						if h != nil && len(a.Actions) == 1 && act.Intent == "schedule" {
							if _, alternatives := memory.Alternatives(t.Text, []rune(t.Text), a); alternatives {
								delete(fields, slot.Name)
								continue
							}
						}
						return say(t.language.Text("Уточните один вариант для каждого параметра.")), nil
					}
					fields[slot.Name] = string([]rune(t.Text)[slot.Start:slot.End])
				}
			}
		}
	}
	explicitUniversity := dictionaryMatch(aliases, lower, "university", "")
	if explicitUniversity == "" {
		explicitUniversity = fields["university"]
	}
	for _, item := range list {
		if strings.Contains(" "+searchtext.TokenKey(lower)+" ", " "+searchtext.TokenKey(item.Name)+" ") {
			explicitUniversity = item.ID
		}
	}
	if explicitUniversity != "" {
		u = domain.University{}
		for _, item := range list {
			if resolveUniversity("", explicitUniversity, []University{{ID: item.ID, Aliases: []string{item.Name, item.FullName}}}) != "" {
				if u.ID != "" {
					return say(t.language.Text("Уточните название вуза.")), nil
				}
				u = item
			}
		}
	}
	if u.ID == "" {
		return say(t.language.Text("Уточните вуз, роль и группу или ФИО. Доступные вузы можно выбрать через /start.")), nil
	}
	loc, err := time.LoadLocation(u.Timezone)
	if err != nil {
		return Result{}, err
	}
	t.now = t.now.In(loc)
	if t.analysis.Origin != nil || t.analysis.Audit != nil {
		if t.memory.University != "" && t.memory.University != u.ID {
			return say(dialogue.ClarifyDay), nil
		}
		return t.scheduleReply(ctx, u, fields, false, false)
	}
	if m := dialogue.GroupMatch(t.Text); m != nil && t.analysis.Relation != "repair" && t.analysis.Conflict == "" {
		fields["group"] = m[1]
	}
	if exactGroup || searchtext.LooksLikeGroup(t.Text) && len(strings.Fields(t.Text)) == 1 && !strings.ContainsAny(t.Text, ":.") {
		fields["group"] = t.Text
	}
	if cardAction {
		for _, prefix := range []string{"сделать основной ", "подписаться ", "подробнее "} {
			if strings.HasPrefix(lower, prefix) {
				fields["group"] = strings.TrimSpace(strings.TrimPrefix(lower, prefix))
			}
		}
	}
	binding := dialogue.ContainsAny(lower, "смени групп", "сменить групп", "переведи меня", "поменяй групп", "сделай основн", "сделать основн", "привяж", "я студент", "я преподавател", "я препод", "зарегистрир", "моя группа", "я из групп", "смени роль", "сменить роль", "я учусь")
	subscribe := strings.HasPrefix(lower, "подписаться") || strings.HasPrefix(lower, "подпиши меня")
	if !t.acct.Enabled && (binding || subscribe || setup) {
		return say(t.language.Text("Scheduler AI выключен. Для изменения профиля используйте /start.")), nil
	}
	if setup && fields["group"] != "" && !dialogue.ContainsAny(lower, "покажи", "расписание", "сколько") {
		binding = true
	}
	daily := dialogue.ContainsAny(lower, "присылай", "присылать", "ежеднев", "каждый день", "отправляй", "рассылку") && dialogue.ContainsAny(lower, "включ", "пришли", "присыл", "шли", "отправляй", "установ", "выключ", "отключ", "настрой", "постав", "смени", "поменяй")
	remind := dialogue.ContainsAny(lower, "напомни", "напоминай", "напоминан") && dialogue.ContainsAny(lower, "напомни", "напоминай", "выключ", "включ", "постав", "отключ", "установ", "настрой")
	personal := dialogue.ContainsAny(strings.ReplaceAll(lower, "сними фильтр", ""), "отмени ", "измени ", "поставь ", "замени ", "перенеси ", "запиши ", "добавь ", "отметь ", "удали ", "сними ", "верни ", "исправь ", "выполнил", "срок ", "задачи ", "задания ", "заметки ")
	if !setup && !cardAction && t.Lesson == "" && t.analysis.Relation != "" && t.analysis.Confidence >= dialogue.MinConfidence && t.analysis.ClearQuestion() {
		if t.analysis.Relation == "recall" || t.analysis.Relation == "detail" {
			remind, personal = false, false
		}
		if t.analysis.Tracking != nil && dialogue.ContainsAny(lower, "верни ", "исправь ") &&
			!dialogue.ContainsAny(lower, "аудитор", "отмен", "задач", "домаш", "замет", "преподавател", "перенос", "удали", "добавь") {
			personal = false
		}
	}
	if (daily || remind) && !dialogue.ContainsAny(lower, "аудитор", "отмени ", "перенеси ", "запиши ", "задач", "задан", "удали ", "заметк") {
		personal = false
	}
	if daily && remind && dialogue.ContainsAny(lower, "выключ", "отключ") {
		return say(t.language.Text("Уточните отдельно настройки ежедневной отправки и напоминаний. Ничего не изменил.")), nil
	}
	support := dialogue.ContainsAny(lower, "сообщи об ошибке", "напиши в поддержку", "сообщить об ошибке", "отправь в поддержку", "создай обращение")
	if dialogue.ContainsAny(lower, "только у меня", "только для меня") {
		support = false
	}
	if refusal.MatchString(lower) && (dialogue.ContainsAny(lower, "меняй", "менять", "сменить", "перевод", "подписывай", "отправляй") || binding || subscribe || daily || remind || personal || support || intents["change_group"] || intents["register"]) {
		return say(t.language.Text("Ничего не изменил.")), nil
	}
	if (support || personal) && (binding || remind || daily || subscribe) || support && personal {
		return say(t.language.Text("Уточните действие отдельно. Пока ничего не изменил.")), nil
	}
	if len(t.analysis.Actions) > 0 && t.analysis.Confidence < dialogue.MinConfidence && (binding || daily || remind || personal || support) {
		return say(t.language.Text("Уточните, что изменить. Пока ничего не сохранено.")), nil
	}
	if (binding || subscribe || daily || remind || support || personal) && strings.Contains(lower, "?") {
		return say(t.language.Text("Вы хотите внести изменение? Напишите просьбу утвердительно.")), nil
	}
	if (daily || remind) && len(t.analysis.Actions) > 0 && (daily && !intents["daily_on"] && !intents["daily_off"] || remind && !intents["reminder"] || intents["unknown"]) {
		return say(t.language.Text("Уточните действие и время уведомления. Настройки не изменены.")), nil
	}
	if binding || subscribe || daily || remind || subgroupPattern.MatchString(lower) && dialogue.ContainsAny(lower, "постав", "выбери", "смени") {
		if setup && !binding {
			return say(t.language.Text("Сначала выберите своё расписание через /start.")), nil
		}
		if binding && !intents["register"] && !intents["change_group"] && len(t.analysis.Actions) > 0 && !strings.HasPrefix(lower, "сделать основной") {
			return say(t.language.Text("Уточните новую привязку. Например, «Я студент ИГХТУ, группа 4/147».")), nil
		}
		if u.ID != t.acct.University && !binding && !subscribe {
			return say(t.language.Text("Выберите вуз основной привязки.")), nil
		}
		p := &proposal{University: u.ID, Primary: binding}
		var lines []string
		if daily {
			v := ""
			if !dialogue.ContainsAny(lower, "отключ", "выключ") {
				if len(timePattern.FindAllStringSubmatch(lower, -1)) > 1 {
					return say(t.language.Text("Укажите одно время отправки.")), nil
				}
				if m := timePattern.FindStringSubmatch(lower); m != nil {
					v = clockText(m[1])
				} else {
					v = clockText(fields["time"])
					if v == "" {
						for _, w := range strings.Fields(lower) {
							if strings.Contains(lower, "в "+w+" утра") {
								v = clockText(w)
							}
						}
					}
				}
				if v == "" {
					return say(t.language.Text("Укажите время ЧЧ:ММ, например 07:00. ") + u.Timezone), nil
				}
				lines = append(lines, t.language.Text("Ежедневно в ")+v+" · "+u.Timezone)
			} else {
				lines = append(lines, t.language.Text("Ежедневная отправка выключена"))
			}
			p.Daily = &v
		}
		if remind {
			n := 0
			if !dialogue.ContainsAny(lower, "выключ", "отключ") {
				n, _ = dialogue.DurationMinutes(fields["minutes"])
				if m := minutesPattern.FindStringSubmatch(lower); m != nil {
					n, _ = strconv.Atoi(m[1])
				}
				if n < 5 || n > 180 {
					return say(t.language.Text("Укажите от 5 до 180 минут до занятия.")), nil
				}
				lines = append(lines, fmt.Sprintf(t.language.Text("Напоминать за %d мин до занятия"), n))
			} else {
				lines = append(lines, t.language.Text("Напоминания выключены"))
			}
			p.Reminder = &n
		}
		if m := subgroupPattern.FindStringSubmatch(lower); m != nil {
			n, _ := strconv.Atoi(m[1])
			if n > 10 || binding || subscribe || t.acct.Role != "student" {
				return say(t.language.Text("Выберите подгруппу основной группы отдельно.")), nil
			}
			p.Subgroup = &n
			lines = append(lines, t.language.Text("Подгруппа ")+m[1])
		}
		if binding || subscribe {
			if t.acct.Role == "teacher" && !dialogue.ContainsAny(lower, "студент") {
				if subscribe || fields["group"] != "" {
					return say(t.language.Text("В роли преподавателя группы доступны только для просмотра.")), nil
				}
			}
			if query := fields["group"]; query != "" {
				group, choices, err := t.group(ctx, u.ID, query)
				if err != nil || group == nil {
					t.offerBinding(choices, p, false, subscribe, lines)
					return choices, err
				}
				p.Group = group.ID
				action := t.language.Text("Подписка на группу ")
				if binding {
					action = t.language.Text("Основная группа студента ")
				}
				lines = append([]string{action + group.Name + " · " + u.Name}, lines...)
			} else if teacher := fields["teacher"]; teacher != "" && binding {
				name, choices, err := t.teacher(ctx, u.ID, teacher)
				if err != nil || name == "" {
					t.offerBinding(choices, p, true, false, lines)
					return choices, err
				}
				p.Teacher = name
				p.Publication, err = t.Store.PublicationRevision(ctx, u.ID)
				if err != nil {
					return Result{}, err
				}
				lines = append([]string{t.language.Text("Преподаватель · ") + name + " · " + u.Name}, lines...)
			} else {
				return say(t.language.Text("Укажите группу студента или ФИО преподавателя и вуз.")), nil
			}
		}
		p.Summary = strings.Join(lines, "\n")
		return t.propose(p, binding || subscribe || p.Subgroup != nil), nil
	}
	if setup && fields["group"] == "" && fields["teacher"] == "" {
		return say(t.language.Text("Напишите роль, вуз и группу или ФИО. Либо откройте /start.")), nil
	}
	if t.selected == nil {
		if title := dictionaryMatch(aliases, t.Text, "subject", u.ID); title != "" {
			fields["dictionary_subject"] = title
			fields["subject"] = title
		}
	}
	return t.scheduleReply(ctx, u, fields, personal, support)
}

func (t *turn) group(ctx context.Context, university, query string) (*domain.Group, Result, error) {
	group, rows, err := catalog.LookupGroup(ctx, t.services.Groups, university, query)
	if err != nil || group != nil {
		return group, Result{}, err
	}
	result := say(t.language.Text("Группа не найдена. Проверьте название."))
	for _, g := range rows[:min(5, len(rows))] {
		result.Choices = append(result.Choices, g.Name)
	}
	if len(rows) > 0 {
		result = numbered(t.language.Text("Уточните группу. Похожие варианты"), result.Choices)
	}
	return nil, result, nil
}

func (t *turn) teacher(ctx context.Context, u, query string) (string, Result, error) {
	names, err := t.services.Schedule.FindTeachers(ctx, u, query)
	if err != nil {
		return "", Result{}, err
	}
	for _, name := range names {
		if searchtext.TokenKey(name) == searchtext.TokenKey(query) {
			return name, Result{}, nil
		}
	}
	if len(names) == 1 {
		return names[0], Result{}, nil
	}
	if len(names) == 0 {
		return "", say(t.language.Text("Преподаватель не найден. Уточните фамилию или вуз.")), nil
	}
	return "", numbered(t.language.Text("Уточните ФИО"), names[:min(len(names), 5)]), nil
}

func requestDate(text string, now time.Time) (time.Time, bool) {
	if offset, ok := dialogue.DateOffset(text, now); ok {
		return academicdate.NormalizeDate(now.AddDate(0, 0, offset)), true
	}
	words := strings.Fields(text)
	for i, word := range words {
		width := 1
		switch strings.Trim(word, "?!,.") {
		case "через", "на", "в", "во", "за", "по", "для":
			width = 3
		case "следующий", "следующую", "следующее", "этот", "эту", "это", "прошлый", "прошлую", "прошлое":
			width = 2
		}
		for size := min(width, len(words)-i); size > 0; size-- {
			part := strings.Trim(strings.Join(words[i:i+size], " "), "?!,.")
			if offset, ok := dialogue.DateOffset(part, now); ok {
				return academicdate.NormalizeDate(now.AddDate(0, 0, offset)), true
			}
		}
	}
	return academicdate.NormalizeDate(now), false
}
