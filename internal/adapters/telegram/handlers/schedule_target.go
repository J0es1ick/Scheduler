package handlers

import (
	"context"
	"errors"
	"html"
	"log/slog"
	"time"

	tgbotapi "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/dto"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/keyboards"
	"github.com/SchedulerTeam/Scheduler/internal/adapters/telegram/scheduletext"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func (h *Handler) sourceFreshnessText(universityID string, languages ...localization.Language) string {
	ctx, cancel := reqCtx()
	defer cancel()
	freshness, err := h.UniversityService.GetSourceFreshness(ctx, universityID)
	if err != nil || freshness == nil {
		return localization.First(languages).Text("\nИсточник: данные сервиса; время обновления недоступно.")
	}
	result := localization.First(languages).Text("\nИсточник: ") + html.EscapeString(freshness.ScheduleURL)
	if freshness.LastSuccess == nil {
		return result + localization.First(languages).Text("\nПоследнее успешное обновление ещё не зафиксировано.")
	}
	label := localization.First(languages).Text("Опубликовано: ")
	if freshness.State == "stale" {
		result += localization.First(languages).Text("\nОбновление задерживается. Данные могут быть устаревшими.")
	}
	if freshness.State == "error" {
		result += localization.First(languages).Text("\nИсточник временно недоступен; показана последняя публикация.")
	}
	if freshness.State == "disabled" {
		result += localization.First(languages).Text("\nАвтообновление приостановлено.")
	}
	return result + "\n" + label + freshness.LastSuccess.In(h.universityLocation(ctx, universityID)).Format("02.01.2006 15:04 MST")
}

func (h *Handler) universityLocation(ctx context.Context, universityID string) *time.Location {
	university, err := h.UniversityService.GetByID(ctx, universityID)
	if err != nil || university == nil || university.Timezone == "" {
		return time.Local
	}
	location, err := time.LoadLocation(university.Timezone)
	if err != nil {
		return time.Local
	}
	return location
}

func (h *Handler) targetNow(ctx context.Context, target *scheduleTarget) time.Time {
	return time.Now().In(h.universityLocation(ctx, target.UniversityID))
}

func (h *Handler) sendSingleDayForTarget(
	ctx context.Context,
	c tgbotapi.Context,
	day dto.DaySchedule,
	target *scheduleTarget,
) error {
	markup := scheduleDayNavigationForTarget(day.Date, target, isGroupChat(c))
	return h.sendScheduleView(ctx, c, []dto.DaySchedule{day}, target, day.Date, 1, markup, "")
}

func scheduleDayNavigationForTarget(date time.Time, target *scheduleTarget, groupChat bool) *tgbotapi.ReplyMarkup {
	if target.TeacherName != "" {
		return keyboards.TeacherScheduleDayNavigation(date, target.TeacherName, target.navigationReference())
	}
	return keyboards.ScheduleDayNavigation(date, target.GroupName, groupChat, target.GroupID, target.navigationReference())
}

func scheduleWeekNavigationForTarget(
	from time.Time,
	target *scheduleTarget,
	groupChat bool,
	daysCount int,
) *tgbotapi.ReplyMarkup {
	if target.TeacherName != "" {
		return keyboards.TeacherScheduleWeekNavigation(from, target.TeacherName, daysCount, target.navigationReference())
	}
	return keyboards.ScheduleWeekNavigation(from, target.GroupName, groupChat, target.GroupID, daysCount, target.navigationReference())
}

func (h *Handler) hideScheduleKeyboard(ctx context.Context, c tgbotapi.Context) (*tgbotapi.Message, error) {
	return h.sendTelegram(ctx, c, c.Recipient(), localization.Telegram(c).Text("Открываю расписание…"), &tgbotapi.ReplyMarkup{RemoveKeyboard: true}, tgbotapi.Silent)
}

func (h *Handler) sendScheduleMessage(
	c tgbotapi.Context,
	content any,
	markup *tgbotapi.ReplyMarkup,
) error {
	if isGroupChat(c) {
		return c.Send(content, markup, tgbotapi.ModeHTML)
	}

	ctx, cancel := reqCtx(c)
	defer cancel()
	keyboardNotice, err := h.hideScheduleKeyboard(ctx, c)
	if err != nil {
		return err
	}
	defer func() {
		if err := h.deleteTelegram(ctx, c, keyboardNotice); err != nil {
			slog.Debug("delete keyboard notice failed", "err", err)
		}
	}()

	_, err = h.sendTelegram(ctx, c, c.Recipient(), content, markup, tgbotapi.ModeHTML)
	return err
}

func (h *Handler) getScheduleForTarget(
	ctx context.Context,
	target *scheduleTarget,
	from time.Time,
	to time.Time,
) ([]dto.DaySchedule, error) {
	var data map[time.Time][]domain.Lesson
	var err error
	if target.TeacherName != "" {
		data, err = h.ScheduleService.GetScheduleForTeacherRange(ctx, target.UniversityID, target.TeacherName, from, to)
	} else {
		data, err = h.ScheduleService.GetScheduleForGroupRange(ctx, target.GroupID, from, to)
	}
	if err != nil {
		return nil, err
	}
	if target.UserID != "" && !target.Public {
		if personal, ok := h.ScheduleService.(interface {
			PersonalizeSchedule(context.Context, string, string, string, string, map[time.Time][]domain.Lesson) (map[time.Time][]domain.Lesson, error)
		}); ok {
			data, err = personal.PersonalizeSchedule(ctx, target.UserID, target.GroupID, target.UniversityID, target.TeacherName, data)
			if err != nil {
				return nil, err
			}
		}
	}
	if target.Subgroup > 0 {
		for date, dayLessons := range data {
			lessons := dayLessons[:0]
			for _, lesson := range dayLessons {
				if lesson.Subgroup == 0 || lesson.Subgroup == target.Subgroup {
					lessons = append(lessons, lesson)
				}
			}
			data[date] = lessons
		}
	}
	return scheduletext.OrderedDays(data), nil
}

func sendScheduleLoadError(c tgbotapi.Context, err error) error {
	slog.Error("schedule is temporarily unavailable", "err", err)
	message := localization.Telegram(c).Text("Не удалось загрузить расписание. Попробуйте ещё раз через несколько минут.")
	if c.Callback() != nil {
		if respondErr := c.Respond(&tgbotapi.CallbackResponse{Text: message, ShowAlert: true}); respondErr != nil {
			return errors.Join(err, respondErr)
		}
		return nil
	}
	if sendErr := c.Send(message); sendErr != nil {
		return errors.Join(err, sendErr)
	}
	return nil
}
