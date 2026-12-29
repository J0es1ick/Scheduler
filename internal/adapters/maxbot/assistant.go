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
	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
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
	u, err := b.store.Profile(ctx, owner)
	if err != nil {
		return "", err
	}
	if u.Blocked {
		return localization.From(ctx).Text("Доступ ограничен."), nil
	}

	ctx = localization.WithLanguage(ctx, u.Language)
	input = localization.From(ctx).AssistantInput(input)
	if input == "/language" || strings.HasPrefix(input, "/language ") {
		value := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(input, "/language")))
		if value != "ru" && value != "en" {
			return localization.From(ctx).Text("Русский — /language ru\nEnglish — /language en"), nil
		}
		if err = b.store.SetLanguage(ctx, owner, value); err != nil {
			return "", err
		}
		return localization.Language(value).Text("Язык изменён. Продолжить — /start"), nil
	}
	uid := strconv.FormatInt(user, 10)
	if input == "/reset" || input == "/account" {
		link, err := engine.AccessURL(ctx, "max", uid)
		if err != nil {
			return "", err
		}
		return localization.From(ctx).Text("Аккаунт Scheduler. Можно отключить мессенджер, восстановить доступ или удалить аккаунт. Личная ссылка на 10 минут, не пересылайте её.\n") + link, nil
	}
	if input == "/cancel" {
		*state = profile{}
		input = "/start"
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
				reply += localization.From(ctx).Text("\nМожно также написать роль, вуз и группу или ФИО. Доступ и восстановление — /account. Отмена — /cancel.")
			}
			return reply, nil
		}
	}
	if len([]rune(input)) > 1024 {
		return localization.From(ctx).Text("Сократите запрос до 1024 символов."), nil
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
					return localization.From(ctx).Text("Не удалось передать файл в MAX. Попробуйте ещё раз."), nil
				}
				return localization.From(ctx).Text("Вложение недоступно в MAX. Скачайте оставшиеся файлы по личной ссылке в течение 10 минут. Никому её не пересылайте.\n") + link, nil
			}
		}
	}
	if result.Text == "" {
		return localization.From(ctx).Text("Попробуйте /today, /tomorrow, /week или /change."), nil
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
