package worker

import (
	"context"
	"fmt"
	"strings"
	"time"

	tele "gopkg.in/telebot.v3"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type notificationMessage struct {
	Text  string
	Items []domain.NotificationDelivery
}

const notificationTelegramLimit = 4000

func notificationDigestBatches(items []domain.NotificationDelivery, languages ...localization.Language) []notificationMessage {
	if len(items) == 0 {
		return nil
	}
	header := localization.First(languages).Text("🔔 Изменение расписания\n")
	batches := make([]notificationMessage, 0, 1)
	currentSections := make([]string, 0, len(items))
	currentItems := make([]domain.NotificationDelivery, 0, len(items))
	currentLength := len([]rune(header))

	flush := func() {
		if len(currentItems) == 0 {
			return
		}
		batches = append(batches, notificationMessage{
			Text:  notificationSections(header, currentSections),
			Items: append([]domain.NotificationDelivery(nil), currentItems...),
		})
		currentSections = currentSections[:0]
		currentItems = currentItems[:0]
		currentLength = len([]rune(header))
	}

	for _, item := range items {
		if item.Summary == "" {
			currentItems = append(currentItems, item)
			continue
		}
		summaryRunes := []rune(item.Summary)
		if len(summaryRunes) > 2800 {
			summaryRunes = append(summaryRunes[:2800], '…')
		}
		hint := localization.First(languages).Text("Откройте /settings и выберите эту группу, чтобы посмотреть актуальное расписание.")
		if item.IsDefault {
			hint = localization.First(languages).Text("Откройте /week, чтобы посмотреть актуальное расписание.")
		}
		if len(item.Dates) > 0 {
			hint = localization.First(languages).Text("Откройте нужный день кнопкой под сообщением.")
		}
		section := fmt.Sprintf("\n%s · %s\n%s\n\n%s\n", item.UniversityName, item.GroupName, string(summaryRunes), hint)
		sectionLength := len([]rune(section))
		if len(currentItems) > 0 && currentLength+sectionLength > notificationTelegramLimit {
			flush()
		}
		currentSections = append(currentSections, section)
		currentItems = append(currentItems, item)
		currentLength += sectionLength
	}
	flush()
	return batches
}

func notificationText(item domain.NotificationDelivery) string {
	return notificationDigestBatches([]domain.NotificationDelivery{item})[0].Text
}

func notificationSections(header string, sections []string) string {
	if len(sections) == 0 {
		return ""
	}
	return header + strings.Join(sections, "")
}

func changeNavigation(items []domain.NotificationDelivery, languages ...localization.Language) *tele.ReplyMarkup {
	menu := &tele.ReplyMarkup{}
	rows := []tele.Row{}
	seen := map[string]bool{}
	for _, item := range items {
		for _, date := range item.Dates {
			key := item.TargetToken + date
			if seen[key] || len(rows) >= 6 {
				continue
			}
			seen[key] = true
			parsed, err := time.Parse("20060102", date)
			if err != nil {
				continue
			}
			label := localization.First(languages).Text("Открыть ") + parsed.Format("02.01")
			if item.GroupName != "" {
				label += " · " + item.GroupName
			}
			rows = append(rows, menu.Row(menu.Data(label, "schedule_date", parsed.Format(time.DateOnly), item.TargetToken)))
		}
	}
	if len(rows) == 0 {
		return nil
	}
	menu.Inline(rows...)
	return menu
}

func (w *NotificationWorker) deliveryLanguage(ctx context.Context, userID string) (localization.Language, error) {
	reader, ok := w.repository.(interface {
		Language(context.Context, string) (string, error)
	})
	if !ok {
		return localization.Russian, nil
	}
	value, err := reader.Language(ctx, userID)
	return localization.Language(value), err
}
