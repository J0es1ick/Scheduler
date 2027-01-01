package localization

import (
	"fmt"
	"strconv"
	"strings"

	tele "gopkg.in/telebot.v3"
)

type localized interface{ UILanguage() Language }

func Telegram(c tele.Context) Language {
	if v, ok := c.(localized); ok {
		return v.UILanguage()
	}
	return Russian
}

func (l Language) Markup(m *tele.ReplyMarkup) *tele.ReplyMarkup {
	if m == nil || l != English {
		return m
	}
	out := *m
	out.ReplyKeyboard = make([][]tele.ReplyButton, len(m.ReplyKeyboard))
	for i, row := range m.ReplyKeyboard {
		out.ReplyKeyboard[i] = append([]tele.ReplyButton(nil), row...)
		for j, b := range row {
			out.ReplyKeyboard[i][j].Text = l.Text(b.Text)
		}
	}
	out.InlineKeyboard = make([][]tele.InlineButton, len(m.InlineKeyboard))
	for i, row := range m.InlineKeyboard {
		out.InlineKeyboard[i] = append([]tele.InlineButton(nil), row...)
		for j, b := range row {
			switch b.Unique {
			case "ai_choice", "select_university", "select_teacher", "select_group":
				continue
			}
			out.InlineKeyboard[i][j].Text = l.buttonText(b.Unique, b.Text)
		}
	}
	return &out
}

func (l Language) Options(options []interface{}) []interface{} {
	if l != English {
		return options
	}
	result := append([]interface{}(nil), options...)
	for i, v := range result {
		switch opt := v.(type) {
		case *tele.ReplyMarkup:
			result[i] = l.Markup(opt)
		case *tele.SendOptions:
			if opt != nil {
				out := *opt
				out.ReplyMarkup = l.Markup(opt.ReplyMarkup)
				result[i] = &out
			}
		}
	}
	return result
}

func (l Language) buttonText(action, label string) string {
	switch action {
	case "open_subscription":
		if name, ok := strings.CutSuffix(label, " · неактивна"); ok {
			return name + l.Text(" · неактивна")
		}
		return label
	case "schedule_period_date":
		if day, date, ok := strings.Cut(label, " "); ok {
			return l.Text(day) + " " + date
		}
	case "schedule_week":
		if text, ok := strings.CutPrefix(label, "← "); ok {
			return "← " + l.Text(text)
		}
		if text, ok := strings.CutSuffix(label, " →"); ok {
			return l.Text(text) + " →"
		}
	}
	if text, ok := strings.CutPrefix(label, "● "); ok {
		return "● " + l.buttonText(action, text)
	}
	switch action {
	case "show_reminder_settings", "set_reminder", "set_subscription_subgroup", "subgroup_settings", "invite_subgroup":
		for _, pattern := range []string{"Напоминания: за %d мин.", "%d мин.", "Подгруппа %d", "Подгруппа: %d"} {
			before, after, _ := strings.Cut(pattern, "%d")
			digits, ok := strings.CutPrefix(label, before)
			if !ok {
				continue
			}
			digits, ok = strings.CutSuffix(digits, after)
			if !ok {
				continue
			}
			if value, err := strconv.Atoi(digits); err == nil {
				return fmt.Sprintf(l.Text(pattern), value)
			}
		}
	}
	return l.Text(label)
}
