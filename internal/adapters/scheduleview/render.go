package scheduleview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"

	"github.com/SchedulerTeam/Scheduler/internal/adapters/localization"
	"github.com/SchedulerTeam/Scheduler/internal/domain"
)

type Day struct {
	Date    time.Time
	Lessons []domain.Lesson
}

type Request struct {
	Language                localization.Language
	TimeSlots               []domain.LessonTimeSlot
	University              string
	Group                   string
	From                    time.Time
	Days                    int
	Schedule                []Day
	ShowGroupNames          bool
	NormalizeResearchBlocks bool
}

var (
	canvasColor = hex("f5f1e8")
	panelColor  = hex("fffdf8")
	lineColor   = hex("d8d1c4")
	textColor   = hex("292722")
	mutedColor  = hex("756f65")
	headerColor = hex("eadba8")
)

type faces struct {
	title  font.Face
	header font.Face
	body   font.Face
	small  font.Face
}

const (
	maxConcurrentPNGRenders = 4
	maxRenderDays           = 14
	maxLessonsPerRenderDay  = 32
	maxLessonsPerRender     = 224
	maxRenderPixels         = 25_000_000
)

var ErrRenderLimit = errors.New("schedule exceeds visual rendering limits")

var pngRenderSlots = make(chan struct{}, maxConcurrentPNGRenders)

func RenderPNG(request Request) ([]byte, error) {
	return RenderPNGContext(context.Background(), request)
}

func RenderPNGContext(ctx context.Context, request Request) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case pngRenderSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-pngRenderSlots }()

	if request.Days <= 0 {
		request.Days = 1
	}
	if request.Days > maxRenderDays {
		return nil, fmt.Errorf("%w: %d days", ErrRenderLimit, request.Days)
	}
	days := completeDays(request)
	if err := validateRenderSize(request, days); err != nil {
		return nil, err
	}
	fontFaces, err := loadFaces()
	if err != nil {
		return nil, err
	}
	var imageValue *image.RGBA
	if request.Days == 1 {
		imageValue = renderDay(request, days[0], fontFaces)
	} else {
		imageValue = renderWeeks(request, days, fontFaces)
	}
	var output bytes.Buffer
	if err = png.Encode(&output, imageValue); err != nil {
		return nil, fmt.Errorf("encode schedule PNG: %w", err)
	}
	return output.Bytes(), nil
}

func validateRenderSize(request Request, days []Day) error {
	total := 0
	for _, day := range days {
		if len(day.Lessons) > maxLessonsPerRenderDay {
			return fmt.Errorf("%w: %s has %d lessons", ErrRenderLimit, day.Date.Format(time.DateOnly), len(day.Lessons))
		}
		total += len(day.Lessons)
	}
	if total > maxLessonsPerRender {
		return fmt.Errorf("%w: %d lessons", ErrRenderLimit, total)
	}
	width, height := renderDimensions(request, days)
	if width <= 0 || height <= 0 || int64(width)*int64(height) > maxRenderPixels {
		return fmt.Errorf("%w: %dx%d pixels", ErrRenderLimit, width, height)
	}
	return nil
}

func renderDimensions(request Request, days []Day) (int, int) {
	if request.Days == 1 {
		return 1100, 213 + max(1, len(dayEntries(request, days[0])))*145
	}
	height := 150 + 45
	weekCount := (len(days) + 6) / 7
	height += max(0, weekCount-1) * 34
	for index := 0; index < weekCount; index++ {
		from := index * 7
		to := min(from+7, len(days))
		height += weekHeight(days[from:to], request.NormalizeResearchBlocks, request.TimeSlots)
	}
	return 1900, height
}

func loadFaces() (*faces, error) {
	regular, err := opentype.Parse(goregular.TTF)
	if err != nil {
		return nil, fmt.Errorf("parse regular font: %w", err)
	}
	bold, err := opentype.Parse(gobold.TTF)
	if err != nil {
		return nil, fmt.Errorf("parse bold font: %w", err)
	}
	face := func(value *sfnt.Font, size float64) (font.Face, error) {
		return opentype.NewFace(value, &opentype.FaceOptions{Size: size, DPI: 96, Hinting: font.HintingFull})
	}
	title, err := face(bold, 25)
	if err != nil {
		return nil, err
	}
	header, err := face(bold, 16)
	if err != nil {
		return nil, err
	}
	body, err := face(regular, 14)
	if err != nil {
		return nil, err
	}
	small, err := face(regular, 11)
	if err != nil {
		return nil, err
	}
	return &faces{title: title, header: header, body: body, small: small}, nil
}

func completeDays(request Request) []Day {
	byDate := make(map[string][]domain.Lesson, len(request.Schedule))
	for _, day := range request.Schedule {
		byDate[day.Date.Format("2006-01-02")] = day.Lessons
	}
	days := make([]Day, request.Days)
	for index := range days {
		date := request.From.AddDate(0, 0, index)
		days[index] = Day{Date: date, Lessons: byDate[date.Format("2006-01-02")]}
	}
	return days
}

func weekdayShort(date time.Time) string {
	names := []string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"}
	return names[int(date.Weekday())]
}

func sameDate(left, right time.Time) bool {
	ly, lm, ld := left.Date()
	ry, rm, rd := right.Date()
	return ly == ry && lm == rm && ld == rd
}
