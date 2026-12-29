package handlers

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"log/slog"
	"strings"
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/scheduleview"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/scheduletext"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func editOrSendHTML(c tgbotapi.Context, text string, markup *tgbotapi.ReplyMarkup) error {
	return editOrReplace(c, text, markup, tgbotapi.ModeHTML)
}

func (h *Handler) sendScheduleView(
	ctx context.Context,
	c tgbotapi.Context,
	days []dto.DaySchedule,
	target *scheduleTarget,
	from time.Time,
	daysCount int,
	markup *tgbotapi.ReplyMarkup,
	header string,
) error {
	if daysCount == 1 && !isGroupChat(c) {
		messages, err := h.prepareScheduleMessages(ctx, target, days, from, daysCount, markup, header)
		if err != nil {
			return err
		}
		if len(messages) == 1 && len(messages[0].PNG) > 0 {
			photo := &tgbotapi.Photo{File: tgbotapi.FromReader(bytes.NewReader(messages[0].PNG)), Caption: messages[0].Text}
			if c.Callback() != nil {
				if messageSupportsCaption(c.Message()) {
					if err = c.Edit(photo, markup, tgbotapi.ModeHTML); err == nil || strings.Contains(err.Error(), "message is not modified") {
						return nil
					}
				}
				if err = c.Delete(); err != nil {
					return err
				}
				return c.Send(photo, markup, tgbotapi.ModeHTML)
			}
			return h.sendScheduleMessage(c, photo, markup)
		}
		parts := make([]string, len(messages))
		for i, message := range messages {
			parts[i] = message.Text
		}
		if len(parts) > 1 || h.hasTrackedScheduleMessages(c) {
			return h.replaceTrackedScheduleMessages(c, parts, markup)
		}
		if c.Callback() != nil {
			return editOrSendHTML(c, parts[0], markup)
		}
		return h.sendScheduleMessage(c, parts[0], markup)
	}
	header = target.decorateScheduleHeader(header, localization.Telegram(c))
	if target.ViewFormat != domain.ScheduleViewVisual {
		return h.sendDaysWithOptions(c, days, target.UniversityID, markup, header, target.showGroupNames(), from, daysCount)
	}
	payload, err := scheduleview.RenderPNGContext(ctx, h.visualScheduleRequest(ctx, target, days, from, daysCount))
	if err != nil {
		slog.Error("render visual schedule failed", "group_id", target.GroupID, "err", err)
		return h.sendDaysWithOptions(c, days, target.UniversityID, markup, header, target.showGroupNames(), from, daysCount)
	}
	photo := &tgbotapi.Photo{
		File:    tgbotapi.FromReader(bytes.NewReader(payload)),
		Caption: target.decorateScheduleHeader(scheduletext.PeriodHTML(from, daysCount, localization.Telegram(c)), localization.Telegram(c)) + h.sourceFreshnessText(target.UniversityID, localization.Telegram(c)) + scheduleReportLink(c),
	}
	if c.Callback() != nil {
		if messageSupportsCaption(c.Message()) {
			if err = c.Edit(photo, markup, tgbotapi.ModeHTML); err == nil ||
				strings.Contains(err.Error(), "message is not modified") {
				return nil
			}
			slog.Debug("edit previous schedule media failed", "err", err)
		}
		if err = c.Delete(); err != nil {
			return fmt.Errorf("replace previous schedule message: %w", err)
		}
		return c.Send(photo, markup, tgbotapi.ModeHTML)
	}
	return h.sendScheduleMessage(c, photo, markup)
}

func schedulePNG(ctx context.Context, target *scheduleTarget, days []dto.DaySchedule, from time.Time, daysCount int) ([]byte, error) {
	request := scheduleRenderRequest(target, days, from, daysCount, localization.From(ctx))
	return scheduleview.RenderPNGContext(ctx, request)
}

func scheduleRenderRequest(
	target *scheduleTarget,
	days []dto.DaySchedule,
	from time.Time,
	daysCount int,
	languages ...localization.Language,
) scheduleview.Request {
	renderDays := make([]scheduleview.Day, len(days))
	for index, day := range days {
		renderDays[index] = scheduleview.Day{Date: day.Date, Lessons: day.Lessons}
	}
	return scheduleview.Request{
		Language:                localization.First(languages),
		University:              target.University,
		Group:                   target.displayName(languages...),
		From:                    from,
		Days:                    daysCount,
		Schedule:                renderDays,
		ShowGroupNames:          target.showGroupNames(),
		NormalizeResearchBlocks: target.UniversityID == "isuct",
	}
}

func (target *scheduleTarget) decorateScheduleHeader(header string, languages ...localization.Language) string {
	if target.TeacherName == "" {
		return header
	}
	prefix := localization.First(languages).Text("<b>Преподаватель: ") + html.EscapeString(target.TeacherName) + "</b>"
	if strings.TrimSpace(header) == "" {
		return prefix
	}
	return prefix + "\n" + header
}

func scheduleFileName(groupName string, from time.Time, daysCount int, extension string) string {
	replacer := strings.NewReplacer("/", "-", "\\", "-", " ", "-")
	return fmt.Sprintf(
		"schedule-%s-%s-%dd%s",
		replacer.Replace(groupName),
		from.Format("2006-01-02"),
		daysCount,
		extension,
	)
}
