package scheduleview

import (
	"image"
	"image/draw"
	"strings"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

func renderWeeks(request Request, days []Day, faces *faces) *image.RGBA {
	const (
		width        = 1900
		titleHeight  = 150
		weekGap      = 34
		bottomMargin = 45
	)
	weekCount := (len(days) + 6) / 7
	heights := make([]int, weekCount)
	for index := 0; index < weekCount; index++ {
		from := index * 7
		to := min(from+7, len(days))
		heights[index] = weekHeight(days[from:to], request.NormalizeResearchBlocks, request.TimeSlots)
	}
	height := titleHeight + bottomMargin + (weekCount-1)*weekGap
	for _, value := range heights {
		height += value
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{canvasColor}, image.Point{}, draw.Src)
	drawTitle(canvas, request, request.From, request.From.AddDate(0, 0, request.Days-1), faces)
	y := titleHeight
	for index := 0; index < weekCount; index++ {
		from := index * 7
		to := min(from+7, len(days))
		renderWeek(canvas, image.Pt(30, y), width-60, days[from:to], faces, request.NormalizeResearchBlocks, request.ShowGroupNames, request.Language, request.TimeSlots)
		y += heights[index] + weekGap
	}
	return canvas
}

func weekHeight(days []Day, normalizeResearch bool, reference ...[]domain.LessonTimeSlot) int {
	slots := weekSlots(days, normalizeResearch, reference...)
	if len(slots) == 0 {
		return 72 + 140
	}
	height := 72
	for _, slot := range slots {
		height += slotHeight(days, slot, normalizeResearch)
	}
	return height
}

func renderWeek(canvas *image.RGBA, origin image.Point, width int, days []Day, faces *faces, normalizeResearch bool, showGroupNames bool, lang localization.Language, reference ...[]domain.LessonTimeSlot) {
	const timeWidth = 145
	height := weekHeight(days, normalizeResearch, reference...)
	panel := image.Rect(origin.X, origin.Y, origin.X+width, origin.Y+height)
	fillRect(canvas, panel, panelColor)
	strokeRect(canvas, panel, lineColor, 2)
	columnWidth := (width - timeWidth) / len(days)
	fillRect(canvas, image.Rect(panel.Min.X, panel.Min.Y, panel.Max.X, panel.Min.Y+72), headerColor)
	drawText(canvas, faces.header, textColor, panel.Min.X+20, panel.Min.Y+43, lang.Text("Время"))
	for index, day := range days {
		x := panel.Min.X + timeWidth + index*columnWidth
		strokeVertical(canvas, x, panel.Min.Y, panel.Max.Y, lineColor)
		label := lang.Text(weekdayShort(day.Date)) + "  " + day.Date.Format("02.01")
		drawCentered(canvas, faces.header, textColor, x, x+columnWidth, panel.Min.Y+43, label)
	}
	slots := weekSlots(days, normalizeResearch, reference...)
	y := panel.Min.Y + 72
	for _, slot := range slots {
		rowHeight := slotHeight(days, slot, normalizeResearch)
		strokeHorizontal(canvas, panel.Min.X, panel.Max.X, y, lineColor)
		drawCentered(canvas, faces.header, textColor, panel.Min.X, panel.Min.X+timeWidth, y+46, slot.start)
		drawCentered(canvas, faces.small, mutedColor, panel.Min.X, panel.Min.X+timeWidth, y+72, slot.end)
		for dayIndex, day := range days {
			cell := image.Rect(
				panel.Min.X+timeWidth+dayIndex*columnWidth+1,
				y+1,
				panel.Min.X+timeWidth+(dayIndex+1)*columnWidth,
				y+rowHeight,
			)
			lessons := lessonsAt(day.Lessons, slot, normalizeResearch)
			if len(lessons) == 0 {
				if label := emptySlotLabel(day.Lessons, slot, normalizeResearch); label != "" {
					drawCentered(canvas, faces.small, mutedColor, cell.Min.X, cell.Max.X, cell.Min.Y+rowHeight/2, label)
				}
				continue
			}
			subHeight := cell.Dy() / len(lessons)
			for lessonIndex, lesson := range lessons {
				sub := image.Rect(cell.Min.X, cell.Min.Y+lessonIndex*subHeight, cell.Max.X, cell.Min.Y+(lessonIndex+1)*subHeight)
				fillRect(canvas, sub, lessonTypeColor(lesson.Type))
				if lessonIndex > 0 {
					strokeHorizontal(canvas, sub.Min.X, sub.Max.X, sub.Min.Y, lineColor)
				}
				clipped := clippedCanvas(canvas, sub.Inset(2))
				lineY := drawWrapped(clipped, faces.header, textColor, sub.Min.X+9, sub.Min.Y+22, sub.Dx()-18, 18, visualSubject(lesson.Subject), 3)
				details := visualLessonDetailsWithOptions(lesson, slot, showGroupNames, lang)
				if details != "" && lineY < sub.Max.Y-15 {
					drawWrapped(clipped, faces.small, mutedColor, sub.Min.X+9, lineY+5, sub.Dx()-18, 15, details, 3)
				}
			}
		}
		y += rowHeight
	}
	emptyStateY := panel.Min.Y + 72 + min(70, max(45, (panel.Dy()-72)/3))
	for dayIndex, day := range days {
		if len(day.Lessons) != 0 {
			continue
		}
		minX := panel.Min.X + timeWidth + dayIndex*columnWidth
		drawCentered(canvas, faces.small, mutedColor, minX, minX+columnWidth, emptyStateY, lang.Text("Занятий нет"))
	}
}

type timeSlot struct{ start, end string }

func weekSlots(days []Day, normalizeResearch bool, reference ...[]domain.LessonTimeSlot) []timeSlot {
	unique := map[timeSlot]struct{}{}
	for _, day := range days {
		for _, lesson := range day.Lessons {
			unique[visualTimeSlot(lesson, normalizeResearch)] = struct{}{}
		}
	}
	result := make([]timeSlot, 0, len(unique))
	for slot := range unique {
		result = append(result, slot)
	}
	var grid []domain.LessonTimeSlot
	if len(reference) > 0 {
		grid = reference[0]
	}
	return fillTimeGrid(result, grid)
}

func lessonsAt(lessons []domain.Lesson, slot timeSlot, normalizeResearch bool) []domain.Lesson {
	result := make([]domain.Lesson, 0, 2)
	for _, lesson := range lessons {
		if visualTimeSlot(lesson, normalizeResearch).start == slot.start {
			result = append(result, lesson)
		}
	}
	return result
}

func visualTimeSlot(lesson domain.Lesson, normalizeResearch bool) timeSlot {
	if normalizeResearch && lesson.TimeStart == "08:00" && isResearchWork(lesson.Subject) {
		return timeSlot{start: "08:00", end: "09:35"}
	}
	return timeSlot{start: lesson.TimeStart, end: lesson.TimeEnd}
}

func isResearchWork(subject string) bool {
	return strings.Contains(strings.ToLower(subject), "научно-исследовательск")
}

func visualSubject(subject string) string {
	value := strings.TrimSpace(subject)
	value = strings.TrimSpace(strings.TrimSuffix(value, "- - -"))
	return value
}

func slotHeight(days []Day, slot timeSlot, normalizeResearch bool) int {
	maximum := 1
	for _, day := range days {
		maximum = max(maximum, len(lessonsAt(day.Lessons, slot, normalizeResearch)))
	}
	return maximum * 140
}
