package handlers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/scheduleview"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/scheduletext"
	"github.com/SchedulerTeam/Scheduler/internal/domain/scheduleid"
)

func (h *Handler) HandleDownloadSchedulePNG(c tgbotapi.Context) error {
	return h.handleDownloadSchedule(c, "png", callbackArguments(c))
}

func (h *Handler) HandleDownloadScheduleICS(c tgbotapi.Context) error {
	return h.handleDownloadSchedule(c, "ics", callbackArguments(c))
}

func (h *Handler) HandleOpenScheduleExports(c tgbotapi.Context) error {
	args := callbackArguments(c)
	if len(args) < 3 {
		return respondStaleCallback(c)
	}
	daysCount, err := strconv.Atoi(args[2])
	if err != nil || daysCount < 1 || daysCount > 14 {
		return respondStaleCallback(c)
	}
	if _, err = parseScheduleDate(args[1], time.Local); err != nil {
		return respondStaleCallback(c)
	}
	_ = c.Respond()
	return editScheduleOverlay(
		c,
		localization.Telegram(c).Text("Выберите формат файла:"),
		keyboards.ScheduleExportFormats(args[0], args[1], daysCount),
	)
}

func (h *Handler) HandleBackToSchedule(c tgbotapi.Context) error {
	args := callbackArguments(c)
	if len(args) < 3 {
		return respondStaleCallback(c)
	}
	daysCount, err := strconv.Atoi(args[2])
	if err != nil || daysCount < 1 || daysCount > 14 {
		return respondStaleCallback(c)
	}
	_ = c.Respond()
	ctx, cancel := reqCtx(c)
	defer cancel()
	target, err := h.downloadTarget(ctx, c, args[0])
	if err != nil || target == nil {
		return editOrSend(
			c,
			localization.Telegram(c).Text("Доступ к этой группе изменился. Откройте актуальное расписание заново."),
			keyboards.BackButton("close_inline"),
		)
	}
	from, err := parseScheduleDate(args[1], h.universityLocation(ctx, target.UniversityID))
	if err != nil {
		return respondStaleCallback(c)
	}
	to := from.AddDate(0, 0, daysCount-1)
	days, err := h.getScheduleForTarget(ctx, target, from, to)
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	var markup *tgbotapi.ReplyMarkup
	if daysCount == 1 {
		markup = scheduleDayNavigationForTarget(from, target, isGroupChat(c))
	} else {
		markup = scheduleWeekNavigationForTarget(from, target, isGroupChat(c), daysCount)
	}
	return h.sendScheduleView(ctx, c, days, target, from, daysCount, markup, scheduletext.PeriodHTML(from, daysCount, localization.Telegram(c)))
}

func (h *Handler) HandleDownloadSchedule(c tgbotapi.Context) error {
	args := callbackArguments(c)
	if len(args) < 4 {
		return respondStaleCallback(c)
	}
	return h.handleDownloadSchedule(c, args[0], args[1:])
}

func (h *Handler) handleDownloadSchedule(c tgbotapi.Context, format string, args []string) error {
	if len(args) < 3 || (format != "png" && format != "json" && format != "csv" && format != "ics") {
		return respondStaleCallback(c)
	}
	daysCount, err := strconv.Atoi(args[2])
	if err != nil || daysCount < 1 || daysCount > 14 {
		return respondStaleCallback(c)
	}
	_ = c.Respond(&tgbotapi.CallbackResponse{Text: localization.Telegram(c).Text("Готовлю файл…")})
	ctx, cancel := reqCtx(c)
	defer cancel()
	target, err := h.downloadTarget(ctx, c, args[0])
	if err != nil || target == nil {
		return c.Send(localization.Telegram(c).Text("Не удалось подтвердить доступ к этой группе. Откройте актуальное расписание заново."))
	}
	from, err := parseScheduleDate(args[1], h.universityLocation(ctx, target.UniversityID))
	if err != nil {
		return respondStaleCallback(c)
	}
	days, err := h.getScheduleForTarget(ctx, target, from, from.AddDate(0, 0, daysCount-1))
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	request := scheduleRenderRequest(target, days, from, daysCount, localization.From(ctx))
	var (
		payload   []byte
		extension string
	)
	switch format {
	case "png":
		request = h.visualScheduleRequest(ctx, target, days, from, daysCount)
		payload, err = scheduleview.RenderPNGContext(ctx, request)
		extension = ".png"
	case "json":
		payload, err = scheduleview.RenderJSON(request)
		extension = ".json"
	case "csv":
		payload, err = scheduleview.RenderCSV(request)
		extension = ".csv"
	case "ics":
		payload, err = scheduleview.RenderICS(request)
		extension = ".ics"
	}
	if err != nil {
		slog.Error("render schedule download failed", "group_id", target.GroupID, "err", err)
		return c.Send(localization.Telegram(c).Text("Не удалось подготовить файл. Попробуйте позже."))
	}
	document := &tgbotapi.Document{
		File:     tgbotapi.FromReader(bytes.NewReader(payload)),
		FileName: scheduleFileName(target.displayName(localization.Telegram(c)), from, daysCount, extension),
		Caption: fmt.Sprintf(
			"%s · %s\n%s",
			target.University,
			target.displayName(localization.Telegram(c)),
			scheduletext.Period(from, daysCount, localization.Telegram(c)),
		),
	}
	if format == "ics" {
		document.Caption += localization.Telegram(c).Text("\nICS — разовый импорт, не обновляемая подписка. При изменении расписания скачайте файл заново.")
	}
	sent, err := h.sendTelegram(
		ctx,
		c,
		c.Recipient(),
		document,
		keyboards.ScheduleExportResultNavigation(args[0], args[1], daysCount),
	)
	if err != nil {
		return err
	}
	if c.Callback() != nil {
		if retireErr := h.retireCurrentInlineFlow(c, localization.Telegram(c).Text("Файл подготовлен.")); retireErr != nil {
			_ = h.deleteTelegram(ctx, c, sent)
			return fmt.Errorf("retire export format menu: %w", retireErr)
		}
	}
	return nil
}

