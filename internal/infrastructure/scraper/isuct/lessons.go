package isuct

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func parseScheduleTable(htmlBody, gid, semesterID string) ([]domain.Lesson, error) {
	if strings.TrimSpace(htmlBody) == "" {
		return nil, nil
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlBody))
	if err != nil {
		return nil, err
	}
	table := doc.Find("table.schedule").First()
	if table.Length() == 0 {
		return nil, errors.New("schedule table not found in HTML")
	}
	rows := table.Find("tr")
	if rows.Length() <= 2 {
		return nil, nil
	}

	var lessons []domain.Lesson
	currentWeekType := domain.WeekTypeOdd
	now := time.Now()
	rows.Each(func(rowIndex int, row *goquery.Selection) {
		if rowIndex < 2 {
			return
		}
		cells := row.ChildrenFiltered("td")
		if cells.Length() == 0 {
			return
		}

		cellOffset := 0
		first := cells.Eq(0)
		if _, ok := first.Attr("rowspan"); ok && !first.HasClass("time") {
			switch strings.TrimSpace(first.Text()) {
			case "1":
				currentWeekType = domain.WeekTypeOdd
			case "2":
				currentWeekType = domain.WeekTypeEven
			}
			cellOffset = 1
		}
		if cells.Length() <= cellOffset || !cells.Eq(cellOffset).HasClass("time") {
			return
		}
		tm := reTime.FindStringSubmatch(strings.TrimSpace(cells.Eq(cellOffset).Text()))
		if tm == nil {
			return
		}
		timeStart, timeEnd := tm[1], tm[2]
		for col := 0; col < len(colToDayOfWeek); col++ {
			cellIndex := cellOffset + 1 + col
			if cellIndex >= cells.Length() {
				break
			}
			cell := cells.Eq(cellIndex)
			rawText := cellText(cell)
			if strings.TrimSpace(strings.ReplaceAll(rawText, "\u00a0", "")) == "" {
				continue
			}
			cssClass := lessonCSSClass(cell)
			lessonType := domain.LessonTypeOther
			if cssClass != "" {
				lessonType = cssToLessonType[cssClass]
			}
			subject, teacher, room, validFrom, validTo, ok := parseCell(rawText, cssClass)
			if !ok || subject == "" {
				continue
			}
			from, to := validFrom, validTo
			lessons = append(lessons, domain.Lesson{
				ID:           lessonStableID(gid, colToDayOfWeek[col], timeStart, subject, teacher, room, string(currentWeekType), validFrom, validTo),
				UniversityID: UniversityID,
				SemesterID:   semesterID,
				DayOfWeek:    colToDayOfWeek[col],
				TimeStart:    timeStart,
				TimeEnd:      timeEnd,
				WeekType:     currentWeekType,
				Subject:      subject,
				Type:         lessonType,
				Teacher:      teacher,
				Room:         room,
				GroupID:      gid,
				Subgroup:     0,
				ValidFrom:    &from,
				ValidTo:      &to,
				UpdatedAt:    now,
			})
		}
	})
	return lessons, nil
}

func parseCell(rawText, _ string) (subject, teacher, room string, validFrom, validTo time.Time, ok bool) {
	text := reSpaces.ReplaceAllString(strings.TrimSpace(rawText), " ")
	dm := reDates.FindStringSubmatch(text)
	if dm == nil {
		return
	}
	var err error
	if validFrom, err = time.Parse("02.01.2006", dm[1]); err != nil {
		return
	}
	if validTo, err = time.Parse("02.01.2006", dm[2]); err != nil {
		return
	}
	dateIndex := reDates.FindStringIndex(text)
	mainPart := strings.TrimSpace(text[:dateIndex[0]])

	splitIndex, splitLength := -1, 0
	for _, abbreviation := range typeAbbrevs {
		if index := strings.LastIndex(mainPart, abbreviation); index > splitIndex {
			splitIndex, splitLength = index, len(abbreviation)
		}
	}
	if splitIndex < 0 {
		return strings.TrimSpace(mainPart), "", "", validFrom, validTo, true
	}

	beforeType := mainPart[:splitIndex]
	room = strings.TrimSpace(mainPart[splitIndex+splitLength:])
	if match := reTeacher.FindStringSubmatchIndex(beforeType); match != nil {
		subject = strings.TrimSpace(beforeType[:match[0]])
		teacher = strings.TrimSpace(beforeType[match[2]:match[3]])
	} else {
		subject = strings.TrimSpace(beforeType)
	}
	return subject, teacher, room, validFrom, validTo, true
}

func cellText(cell *goquery.Selection) string {
	html, _ := cell.Html()
	html = strings.ReplaceAll(html, "<br/>", "\n")
	html = strings.ReplaceAll(html, "<br />", "\n")
	html = strings.ReplaceAll(html, "<br>", "\n")
	return strings.TrimSpace(reTags.ReplaceAllString(html, ""))
}

func lessonCSSClass(cell *goquery.Selection) string {
	for class := range cssToLessonType {
		if cell.HasClass(class) {
			return class
		}
	}
	return ""
}

func lessonStableID(gid string, day int, start, subject, teacher, room, weekType string, validFrom, validTo time.Time) string {
	key := fmt.Sprintf("%s|%d|%s|%s|%s|%s|%s|%s|%s", gid, day, start, subject, teacher, room, weekType, validFrom.Format("2006-01-02"), validTo.Format("2006-01-02"))
	hash := sha256.Sum256([]byte(key))
	return fmt.Sprintf("%x", hash[:12])
}
