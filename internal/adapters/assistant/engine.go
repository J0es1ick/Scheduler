package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/application/conversation"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/messenger"
	"github.com/SchedulerTeam/Scheduler/internal/application/scheduling"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type Engine struct {
	Store     conversation.Store
	Parser    dialogue.Parser
	Now       func() time.Time
	PublicURL string
}

type Input struct {
	ChoiceID string `json:"choice_id,omitempty"`
	ID       string `json:"id"`
	Text     string `json:"text"`
	Ticket   string `json:"ticket,omitempty"`
	Target   string `json:"target,omitempty"`
	Date     string `json:"date,omitempty"`
	Lesson   string `json:"lesson,omitempty"`
	Surface  string `json:"-"`
	User     string `json:"-"`
}

type File struct {
	Name string
	Data []byte
}

type Result struct {
	ChoiceID   string           `json:"choice_id,omitempty"`
	Schedule   *SchedulePreview `json:"-"`
	Text       string           `json:"text"`
	Ticket     string           `json:"ticket,omitempty"`
	Changed    []string         `json:"changed,omitempty"`
	Choices    []string         `json:"choices,omitempty"`
	Files      []File           `json:"files,omitempty"`
	University string           `json:"-"`
}

type contextState struct {
	Day                                                             dialogue.DayMemory
	Choice                                                          *choiceList
	University, Target, Lesson, Teacher, Role, Publication, Profile string
}

type turn struct {
	language localization.Language
	*Engine
	Input
	acct           conversation.Account
	services       conversation.Services
	now            time.Time
	channel        string
	memory         contextState
	pending, next  *proposal
	ticket         string
	prepared       *scheduling.PreparedChange
	note           *domain.PersonalNote
	analysis       dialogue.Analysis
	selected       *scheduleChoice
	execute, reset bool
}

func say(text string) Result { return Result{Text: text} }

func (e *Engine) clock() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) Talk(ctx context.Context, in Input) (Result, error) {
	in.Text = localization.From(ctx).AssistantInput(strings.TrimSpace(in.Text))
	uid, err := strconv.ParseInt(in.User, 10, 64)
	if err != nil || uid <= 0 || len(in.ID) > 128 || in.ID == "" || in.Text == "" || !utf8.ValidString(in.Text) || utf8.RuneCountInString(in.Text) > 1024 || strings.ContainsRune(in.Text, 0) {
		return Result{}, dialogue.ErrInvalid
	}
	t := &turn{language: localization.From(ctx), Engine: e, Input: in, now: e.clock(), channel: messenger.Telegram}
	switch in.Surface {
	case "telegram", "mini":
	case "max":
		t.channel = messenger.Max
	default:
		return Result{}, dialogue.ErrInvalid
	}
	t.services = e.Store.Services(t.channel)
	t.acct, err = e.Store.Account(ctx, t.identity())
	if err != nil {
		return Result{}, err
	}
	if !t.acct.Enabled {
		local := *e
		local.Parser = nil
		t.Engine = &local
		if in.ChoiceID == "" {
			switch strings.ToLower(strings.Trim(in.Text, "!?. ")) {
			case "/ai":
				return say(t.language.Text(DisabledMessage)), nil
			case "/today", "/tomorrow", "/week", "/new", "/cancel", "начать заново", "сбросить контекст",
				"конфиденциальность", "/privacy", "отключить обучение", "помогать улучшать scheduler ai",
				"да", "подтверждаю", "подтвердить", "нет", "отмена", "отменить":
			default:
				if in.Surface == "mini" {
					return say(t.language.Text(DisabledMessage)), nil
				}
				return Result{}, nil
			}
		}
	}
	state, err := e.Store.LoadState(ctx, t.acct.ID, in.Surface, t.now)
	if err != nil {
		return Result{}, err
	}
	if state.Memory != nil {
		if err = json.Unmarshal(state.Memory, &t.memory); err != nil {
			return Result{}, err
		}
	}
	if t.memory.Role != t.acct.Role || t.memory.Profile != t.acct.Target {
		t.memory = contextState{}
	}
	t.ticket = state.Ticket
	if state.Proposal != nil {
		if err = json.Unmarshal(state.Proposal, &t.pending); err != nil {
			return Result{}, err
		}
	}
	if !t.acct.Enabled && t.pending != nil && t.pending.Consent == nil {
		t.pending = nil
	}
	if result, ok, err := t.receipt(ctx, e.Store); ok || err != nil {
		return result, err
	}
	if in.Ticket != "" && (t.pending == nil || in.Ticket != t.ticket) {
		return say(t.language.Text("Нет действующего подтверждения в этом чате.")), nil
	}
	if in.ChoiceID != "" && !t.resolveChoice() {
		return say(t.language.Text("Этот список устарел. Повторите запрос.")), nil
	}
	out, err := t.respond(ctx)
	if err != nil || out.Text == "" {
		return out, err
	}
	if t.next != nil && !t.execute {
		out.Ticket = uuid.NewString()
		out.Choices = []string{"Подтвердить", "Отмена"}
		t.next.Stamp = t.acct.Stamp
	} else if len(out.Choices) > 0 && out.Schedule == nil && in.Surface != "max" {
		t.bindChoices(&out)
	}
	if t.execute {
		if err = t.prepare(ctx); err != nil {
			return say(t.language.Text("Не удалось проверить занятие или заметку. Обновите расписание и повторите запрос.")), nil
		}
	}
	result, err := t.commit(ctx, out)
	if errors.Is(err, domain.ErrPersonalConflict) || errors.Is(err, domain.ErrNotFound) {
		return say(t.language.Text("Данные изменились. Проверьте расписание и повторите запрос.")), nil
	}
	if err != nil {
		return t.resolveError(err)
	}
	return result, nil
}

