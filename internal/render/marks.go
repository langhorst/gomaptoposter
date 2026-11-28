package render

import (
	"encoding/hex"
	"fmt"
	"image/color"
	"strings"

	"github.com/tdewolff/canvas"

	"gomaptoposter/internal/mark"
	"gomaptoposter/internal/theme"
)

// ValidateMarks validates color references against every selected theme before
// any network-backed map work starts.
func ValidateMarks(marks []mark.Mark, themes []theme.Theme) error {
	for i, m := range marks {
		if err := validateColorReference(m.SymbolColor, themes); err != nil {
			return fmt.Errorf("mark %d symbol color: %w", i+1, err)
		}
		if err := validateColorReference(m.NameColor, themes); err != nil {
			return fmt.Errorf("mark %d name color: %w", i+1, err)
		}
	}
	return nil
}

func validateColorReference(value string, themes []theme.Theme) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if strings.HasPrefix(value, "#") {
		hexValue := strings.TrimPrefix(value, "#")
		if len(hexValue) == 3 {
			hexValue = strings.Repeat(string(hexValue[0]), 2) + strings.Repeat(string(hexValue[1]), 2) + strings.Repeat(string(hexValue[2]), 2)
		}
		if len(hexValue) != 6 || func() bool { _, err := hex.DecodeString(hexValue); return err != nil }() {
			return fmt.Errorf("invalid hex color %q", value)
		}
		return nil
	}
	for _, t := range themes {
		if _, ok := t.ColorField(value); !ok {
			return fmt.Errorf("theme color field %q is not available in theme %q", value, t.Name)
		}
	}
	return nil
}

func resolveMarkColor(value string, t theme.Theme) color.RGBA {
	value = strings.TrimSpace(value)
	if value == "" {
		value = t.MarkDefaultColor()
	} else if !strings.HasPrefix(value, "#") {
		if field, ok := t.ColorField(value); ok {
			value = field
		}
	}
	return theme.ParseHex(value)
}

func drawMarks(ctx *canvas.Context, p Params, w, h, sx, sy float64, toCanvas func(float64, float64) (float64, float64)) {
	if len(p.Marks) == 0 || p.Faces == nil {
		return
	}
	page := canvas.Rect{X0: 0, Y0: 0, X1: w, Y1: h}
	for _, m := range p.Marks {
		x, y := markCanvasPoint(m, w, h, toCanvas)

		faceSet := p.Faces
		if m.NameFont != "" && p.MarkFaces != nil {
			if custom := p.MarkFaces[m.NameFont]; custom != nil {
				faceSet = custom
			}
		}
		symbolFamily := faceSet.Symbols
		if symbolFamily == nil {
			symbolFamily = faceSet.Bold
		}
		symbolFace := symbolFamily.Face(m.SymbolSize, resolveMarkColor(m.SymbolColor, p.Theme), canvas.FontRegular)
		symbol, err := mark.Lookup(m.Symbol)
		if err != nil {
			continue
		}
		symbolText := canvas.NewTextLine(symbolFace, symbol.Glyph, canvas.Center)
		symbolBounds := symbolText.Bounds().Translate(x, y)
		if intersects(symbolBounds, page) {
			ctx.DrawText(x, y, symbolText)
		}

		if m.Name == "" || m.Position == "none" {
			continue
		}
		nameFace := faceSet.Bold.Face(m.NameSize, resolveMarkColor(m.NameColor, p.Theme), canvas.FontRegular)
		offsetX, offsetY := labelOffset(m.Position, sx, sy)
		for _, candidate := range labelCandidates(m.Position, x, y, w, h) {
			text, tx, ty := positionedText(nameFace, m.Name, candidate, x, y, offsetX, offsetY)
			bounds := text.Bounds().Translate(tx, ty)
			if contains(page, bounds) {
				ctx.DrawText(tx, ty, text)
				break
			}
		}
	}
}

func labelOffset(position string, sx, sy float64) (float64, float64) {
	if position == "left" || position == "right" {
		return 50 * sx, 50 * sy
	}
	if position == "top" || position == "bottom" {
		return 25 * sx, 25 * sy
	}
	return 50 * sx, 25 * sy
}

func markCanvasPoint(m mark.Mark, w, h float64, toCanvas func(float64, float64) (float64, float64)) (float64, float64) {
	if m.Center {
		return w / 2, h / 2
	}
	return toCanvas(m.Lon, m.Lat)
}

func intersects(a, b canvas.Rect) bool {
	return a.X1 >= b.X0 && a.X0 <= b.X1 && a.Y1 >= b.Y0 && a.Y0 <= b.Y1
}

func contains(outer, inner canvas.Rect) bool {
	return inner.X0 >= outer.X0 && inner.X1 <= outer.X1 && inner.Y0 >= outer.Y0 && inner.Y1 <= outer.Y1
}

func labelCandidates(position string, x, y, w, h float64) []string {
	position = strings.ToLower(position)
	opposite := map[string]string{
		"top": "bottom", "bottom": "top", "left": "right", "right": "left",
		"topleft": "bottomright", "topright": "bottomleft",
		"bottomleft": "topright", "bottomright": "topleft",
	}
	candidates := []string{position, opposite[position]}
	if x < w/2 {
		candidates = append(candidates, "right")
	} else {
		candidates = append(candidates, "left")
	}
	if y < h/2 {
		candidates = append(candidates, "top")
	} else {
		candidates = append(candidates, "bottom")
	}
	candidates = append(candidates, "left", "right", "top", "bottom")
	seen := map[string]bool{}
	result := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate != "" && !seen[candidate] {
			seen[candidate] = true
			result = append(result, candidate)
		}
	}
	return result
}

func positionedText(face *canvas.FontFace, value, position string, x, y, offsetX, offsetY float64) (*canvas.Text, float64, float64) {
	hAlign := canvas.Center
	anchorX, anchorY := x, y
	switch position {
	case "left", "topleft", "bottomleft":
		hAlign = canvas.Right
		anchorX -= offsetX
	case "right", "topright", "bottomright":
		hAlign = canvas.Left
		anchorX += offsetX
	}
	switch position {
	case "top", "topleft", "topright":
		anchorY += offsetY
	case "bottom", "bottomleft", "bottomright":
		anchorY -= offsetY
	}
	text := canvas.NewTextLine(face, value, hAlign)
	bounds := text.Bounds()
	switch position {
	case "top", "topleft", "topright":
		anchorY -= bounds.Y0
	case "bottom", "bottomleft", "bottomright":
		anchorY -= bounds.Y1
	default:
		anchorY -= (bounds.Y0 + bounds.Y1) / 2
	}
	return text, anchorX, anchorY
}
