package assistant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type proposal = conversation.Proposal

func (t *turn) propose(p *proposal, confirm bool) Result {
	t.next = p
	if confirm {
		return say(p.Summary + t.language.Text("\n\nПодтвердить изменения? Ответьте «Подтвердить» или «Отмена»."))
	}
	t.execute = true
	t.reset = p.Primary || p.Teacher != ""
	return Result{Text: t.language.Text("Готово. ") + p.Summary, Changed: p.Sections()}
}

func (t *turn) prepare(ctx context.Context) error {
	p := t.next
	if p.Change != nil && !p.RemoveChange {
		item, err := t.services.Schedule.PreparePersonalChange(ctx, t.acct.Owner, *p.Change)
		if err != nil {
			return err
		}
		t.prepared = item
	}
	if p.Note != nil && !p.RemoveNote {
		item, err := t.services.Schedule.PreparePersonalNote(ctx, t.acct.Owner, *p.Note)
		if err != nil {
			return err
		}
		t.note = item
	}
	return nil
}

func (t *turn) confirm(ctx context.Context) (Result, error) {
	p := t.pending
	if p == nil || t.Ticket != "" && t.ticket != t.Ticket || t.Surface == "mini" && t.Ticket == "" {
		return say(t.language.Text("Нет действующего подтверждения в этом чате.")), nil
	}
	if p.Stamp != t.acct.Stamp {
		return say(t.language.Text("Настройки изменились. Повторите запрос, чтобы проверить новые значения.")), nil
	}
	if p.Teacher != "" {
		names, err := t.services.Schedule.FindTeachers(ctx, p.University, p.Teacher)
		if err != nil {
			return Result{}, err
		}
		found := false
		for _, name := range names {
			if name == p.Teacher {
				found = true
			}
		}
		if !found {
			return say(t.language.Text("Преподаватель больше не найден. Повторите поиск.")), nil
		}
	}
	if p.University != "" {
		ok, err := t.services.Scope.Allows(ctx, p.University)
		if err != nil {
			return Result{}, err
		}
		if !ok {
			return say(restricted), nil
		}
	}
	result := t.propose(p, false)
	if p.Support != "" {
		result.Text = t.language.Text("Обращение отправлено в поддержку.")
	}
	return result, nil
}

func (t *turn) resolveError(err error) (Result, error) {
	if errors.Is(err, domain.ErrSupportRequestBlocked) || errors.Is(err, domain.ErrSupportRequestLimit) {
		return say(t.language.Text("Обращение не отправлено. Проверьте доступ к поддержке и число открытых обращений.")), nil
	}
	return Result{}, err
}

func clockText(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	for _, format := range []string{"15:04", "15.04"} {
		if tm, err := time.Parse(format, v); err == nil {
			return tm.Format("15:04")
		}
	}
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(v, "в "), " утра"))
	for i, s := range strings.Fields("ноль час два три четыре пять шесть семь восемь девять десять одиннадцать двенадцать") {
		if v == s {
			return fmt.Sprintf("%02d:00", i)
		}
	}
	return ""
}