func (t *turn) identity() conversation.Identity {
	return conversation.Identity{Channel: t.channel, User: t.User, Surface: t.Surface}
}

func (t *turn) receipt(ctx context.Context, r conversation.Receipts) (Result, bool, error) {
	raw, err := r.Receipt(ctx, t.acct.ID, t.Surface, t.ID, t.now)
	if err != nil || raw == nil {
		return Result{}, false, err
	}
	var receipt struct {
		Result
		ScopeID string
	}
	if err = json.Unmarshal(raw, &receipt); err != nil {
		return Result{}, false, err
	}
	if receipt.ScopeID != "" {
		allowed, err := r.CatalogContains(ctx, t.channel, receipt.ScopeID)
		if err != nil {
			return Result{}, false, err
		}
		if !allowed {
			return say(restricted), true, nil
		}
	}
	return receipt.Result, true, nil
}

func (t *turn) commit(ctx context.Context, out Result) (Result, error) {
	err := t.Store.WithLockedAccount(ctx, t.identity(), func(tx conversation.Transaction, current conversation.Account) error {
		if r, ok, err := t.receipt(ctx, tx); ok || err != nil {
			out = r
			return err
		}
		if current != t.acct {
			return domain.ErrPersonalConflict
		}
		if err := tx.Advance(ctx); err != nil {
			return err
		}
		if t.execute {
			if t.next.Stamp != "" && t.next.Stamp != current.Stamp {
				return domain.ErrPersonalConflict
			}
			if err := tx.Apply(ctx, *t.next, t.prepared, t.note); err != nil {
				return err
			}
		}
		if err := t.saveState(ctx, tx, out); err != nil {
			return err
		}
		if t.acct.Enabled {
			if err := t.sample(ctx, tx); err != nil {
				return fmt.Errorf("sample: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return out, nil
}

func (t *turn) saveState(ctx context.Context, tx conversation.Transaction, out Result) error {
	var pending, memory []byte
	var err error
	if out.Ticket != "" {
		pending, err = json.Marshal(t.next)
		if err != nil {
			return err
		}
	}
	if err = tx.ReplacePending(ctx, t.reset, out.Ticket, pending, t.now.Add(10*time.Minute)); err != nil {
		return err
	}
	if !t.reset {
		t.memory.Role = t.acct.Role
		t.memory.Profile = t.acct.Target
		if !t.memory.Day.At.IsZero() {
			t.memory.Day.At = t.now
		}
		memory, err = json.Marshal(t.memory)
		if err != nil {
			return err
		}
	}
	if err = tx.SaveMemory(ctx, memory, t.now.Add(dialogue.MemoryTTL)); err != nil {
		return err
	}
	if !t.execute && out.Ticket == "" {
		return nil
	}
	data, err := json.Marshal(struct {
		Result
		ScopeID string
	}{out, t.next.University})
	if err != nil {
		return err
	}
	return tx.SaveReceipt(ctx, t.ID, data, t.now.Add(24*time.Hour))
}
