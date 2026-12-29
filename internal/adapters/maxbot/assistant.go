package maxbot

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/assistant"
	"github.com/SchedulerTeam/Scheduler/internal/application/maxchannel"
)

func (b *Bot) engine() *assistant.Engine {
	u, _ := url.Parse(b.webhook)
	return &assistant.Engine{Store: b.ai, Parser: b.Assistant, PublicURL: u.Scheme + "://" + u.Host}
}

func (b *Bot) interact(ctx context.Context, id string, user int64, state *profile, input string) (string, error) {
	engine := b.engine()
	owner, err := engine.Store.EnsureMax(ctx, user)
	if err != nil {
		return "", err
	}
	uid := strconv.FormatInt(user, 10)
	if input == "/reset" || input == "/account" {
		link, err := engine.AccessURL(ctx, "max", uid)
		if err != nil {
			return "", err
		}
		return "Аккаунт Scheduler. Можно отключить мессенджер, восстановить доступ или удалить аккаунт. Личная ссылка на 10 минут, не пересылайте её.\n" + link, nil
	}
	if input == "/cancel" {
		*state = profile{}
		input = "/start"
	}
	u, err := b.store.Profile(ctx, owner)
	if err != nil {
		return "", err
	}
	if u.Blocked {
		return "Доступ ограничен.", nil
	}
	ready := u.HasSchedule
	if state.Stage == "ready" && !ready {
		if err = b.bind(ctx, owner, *state); err != nil {
			return "", err
		}
		ready = true
	}
	selecting := state.Stage != "" && state.Stage != "ready"
	if selecting && (input == "да" || input == "Подтвердить" || input == "нет" || input == "Отмена") {
		pending, err := b.store.HasPending(ctx, user)
		if err != nil {
			return "", err
		}
		if pending {
			selecting = false
		}
	}
	if ready && input == "/start" {
		*state = profile{Stage: "ready"}
		input = "/today"
		selecting = false
	}
	if input == "/change" || selecting && input != "/start" && !(state.Stage == "university" && len(strings.Fields(input)) >= 2) || !ready && input == "/start" {
		oldStage := state.Stage
		reply, err := b.reply(ctx, state, input)
		if err != nil {
			return "", err
		}
		if state.Stage == "ready" && oldStage == "choice" {
			if err = b.bind(ctx, owner, *state); err != nil {
				return "", err
			}
			input = "/today"
		} else {
			if state.Stage == "university" && engine.Enabled(ctx, "max") {
				reply += "\nМожно также написать роль, вуз и группу или ФИО. Доступ и восстановление — /account. Отмена — /cancel."
			}
			return reply, nil
		}
	}
	if len([]rune(input)) > 1024 {
		return "Сократите запрос до 1024 символов.", nil
	}
	result, err := engine.Talk(ctx, assistant.Input{User: uid, Surface: "max", ID: fmt.Sprintf("%x", []byte(id))[:min(len(id)*2, 128)], Text: input})
	if err != nil {
		return "", err
	}
	if !ready && len(result.Choices) > 0 && state.Stage == "university" {
		*state = profile{}
	}
	if len(result.Changed) > 0 && (ready || slices.Contains(result.Changed, "profile")) {
		*state = profile{Stage: "ready"}
	}
	if len(result.Files) > 0 {
		upload, cancel := context.WithTimeout(ctx, 14*time.Second)
		defer cancel()
		for i, file := range result.Files {
			if err = b.sendFile(upload, user, file); err != nil {
				link, fallbackErr := engine.DownloadURL(ctx, uid, result.University, result.Files[i:])
				if fallbackErr != nil {
					return "Не удалось передать файл в MAX. Попробуйте ещё раз.", nil
				}
				return "Вложение недоступно в MAX. Скачайте оставшиеся файлы по личной ссылке в течение 10 минут. Никому её не пересылайте.\n" + link, nil
			}
		}
	}
	if result.Text == "" {
		return "Попробуйте /today, /tomorrow, /week или /change.", nil
	}
	if len(result.Choices) > 0 && result.Ticket == "" && !strings.Contains(result.Text, "\n1. ") {
		result.Text += "\n\n" + strings.Join(result.Choices, "\n")
	}
	return result.Text, nil
}

func (b *Bot) bind(ctx context.Context, owner string, p profile) error {
	return b.store.Bind(ctx, owner, maxchannel.Binding{
		Role: p.Role, University: p.University, TargetID: p.Target.ID, TargetName: p.Target.Name,
	})
}
