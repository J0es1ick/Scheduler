package scheduleview

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

func drawWrapped(canvas *image.RGBA, face font.Face, ink color.Color, x, y, width, lineHeight int, value string, maxLines int) int {
	lines := wrap(face, value, width)
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		last := strings.TrimSpace(lines[len(lines)-1])
		for textWidth(face, last+"…") > width && len([]rune(last)) > 1 {
			runes := []rune(last)
			last = string(runes[:len(runes)-1])
		}
		lines[len(lines)-1] = strings.TrimSpace(last) + "…"
	}
	for _, line := range lines {
		drawText(canvas, face, ink, x, y, line)
		y += lineHeight
	}
	return y
}

func wrap(face font.Face, value string, width int) []string {
	words := strings.Fields(value)
	if len(words) == 0 {
		return nil
	}
	lines := make([]string, 0, len(words))
	current := ""
	for _, word := range words {
		chunks := breakWord(face, word, width)
		for chunkIndex, chunk := range chunks {
			if current == "" {
				current = chunk
			} else if chunkIndex == 0 && textWidth(face, current+" "+chunk) <= width {
				current += " " + chunk
			} else {
				lines = append(lines, current)
				current = chunk
			}
			if chunkIndex < len(chunks)-1 {
				lines = append(lines, current)
				current = ""
			}
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

func breakWord(face font.Face, word string, width int) []string {
	if textWidth(face, word) <= width {
		return []string{word}
	}
	result := make([]string, 0, 2)
	current := make([]rune, 0, len([]rune(word)))
	for _, character := range word {
		candidate := string(append(current, character))
		if len(current) > 0 && textWidth(face, candidate) > width {
			result = append(result, string(current))
			current = current[:0]
		}
		current = append(current, character)
	}
	if len(current) > 0 {
		result = append(result, string(current))
	}
	return result
}

func drawText(canvas *image.RGBA, face font.Face, ink color.Color, x, baseline int, value string) {
	drawer := font.Drawer{Dst: canvas, Src: image.NewUniform(ink), Face: face, Dot: fixed.P(x, baseline)}
	drawer.DrawString(value)
}

func clippedCanvas(canvas *image.RGBA, bounds image.Rectangle) *image.RGBA {
	bounds = bounds.Intersect(canvas.Bounds())
	return canvas.SubImage(bounds).(*image.RGBA)
}

func drawCentered(canvas *image.RGBA, face font.Face, ink color.Color, minX, maxX, baseline int, value string) {
	drawText(canvas, face, ink, minX+(maxX-minX-textWidth(face, value))/2, baseline, value)
}

func textWidth(face font.Face, value string) int {
	return font.MeasureString(face, value).Ceil()
}

func fillRect(canvas *image.RGBA, rectangle image.Rectangle, fill color.Color) {
	draw.Draw(canvas, rectangle, &image.Uniform{fill}, image.Point{}, draw.Src)
}

func strokeRect(canvas *image.RGBA, rectangle image.Rectangle, ink color.Color, thickness int) {
	fillRect(canvas, image.Rect(rectangle.Min.X, rectangle.Min.Y, rectangle.Max.X, rectangle.Min.Y+thickness), ink)
	fillRect(canvas, image.Rect(rectangle.Min.X, rectangle.Max.Y-thickness, rectangle.Max.X, rectangle.Max.Y), ink)
	fillRect(canvas, image.Rect(rectangle.Min.X, rectangle.Min.Y, rectangle.Min.X+thickness, rectangle.Max.Y), ink)
	fillRect(canvas, image.Rect(rectangle.Max.X-thickness, rectangle.Min.Y, rectangle.Max.X, rectangle.Max.Y), ink)
}

func strokeVertical(canvas *image.RGBA, x, minY, maxY int, ink color.Color) {
	fillRect(canvas, image.Rect(x, minY, x+1, maxY), ink)
}

func strokeHorizontal(canvas *image.RGBA, minX, maxX, y int, ink color.Color) {
	fillRect(canvas, image.Rect(minX, y, maxX, y+1), ink)
}

func hex(value string) color.RGBA {
	var r, g, b uint8
	_, _ = fmt.Sscanf(value, "%02x%02x%02x", &r, &g, &b)
	return color.RGBA{R: r, G: g, B: b, A: 255}
}
