package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/message"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/scheduletext"
)

func (h *Handler) sendDays(c tgbotapi.Context, days []dto.DaySchedule, universityID string) error {
	return h.sendDaysWithMarkup(c, days, universityID, nil)
}

func (h *Handler) sendDaysWithGroupNames(c tgbotapi.Context, days []dto.DaySchedule, universityID string) error {
	return h.sendDaysWithOptions(c, days, universityID, nil, "", true, time.Time{}, 0)
}

func (h *Handler) sendDaysWithMarkup(
	c tgbotapi.Context,
	days []dto.DaySchedule,
	universityID string,
	markup *tgbotapi.ReplyMarkup,
) error {
	return h.sendDaysWithOptions(c, days, universityID, markup, "", false, time.Time{}, 0)
}

func (h *Handler) sendDaysWithOptions(
	c tgbotapi.Context,
	days []dto.DaySchedule,
	universityID string,
	markup *tgbotapi.ReplyMarkup,
	header string,
	showGroupNames bool,
	from time.Time,
	daysCount int,
) error {
	footer := h.sourceFreshnessText(universityID, localization.Telegram(c)) + scheduleReportLink(c)
	header = strings.TrimSpace(header)
	if header != "" {
		header += "\n\n"
	}
	hasLessons := false
	for _, day := range days {
		if len(day.Lessons) > 0 {
			hasLessons = true
			break
		}
	}
	if !hasLessons {
		emptySchedule := scheduletext.Days(days, showGroupNames, from, daysCount, localization.Telegram(c))
		if len(days) == 0 && daysCount != 14 {
			emptySchedule = localization.Telegram(c).Text("Занятий нет.")
		}
		freshnessCtx, cancel := reqCtx(c)
		freshness, freshnessErr := h.UniversityService.GetSourceFreshness(freshnessCtx, universityID)
		cancel()
		if freshnessErr != nil {
			emptySchedule = localization.Telegram(c).Text("Не удалось проверить наличие публикации. Повторите запрос позже.")
		} else if freshness != nil && freshness.LastSuccess == nil {
			emptySchedule = localization.Telegram(c).Text("Расписание пока не опубликовано. Попробуйте после обновления источника.")
		}
		text := header + emptySchedule + footer
		if c.Callback() != nil && markup != nil {
			if h.hasTrackedScheduleMessages(c) {
				return h.replaceTrackedScheduleMessages(c, []string{text}, markup)
			}
			return editOrSendHTML(c, text, markup)
		}
		if markup != nil {
			return h.sendScheduleMessage(c, text, markup)
		}
		return c.Send(text, markup, tgbotapi.ModeHTML)
	}

	var full strings.Builder
	full.WriteString(header)
	full.WriteString(scheduletext.Days(days, showGroupNames, from, daysCount, localization.Telegram(c)))
	full.WriteString(footer)

	parts := message.Split(full.String(), tgMaxLen)
	if len(parts) == 1 && c.Callback() != nil && markup != nil {
		if h.hasTrackedScheduleMessages(c) {
			return h.replaceTrackedScheduleMessages(c, parts, markup)
		}
		return editOrSendHTML(c, parts[0], markup)
	}
	if len(parts) > 1 && markup != nil {
		return h.replaceTrackedScheduleMessages(c, parts, markup)
	}
	for index, part := range parts {
		var err error
		if index == len(parts)-1 && markup != nil {
			err = h.sendScheduleMessage(c, part, markup)
		} else {
			err = c.Send(part, tgbotapi.ModeHTML)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) hasTrackedScheduleMessages(c tgbotapi.Context) bool {
	key := scheduleMessagesKey(c)
	if key == "" {
		return false
	}
	h.scheduleMessagesMu.Lock()
	defer h.scheduleMessagesMu.Unlock()
	_, ok := h.scheduleMessages[key]
	return ok
}

func (h *Handler) replaceTrackedScheduleMessages(
	c tgbotapi.Context,
	parts []string,
	markup *tgbotapi.ReplyMarkup,
) error {
	ctx, cancel := scheduleDeliveryContext(len(parts) + 1)
	defer cancel()
	if !isGroupChat(c) && c.Callback() == nil {
		notice, err := h.hideScheduleKeyboard(ctx, c)
		if err != nil {
			return err
		}
		defer func() { _, _ = h.deleteScheduleMessages(c, []*tgbotapi.Message{notice}) }()
	}
	sent := make([]*tgbotapi.Message, 0, len(parts))
	for index, part := range parts {
		options := []interface{}{tgbotapi.ModeHTML}
		if index == len(parts)-1 {
			options = append(options, markup)
		}
		message, sendErr := h.sendTelegram(ctx, c, c.Recipient(), part, options...)
		if sendErr != nil {
			remaining, cleanupErr := h.deleteScheduleMessages(c, sent)
			h.rememberTrackedScheduleMessages(c, remaining)
			if len(remaining) > 0 {
				recoveryCtx, recoveryCancel := reqCtx(c)
				cleanupErr = errors.Join(cleanupErr, h.editTelegramMarkup(recoveryCtx, c, remaining[len(remaining)-1], markup))
				recoveryCancel()
			}
			return errors.Join(sendErr, cleanupErr)
		}
		sent = append(sent, message)
	}
	if c.Callback() != nil {
		if cleanupErr := h.deleteTrackedScheduleMessages(c); cleanupErr != nil {
			slog.Warn("previous schedule cleanup incomplete", "err", cleanupErr)
			h.scheduleMessagesMu.Lock()
			remaining := h.scheduleMessages[scheduleMessagesKey(c)]
			delete(h.scheduleMessages, scheduleMessagesKey(c))
			h.scheduleMessagesMu.Unlock()
			retained := make([]*tgbotapi.Message, 0, len(remaining.IDs)+len(sent))
			for _, id := range remaining.IDs {
				retained = append(retained, &tgbotapi.Message{ID: id, Chat: c.Chat()})
			}
			sent = append(retained, sent...)
		}
	}
	h.rememberTrackedScheduleMessages(c, sent)
	return nil
}

func scheduleDeliveryContext(operations int) (context.Context, context.CancelFunc) {
	budget := min(2*time.Minute, time.Duration(max(1, operations))*handlerTimeout)
	return context.WithTimeout(context.Background(), budget)
}

func (h *Handler) deleteScheduleMessages(c tgbotapi.Context, messages []*tgbotapi.Message) ([]*tgbotapi.Message, error) {
	ctx, cancel := scheduleDeliveryContext(len(messages))
	defer cancel()
	remaining := make([]*tgbotapi.Message, 0)
	var deleteErrors []error
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		operationCtx, operationCancel := context.WithTimeout(ctx, handlerTimeout)
		err := h.deleteTelegram(operationCtx, c, message)
		operationCancel()
		if err != nil && !strings.Contains(strings.ToLower(err.Error()), "message to delete not found") {
			remaining = append(remaining, message)
			deleteErrors = append(deleteErrors, fmt.Errorf("delete schedule message %d: %w", message.ID, err))
		}
	}
	return remaining, errors.Join(deleteErrors...)
}

func (h *Handler) deleteTrackedScheduleMessages(c tgbotapi.Context) error {
	key := scheduleMessagesKey(c)
	h.scheduleMessagesMu.Lock()
	tracked, ok := h.scheduleMessages[key]
	h.scheduleMessagesMu.Unlock()
	if !ok {
		return retireInlineMessage(c, localization.Telegram(c).Text("Обновляю расписание…"))
	}
	messages := make([]*tgbotapi.Message, 0, len(tracked.IDs))
	for _, id := range tracked.IDs {
		messages = append(messages, &tgbotapi.Message{ID: id, Chat: c.Chat()})
	}
	remaining, err := h.deleteScheduleMessages(c, messages)
	h.scheduleMessagesMu.Lock()
	for _, id := range tracked.IDs {
		delete(h.scheduleMessages, fmt.Sprintf("%d:%d", c.Chat().ID, id))
	}
	if len(remaining) > 0 {
		ids := make([]int, 0, len(remaining))
		for _, message := range remaining {
			ids = append(ids, message.ID)
		}
		h.scheduleMessages[key] = trackedScheduleMessages{IDs: ids, CreatedAt: tracked.CreatedAt}
	}
	h.scheduleMessagesMu.Unlock()
	return err
}

func (h *Handler) rememberTrackedScheduleMessages(c tgbotapi.Context, messages []*tgbotapi.Message) {
	if len(messages) == 0 || c.Chat() == nil {
		return
	}
	ids := make([]int, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, message.ID)
	}
	cutoff := time.Now().Add(-48 * time.Hour)
	h.scheduleMessagesMu.Lock()
	if h.scheduleMessages == nil {
		h.scheduleMessages = make(map[string]trackedScheduleMessages)
	}
	for storedKey, tracked := range h.scheduleMessages {
		if tracked.CreatedAt.Before(cutoff) {
			delete(h.scheduleMessages, storedKey)
		}
	}
	for _, id := range ids {
		key := fmt.Sprintf("%d:%d", c.Chat().ID, id)
		h.scheduleMessages[key] = trackedScheduleMessages{IDs: ids, CreatedAt: time.Now()}
	}
	h.scheduleMessagesMu.Unlock()
}

func scheduleMessagesKey(c tgbotapi.Context) string {
	if c.Callback() == nil || c.Message() == nil || c.Chat() == nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", c.Chat().ID, c.Message().ID)
}
