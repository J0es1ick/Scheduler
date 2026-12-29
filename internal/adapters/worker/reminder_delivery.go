package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (w *ReminderWorker) enqueueRecipientReminders(
	ctx context.Context,
	recipient domain.ReminderRecipient,
	now time.Time,
	schedules reminderScheduleCache,
) error {
	location, err := w.recipientLocation(recipient.Timezone)
	if err != nil {
		return fmt.Errorf("load timezone %q for group %s: %w", recipient.Timezone, recipient.GroupID, err)
	}
	now = now.In(location)
	var firstErr error
	for offset := 0; offset <= reminderLookaheadDays; offset++ {
		date := dateOnly(now).AddDate(0, 0, offset)
		dateKey := date.Format("2006-01-02")
		groupSchedules := schedules[reminderTarget(recipient)]
		if groupSchedules == nil {
			groupSchedules = make(map[string][]domain.Lesson)
			schedules[reminderTarget(recipient)] = groupSchedules
		}

		lessons, loaded := groupSchedules[dateKey]
		if !loaded {
			var err error
			lessons, err = loadReminderSchedule(ctx, w.scheduleService, recipient, date)
			if err != nil {
				slog.Error(
					"lesson reminder worker: load schedule failed",
					"group_id", recipient.GroupID,
					"date", dateKey,
					"err", err,
				)
				if firstErr == nil {
					firstErr = err
				}
				groupSchedules[dateKey] = []domain.Lesson{}
				continue
			}
			groupSchedules[dateKey] = lessons
		}

		var personalErr error
		lessons, personalErr = personalizeReminderSchedule(ctx, w.scheduleService, recipient, date, lessons)
		if personalErr != nil {
			if firstErr == nil {
				firstErr = personalErr
			}
			continue
		}
		if recipient.Subgroup > 0 {
			filtered := make([]domain.Lesson, 0, len(lessons))
			for _, lesson := range lessons {
				if lesson.Subgroup == 0 || lesson.Subgroup == recipient.Subgroup {
					filtered = append(filtered, lesson)
				}
			}
			lessons = filtered
		}

		for _, slot := range reminderSlots(lessons) {
			if err := w.enqueueReminderSlot(ctx, recipient, date, now, slot); err != nil && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func (w *ReminderWorker) recipientLocation(name string) (*time.Location, error) {
	if location := w.locations[name]; location != nil {
		return location, nil
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return nil, err
	}
	if w.locations == nil {
		w.locations = make(map[string]*time.Location)
	}
	w.locations[name] = location
	return location, nil
}

func (w *ReminderWorker) enqueueReminderSlot(
	ctx context.Context,
	recipient domain.ReminderRecipient,
	date time.Time,
	now time.Time,
	slot reminderSlot,
) error {
	startsAt, err := lessonStart(date, slot.TimeStart)
	if err != nil {
		slog.Warn(
			"lesson reminder worker: invalid lesson time",
			"group_id", recipient.GroupID,
			"time_start", slot.TimeStart,
			"err", err,
		)
		return err
	}
	until := startsAt.Sub(now)
	if until <= 0 || until > time.Duration(recipient.ReminderMinutes)*time.Minute {
		return nil
	}

	id := reminderID(
		recipient.UserID,
		reminderTarget(recipient),
		date,
		slot.TimeStart,
		slot.TimeEnd,
	)
	body := reminderText(recipient, date, slot, until)
	if err := w.repository.Enqueue(
		ctx,
		id,
		recipient.UserID,
		recipient.GroupID,
		body,
		domain.ReminderContext{TeacherID: recipient.TeacherID, Date: date.Format(time.DateOnly), TimeStart: slot.TimeStart, TimeEnd: slot.TimeEnd, Subgroup: recipient.Subgroup, StartsAt: startsAt},
	); err != nil {
		slog.Error(
			"lesson reminder worker: enqueue failed",
			"user_id", recipient.UserID,
			"group_id", recipient.GroupID,
			"err", err,
		)
		return err
	}
	return nil
}
