package handlers

import (
	"context"
	"fmt"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (h *Handler) HandleSearchViewSettings(c tele.Context) error {
	if h.privateTransientFlow(c) {
		return respondStaleCallback(c)
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	user, err := h.UserService.GetUser(ctx, fmt.Sprint(c.Sender().ID))
	if err != nil || user == nil {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Не удалось загрузить настройку"), ShowAlert: true})
	}
	_ = c.Respond()
	return editOrSend(
		c,
		localization.Telegram(c).Text("Формат расписания из поиска\n\nДля групп и преподавателей из поиска. У ваших подписок и личного расписания преподавателя свой формат."),
		keyboards.SearchScheduleViewSettings(searchScheduleView(user.SearchScheduleView)),
	)
}

func (h *Handler) HandleSetSearchView(c tele.Context) error {
	value, ok := callbackArgument(c)
	if !ok {
		return respondStaleCallback(c)
	}
	format := domain.ScheduleViewFormat(value)
	if format != domain.ScheduleViewCompact && format != domain.ScheduleViewVisual {
		return respondStaleCallback(c)
	}
	ctx, cancel := reqCtx(c)
	defer cancel()
	if err := h.UserService.SetSearchScheduleView(ctx, fmt.Sprint(c.Sender().ID), format); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Не удалось сохранить формат"), ShowAlert: true})
	}
	_ = c.Respond(&tele.CallbackResponse{Text: localization.Telegram(c).Text("Формат сохранён")})
	return editOrSend(
		c,
		localization.Telegram(c).Text("Формат расписания из поиска сохранён."),
		keyboards.SearchScheduleViewSettings(format),
	)
}

func (h *Handler) publicScheduleView(ctx context.Context, userID string) (domain.ScheduleViewFormat, error) {
	user, err := h.UserService.GetUser(ctx, userID)
	if err != nil {
		return "", err
	}
	if user == nil {
		return domain.ScheduleViewVisual, nil
	}
	return searchScheduleView(user.SearchScheduleView), nil
}

func searchScheduleView(format domain.ScheduleViewFormat) domain.ScheduleViewFormat {
	if format == domain.ScheduleViewCompact {
		return format
	}
	return domain.ScheduleViewVisual
}
