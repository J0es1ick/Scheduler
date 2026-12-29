package handlers

import (
	"context"
	"html"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/application/dialogue"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
	"github.com/SchedulerTeam/Scheduler/internal/domain/academicdate"
)

func (h *Handler) sendQuestion(ctx context.Context, c tele.Context, target *scheduleTarget, date time.Time, question dialogue.Question, previous dialogue.DayMemory) error {
	if question.Subject != "" {
		catalog, ok := h.ScheduleService.(interface {
			DisciplineNames(context.Context, string) ([]string, error)
		})
		if !ok {
			return c.Send(localization.Telegram(c).Text("Каталог дисциплин недоступен."))
		}
		names, err := catalog.DisciplineNames(ctx, target.UniversityID)
		if err != nil {
			return sendScheduleLoadError(c, err)
		}
		text := ""
		if msg := c.Message(); msg != nil {
			text = msg.Text
		}
		q, prompt, err := dialogue.CheckSubject(ctx, h.Assistant, "", text, question, names)
		if err != nil {
			return sendScheduleLoadError(c, err)
		}
		if prompt.Text != "" {
			return c.Send(prompt.Text)
		}
		question = q
	}
	days, err := h.getScheduleForTarget(ctx, target, date, question.Until(date))
	if err != nil {
		return sendScheduleLoadError(c, err)
	}
	schedule := make(map[time.Time][]domain.Lesson, len(days))
	for _, d := range days {
		schedule[academicdate.NormalizeDate(d.Date)] = d.Lessons
	}
	answer := question.Answer(schedule, date, h.targetNow(ctx, target), target.showGroupNames())
	text := "<b>" + html.EscapeString(target.displayName(localization.Telegram(c))+" · "+answer.Date.Format("02.01.2006")) + "</b>\n" +
		html.EscapeString(answer.Text) + "\n" + h.sourceFreshnessText(target.UniversityID, localization.Telegram(c))
	menu := &tele.ReplyMarkup{}
	menu.Inline(menu.Row(menu.Data(localization.Telegram(c).Text("Расписание на день"), "schedule_date", answer.Date.Format(time.DateOnly), target.navigationReference())))
	if err := c.Send(text, menu, tele.ModeHTML); err != nil {
		return err
	}
	h.rememberAnswer(c, target, answer, question, previous)
	return nil
}
