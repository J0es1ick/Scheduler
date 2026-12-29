package handlers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/scheduletext"
	"github.com/SchedulerTeam/Scheduler/internal/domain/academicdate"
)

const tgMaxLen = 4096

func (h *Handler) HandleToday(c tgbotapi.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleTarget(ctx, c)
	if target == nil {
		return nil
	}

	now := h.targetNow(ctx, target)
	days, err := h.getScheduleForTarget(ctx, target, now, now)
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	if len(days) == 0 {
		return h.sendEmptyTargetDate(ctx, c, target, now)
	}
	return h.sendSingleDayForTarget(ctx, c, days[0], target)
}

func (h *Handler) HandleTomorrow(c tgbotapi.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleTarget(ctx, c)
	if target == nil {
		return nil
	}

	tomorrow := h.targetNow(ctx, target).AddDate(0, 0, 1)
	days, err := h.getScheduleForTarget(ctx, target, tomorrow, tomorrow)
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	if len(days) == 0 {
		return h.sendEmptyTargetDate(ctx, c, target, tomorrow)
	}
	return h.sendSingleDayForTarget(ctx, c, days[0], target)
}

func (h *Handler) HandleWeek(c tgbotapi.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleTarget(ctx, c)
	if target == nil {
		return nil
	}

	return h.sendTargetWeek(ctx, c, target, h.targetNow(ctx, target), 7)
}

func (h *Handler) HandleTwoWeeks(c tgbotapi.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleTarget(ctx, c)
	if target == nil {
		return nil
	}

	return h.sendTargetWeek(ctx, c, target, h.targetNow(ctx, target), 14)
}

func (h *Handler) HandleScheduleWeekSelect(c tgbotapi.Context) error {
	args := callbackArguments(c)
	if len(args) == 0 {
		return respondStaleCallback(c)
	}
	if detachedScheduleMenu(c, localization.Telegram(c).Text("Выберите формат файла:")) {
		_ = c.Respond()
		return c.Delete()
	}
	_ = c.Respond()
	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleCallbackTarget(ctx, c, args, 2)
	if target == nil {
		return nil
	}
	from, err := parseScheduleDate(args[0], h.universityLocation(ctx, target.UniversityID))
	if err != nil {
		return respondStaleCallback(c)
	}
	daysCount := 7
	if len(args) > 1 && args[1] == "14" {
		daysCount = 14
	}
	return h.sendTargetWeek(ctx, c, target, from, daysCount)
}

func detachedScheduleMenu(c tgbotapi.Context, texts ...string) bool {
	message := c.Message()
	if message == nil || messageSupportsCaption(message) {
		return false
	}
	current := strings.TrimSpace(message.Text)
	for _, text := range texts {
		if current == text {
			return true
		}
	}
	return false
}

func (h *Handler) sendTargetWeek(
	ctx context.Context,
	c tgbotapi.Context,
	target *scheduleTarget,
	from time.Time,
	daysCount int,
) error {
	from = academicdate.WeekStart(from)
	markup := scheduleWeekNavigationForTarget(from, target, isGroupChat(c), daysCount)
	days, err := h.getScheduleForTarget(ctx, target, from, from.AddDate(0, 0, daysCount-1))
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	return h.sendScheduleView(ctx, c, days, target, from, daysCount, markup, scheduletext.PeriodHTML(from, daysCount, localization.Telegram(c)))
}

func (h *Handler) HandleWeekDay(c tgbotapi.Context) error {
	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleTarget(ctx, c)
	if target == nil {
		return nil
	}
	return c.Send(localization.Telegram(c).Text("Выберите день недели:"), keyboards.WeekDaySelector(h.targetNow(ctx, target), 7, target.navigationReference()))
}

func (h *Handler) HandleWeekDaySelect(c tgbotapi.Context) error {
	args := callbackArguments(c)
	if len(args) == 0 {
		return respondStaleCallback(c)
	}

	var weekdayNum int
	fmt.Sscanf(args[0], "%d", &weekdayNum)
	if weekdayNum < 1 || weekdayNum > 7 {
		return respondStaleCallback(c)
	}
	_ = c.Respond()

	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleTarget(ctx, c)
	if target == nil {
		return nil
	}

	location := h.universityLocation(ctx, target.UniversityID)
	from := time.Now().In(location)
	if len(args) > 1 {
		parsed, err := parseScheduleDate(args[1], location)
		if err == nil {
			from = parsed
		}
	}
	selectedDate := dateAtLocation(from, location)
	for offset := 0; offset < 7; offset++ {
		candidate := selectedDate.AddDate(0, 0, offset)
		if weekdayNumber(candidate) == weekdayNum {
			return h.sendTargetDate(ctx, c, target, candidate)
		}
	}
	return respondStaleCallback(c)
}

func (h *Handler) HandleSchedulePeriodDateSelect(c tgbotapi.Context) error {
	args := callbackArguments(c)
	if len(args) < 3 {
		return respondStaleCallback(c)
	}
	daysCount, err := strconv.Atoi(args[2])
	if err != nil || (daysCount != 7 && daysCount != 14) {
		return respondStaleCallback(c)
	}
	if _, err = parseScheduleDate(args[0], time.Local); err != nil {
		return respondStaleCallback(c)
	}
	if _, err = parseScheduleDate(args[1], time.Local); err != nil {
		return respondStaleCallback(c)
	}
	_ = c.Respond()
	ctx, cancel := reqCtx(c)
	defer cancel()
	target := h.scheduleCallbackTarget(ctx, c, args, 3)
	if target == nil {
		return nil
	}
	location := h.universityLocation(ctx, target.UniversityID)
	date, err := parseScheduleDate(args[0], location)
	if err != nil {
		return respondStaleCallback(c)
	}
	from, err := parseScheduleDate(args[1], location)
	if err != nil {
		return nil
	}
	days, err := h.getScheduleForTarget(ctx, target, date, date)
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	markup := scheduleDayNavigationForTarget(date, target, isGroupChat(c))
	back := keyboards.SchedulePeriodDateBack(from, daysCount, target.navigationReference())
	markup.InlineKeyboard = append(markup.InlineKeyboard, back.InlineKeyboard...)
	return h.sendScheduleView(
		ctx, c, days, target, date, 1,
		markup,
		scheduletext.PeriodHTML(date, 1, localization.Telegram(c)),
	)
}
