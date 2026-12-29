package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (w *NotificationWorker) refreshReminder(ctx context.Context, item domain.BotOutboxDelivery, now time.Time) (string, bool, error) {
	if item.ExpiresAt == nil || !now.Before(*item.ExpiresAt) {
		return "", false, nil
	}
	var slot domain.ReminderContext
	if err := json.Unmarshal(item.ReminderContext, &slot); err != nil {
		return "", false, nil
	}
	if w.reminderSchedule == nil || w.reminderRecipient == nil {
		return "", false, fmt.Errorf("reminder delivery provider is unavailable")
	}
	reference := item.GroupID
	if item.TeacherID != "" {
		reference = "teacher:" + item.TeacherID
	}
	recipient, err := w.reminderRecipient(ctx, item.UserID, reference)
	if err != nil || recipient == nil {
		return "", false, err
	}
	location, err := time.LoadLocation(recipient.Timezone)
	if err != nil {
		return "", false, err
	}
	date, err := time.ParseInLocation(time.DateOnly, slot.Date, location)
	if err != nil {
		return "", false, nil
	}
	startsAt, err := lessonStart(date, slot.TimeStart)
	if err != nil || !now.Before(startsAt) {
		return "", false, nil
	}
	if !startsAt.Equal(slot.StartsAt) || recipient.Subgroup != slot.Subgroup {
		return "", false, nil
	}
	if recipient.ReminderMinutes <= 0 || startsAt.Sub(now) > time.Duration(recipient.ReminderMinutes)*time.Minute {
		return "", false, nil
	}
	lessons, err := loadReminderSchedule(ctx, w.reminderSchedule, *recipient, date)
	if err != nil {
		return "", false, err
	}
	lessons, err = personalizeReminderSchedule(ctx, w.reminderSchedule, *recipient, date, lessons)
	if err != nil {
		return "", false, err
	}
	current := reminderSlot{TimeStart: slot.TimeStart, TimeEnd: slot.TimeEnd}
	for _, lesson := range lessons {
		if lesson.TimeStart == slot.TimeStart && lesson.TimeEnd == slot.TimeEnd && (recipient.Subgroup == 0 || lesson.Subgroup == 0 || lesson.Subgroup == recipient.Subgroup) {
			current.Lessons = append(current.Lessons, lesson)
		}
	}
	if len(current.Lessons) == 0 {
		return "", false, nil
	}
	return reminderText(*recipient, date, current, startsAt.Sub(now)), true, nil
}

func (w *NotificationWorker) personalNotification(ctx context.Context, userID, groupID, body string) (string, error) {
	if personal, ok := w.repository.(interface {
		PersonalNotification(context.Context, string, string, string) (string, error)
	}); ok {
		return personal.PersonalNotification(ctx, userID, groupID, body)
	}
	return body, nil
}
