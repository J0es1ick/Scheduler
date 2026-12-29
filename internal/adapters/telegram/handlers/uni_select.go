package handlers

import (
	"context"
	"fmt"
	"log/slog"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/scheduleid"
)

func (h *Handler) HandleUniversitySelect(c tgbotapi.Context) error {
	args := callbackArguments(c)
	if len(args) < 2 {
		return c.Respond(&tgbotapi.CallbackResponse{Text: localization.Telegram(c).Text("Некорректный запрос")})
	}
	universityID := args[0]
	userID := c.Sender().ID
	current := h.StateManager.Get(userID)
	if !validFlow(current, "choosing_university", args[1]) {
		return respondStaleCallback(c)
	}

	ctx, cancel := reqCtx(c)
	defer cancel()

	selected, err := h.resolveUniversitySelection(ctx, universityID)
	if err != nil {
		slog.Error("get university failed", "id", universityID, "err", err)
		return c.Respond(&tgbotapi.CallbackResponse{Text: localization.Telegram(c).Text("Ошибка сервера")})
	}
	if selected == nil || !selected.IsActive {
		return c.Respond(&tgbotapi.CallbackResponse{Text: localization.Telegram(c).Text("Университет недоступен")})
	}

	_ = c.Respond()

	state := current
	state.UniversityID = selected.ID
	state.University = selected.Name
	if state.Role == domain.RoleTeacher {
		return h.promptOwnTeacher(c, state)
	}
	state.SearchType = dto.SearchTypeGroup
	state.Step = "awaiting_query"
	state.FlowNonce = newFlowNonce()
	state.GroupChangeDestination = "university"
	state.SetSelectedGroupDefault = true
	h.StateManager.Set(userID, state)

	return editOrSend(
		c,
		groupInputPrompt(selected.ID, localization.Telegram(c)),
		keyboards.BackButton("back_university_selection", state.FlowNonce),
	)
}

func (h *Handler) resolveUniversitySelection(
	ctx context.Context,
	reference string,
) (*domain.University, error) {
	selectedByID, err := h.UniversityService.GetByID(ctx, reference)
	if err != nil || selectedByID != nil || !scheduleid.IsUniversityToken(reference) {
		return selectedByID, err
	}
	universities, err := h.UniversityService.GetAll(ctx)
	if err != nil {
		return nil, err
	}
	var selected *domain.University
	for index := range universities {
		if scheduleid.UniversityToken(universities[index].ID) != reference {
			continue
		}
		if selected != nil {
			return nil, fmt.Errorf("university callback token collision")
		}
		candidate := universities[index]
		selected = &candidate
	}
	return selected, nil
}
