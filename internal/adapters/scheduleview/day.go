package scheduleview

import (
	"image"
	"image/draw"
	"strings"
)

func renderDay(request Request, day Day, faces *faces) *image.RGBA {
	const (
		width        = 1100
		lessonHeight = 145
		timeWidth    = 145
		rowGap       = 12
		innerPadding = 20
	)
	entries := dayEntries(request, day)
	height := 213 + max(1, len(entries))*lessonHeight
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{canvasColor}, image.Point{}, draw.Src)
	drawTitle(canvas, request, day.Date, day.Date, faces)
	panel := image.Rect(35, 150, width-35, height-35)
	fillRect(canvas, panel, panelColor)
	strokeRect(canvas, panel, lineColor, 2)
	if len(entries) == 0 {
		metrics := faces.header.Metrics()
		baseline := panel.Min.Y + (panel.Dy()-(metrics.Ascent+metrics.Descent).Ceil())/2 + metrics.Ascent.Ceil()
		drawCentered(canvas, faces.header, mutedColor, panel.Min.X, panel.Max.X, baseline, request.Language.Text("Занятий нет"))
		return canvas
	}
	y := panel.Min.Y + innerPadding
	for _, entry := range entries {
		row := image.Rect(panel.Min.X+innerPadding, y, panel.Max.X-innerPadding, y+lessonHeight-rowGap)
		timeRect := image.Rect(row.Min.X, row.Min.Y, row.Min.X+timeWidth, row.Max.Y)
		lessonRect := image.Rect(timeRect.Max.X+rowGap, row.Min.Y, row.Max.X, row.Max.Y)
		fillRect(canvas, timeRect, headerColor)
		strokeRect(canvas, timeRect, lineColor, 1)
		if entry.lesson == nil {
			drawCentered(canvas, faces.header, textColor, timeRect.Min.X, timeRect.Max.X, timeRect.Min.Y+52, entry.slot.start)
			drawCentered(canvas, faces.body, mutedColor, timeRect.Min.X, timeRect.Max.X, timeRect.Min.Y+82, entry.slot.end)
			label := emptySlotLabel(day.Lessons, entry.slot, false)
			if label == "Окно" {
				label = "Окно — занятий нет"
			} else if label == "" {
				label = "Занятий нет"
			}
			drawCentered(canvas, faces.header, mutedColor, lessonRect.Min.X, lessonRect.Max.X, lessonRect.Min.Y+70, request.Language.Text(label))
			y += lessonHeight
			continue
		}
		lesson := *entry.lesson
		fillRect(canvas, lessonRect, lessonTypeColor(lesson.Type))
		strokeRect(canvas, lessonRect, lineColor, 1)
		slot := entry.slot
		drawCentered(canvas, faces.header, textColor, timeRect.Min.X, timeRect.Max.X, timeRect.Min.Y+52, slot.start)
		drawCentered(canvas, faces.body, mutedColor, timeRect.Min.X, timeRect.Max.X, timeRect.Min.Y+82, slot.end)
		clipped := clippedCanvas(canvas, lessonRect.Inset(2))
		drawText(clipped, faces.body, mutedColor, lessonRect.Min.X+18, lessonRect.Min.Y+27,
			strings.ToUpper(request.Language.Text(lessonTypeName(lesson.Type))))
		lineY := drawWrapped(clipped, faces.header, textColor, lessonRect.Min.X+18, lessonRect.Min.Y+57,
			lessonRect.Dx()-36, 22, visualSubject(lesson.Subject), 2)
		details := visualLessonDetailsWithOptions(lesson, slot, request.ShowGroupNames, request.Language)
		if details != "" {
			drawWrapped(clipped, faces.body, mutedColor, lessonRect.Min.X+18, lineY+7, lessonRect.Dx()-36, 20, details, 2)
		}
		y += lessonHeight
	}
	return canvas
}