func (h *Handler) downloadTarget(
	ctx context.Context,
	c tgbotapi.Context,
	groupToken string,
) (*scheduleTarget, error) {
	if isGroupChat(c) {
		target := h.scheduleTarget(ctx, c)
		if target == nil || scheduleid.GroupToken(target.GroupID) != groupToken {
			return nil, errors.New("chat group does not match export")
		}
		return target, nil
	}
	if strings.HasPrefix(groupToken, "p") && len(groupToken) == 17 {
		group, err := h.GroupService.GetActiveGroupByToken(ctx, strings.TrimPrefix(groupToken, "p"))
		if err != nil {
			return nil, fmt.Errorf("load public group: %w", err)
		}
		if group == nil || !group.IsActive {
			return nil, errors.New("public group not found")
		}
		university, err := h.UniversityService.GetByID(ctx, group.UniversityID)
		if err != nil {
			return nil, fmt.Errorf("load public university: %w", err)
		}
		if university == nil || !university.IsActive {
			return nil, errors.New("public university not found")
		}
		view, err := h.publicScheduleView(ctx, fmt.Sprint(c.Sender().ID))
		if err != nil {
			return nil, err
		}
		return &scheduleTarget{
			GroupID: group.ID, GroupName: group.Name, UniversityID: group.UniversityID,
			University: university.Name, ViewFormat: view, Public: true,
		}, nil
	}
	if strings.HasPrefix(groupToken, "t") && len(groupToken) == 17 {
		state, err := h.readyState(ctx, c.Sender().ID)
		if err != nil || state == nil {
			return nil, errors.New("teacher search profile not found")
		}
		universities, err := h.UniversityService.GetAll(ctx)
		if err != nil {
			return nil, err
		}
		for _, university := range universities {
			names, loadErr := h.ScheduleService.FindTeachers(ctx, university.ID, "")
			if loadErr != nil {
				return nil, loadErr
			}
			for _, name := range names {
				if scheduleid.TeacherToken(university.ID, name) == groupToken {
					return h.teacherScheduleTarget(ctx, c, university.ID, name)
				}
			}
		}

		return nil, errors.New("teacher not found")
	}
	items, err := h.SubscriptionService.GetGroupSubscriptions(ctx, fmt.Sprint(c.Sender().ID))
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if scheduleid.GroupToken(item.GroupID) == groupToken && item.IsActive {
			return &scheduleTarget{
				UserID:       fmt.Sprint(c.Sender().ID),
				GroupID:      item.GroupID,
				GroupName:    item.GroupName,
				UniversityID: item.UniversityID,
				University:   item.UniversityName,
				ViewFormat:   item.ScheduleViewFormat,
				Subgroup:     item.Subgroup,
			}, nil
		}
	}
	return nil, errors.New("subscription not found")
}

func (h *Handler) scheduleCallbackTarget(ctx context.Context, c tgbotapi.Context, args []string, index int) *scheduleTarget {
	if len(args) <= index || args[index] == "" {
		return h.scheduleTarget(ctx, c)
	}
	target, err := h.downloadTarget(ctx, c, args[index])
	if err != nil {
		slog.Warn("resolve schedule navigation target failed", "user_id", c.Sender().ID, "err", err)
		_ = editOrSend(c, localization.Telegram(c).Text("Это расписание больше недоступно. Откройте его заново."), keyboards.BackButton("open_main_menu"))
		return nil
	}
	return target
}
