package maxbot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/application/maxchannel"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (b *Bot) deliver(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			_ = b.tick(ctx, now)
		}
	}
}

func (b *Bot) tick(ctx context.Context, now time.Time) error {
	rows, err := b.store.Recipients(ctx)
	if err != nil {
		return err
	}
	s := b.services.Schedule
	for _, r := range rows {
		ctx := localization.WithLanguage(ctx, r.Language)
		loc, err := time.LoadLocation(r.Timezone)
		if err != nil {
			continue
		}
		day := now.In(loc)
		at := func(d, clock string) time.Time {
			v, _ := time.ParseInLocation("2006-01-02 15:04", d+" "+clock, loc)
			return v
		}
		today := day.Format(time.DateOnly)
		daily := at(today, r.Daily)
		due := r.Daily != "" && !now.Before(daily) && daily.After(r.Since)
		if !due && r.Minutes == 0 {
			continue
		}
		agenda, err := s.PersonalAgenda(ctx, r.Owner, r.Target, day, day.AddDate(0, 0, 1))
		if err != nil {
			continue
		}
		for _, d := range agenda.Days {
			text := agenda.Target.UniversityName + " · " + agenda.Target.Name + " · " + d.Date
			n := 0
			for _, item := range d.Lessons {
				if item.Cancelled {
					continue
				}
				n++
				l := item.Lesson
				who := l.Teacher
				if agenda.Target.Role == domain.RoleTeacher {
					who = l.GroupName
				}
				line := fmt.Sprintf("%.5s–%.5s · %s · %s · %s", l.TimeStart, l.TimeEnd, l.Subject, l.Room, who)
				text += "\n" + line
				start := at(d.Date, l.TimeStart[:min(5, len(l.TimeStart))])
				send := start.Add(-time.Duration(r.Minutes) * time.Minute)
				if r.Minutes > 0 && send.After(r.Since) && !now.Before(send) && now.Before(start) {
					if err = b.dispatch(ctx, r, now, start, "lesson:"+d.Date+":"+r.Target+":"+l.ID, localization.From(ctx).Text("Скоро занятие\n")+line); err != nil {
						return err
					}
				}
			}
			if due && d.Date == today {
				if n == 0 {
					text += localization.From(ctx).Text("\nСегодня занятий нет.")
				}
				if agenda.Freshness != nil && strings.Contains(agenda.Freshness.State, "unavailable") {
					text = localization.From(ctx).Text("Публикация расписания временно недоступна.")
				}
				if err = b.dispatch(ctx, r, now, at(today, "00:00").AddDate(0, 0, 1), "daily:"+today, text); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (b *Bot) dispatch(ctx context.Context, r maxchannel.Recipient, now, expires time.Time, job, text string) error {
	d, err := b.store.ClaimDelivery(ctx, r.MaxID, job, now, expires)
	if err != nil || d == nil {
		return err
	}
	parts := dialogue.Parts(text)
	for ; d.Progress < len(parts); d.Progress++ {
		valid, err := b.store.CanDeliver(ctx, r, *d)
		if err != nil || !valid {
			return err
		}
		status, sendErr := b.post(ctx, fmt.Sprintf("/messages?user_id=%d", r.MaxID), map[string]string{"text": parts[d.Progress]})
		if sendErr != nil {
			if status >= 400 && status < 500 && status != 429 {
				return b.store.StopDelivery(ctx, *d)
			}
			return nil
		}
		if err = b.store.AdvanceDelivery(ctx, *d, d.Progress == len(parts)-1); err != nil {
			return err
		}
	}
	return nil
}
