// Package render draws the poster onto a tdewolff/canvas and writes it to
// PNG/SVG/PDF, reproducing create_poster + create_gradient_fade + the
// typography block from the Python create_map_poster.py.
package render

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/paulmach/orb"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers"

	"gomaptoposter/internal/fonts"
	"gomaptoposter/internal/geo"
	"gomaptoposter/internal/mark"
	"gomaptoposter/internal/osm"
	"gomaptoposter/internal/theme"
)

const (
	mmPerInch = 25.4
	ptPerInch = 72.0
	mmPerPt   = mmPerInch / ptPerInch // 0.352778

	// roadWidthScale tunes stroke widths relative to matplotlib points. 1.0 is
	// the direct point->mm mapping; nudge if roads look too thin/thick.
	roadWidthScale = 1.0
	railWidthScale = 0.4
)

// Params bundles everything Poster needs (mirrors create_poster's signature).
type Params struct {
	City         string
	Country      string
	DisplayCity  string // resolved i18n/override name for the city label
	DisplayCtry  string // resolved label for the country
	Center       geo.Point
	CropHalfX    float64 // half-width of the crop in meters (center -> left/right edge)
	CropHalfY    float64 // half-height of the crop in meters (center -> bottom/top edge)
	WidthIn      float64
	HeightIn     float64
	Quality      float64
	Marks        []mark.Mark
	MarkFaces    map[string]*fonts.Faces
	Theme        theme.Theme
	Faces        *fonts.Faces
	RouteColor   string  // hex color for the overlaid GPS trace (if any)
	RouteWidthPt float64 // GPS-trace stroke width in points (0 -> medium preset)
	OutputFile   string
	Format       string // png | svg | pdf
}

// RouteWidths maps named thickness presets to stroke widths in points. These
// are the hints surfaced on the --route-width flag.
var RouteWidths = map[string]float64{
	"thin":   1.5,
	"medium": 2.4,
	"thick":  3.5,
	"xthick": 5.0,
}

// ResolveRouteWidth converts a --route-width value to a stroke width in points.
// It accepts a named preset (thin/medium/thick/xthick) or a positive number;
// an empty value defaults to medium.
func ResolveRouteWidth(s string) (float64, error) {
	if s == "" {
		return RouteWidths["medium"], nil
	}
	if w, ok := RouteWidths[strings.ToLower(s)]; ok {
		return w, nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 0 {
		return f, nil
	}
	return 0, fmt.Errorf("invalid route width %q (use thin, medium, thick, xthick, or a positive number)", s)
}

// roadDrawOrder lists highway buckets from least to most important so major
// roads are stroked last (on top), matching the visual layering intent.
var roadDrawOrder = []string{"default", "residential", "tertiary", "secondary", "primary", "motorway"}

// railsDrawOrder lists railway buckets from least to most important so major
// rails are stroked last (on top), matching the visual layering intent.
var railDrawOrder = []string{"default", "subway", "funicular", "tram", "miniature", "monorail", "narrow_gauge", "light_rail", "rail"}

// Poster renders the supplied roads/water/parks/rivers plus an optional GPS
// route (route may be nil). It fetches no data itself.
func Poster(p Params, roads []osm.Road, water, parks []orb.Polygon, rivers []orb.LineString, rails []osm.Rail, route []orb.LineString) error {
	wmm := p.WidthIn * mmPerInch
	hmm := p.HeightIn * mmPerInch

	lineScale := math.Round((math.Min(p.WidthIn, p.HeightIn)/12.0)*10)/10 + 0.3
	if lineScale > 1.0 {
		// cap the font scale
		lineScale = 1
	} else if lineScale < 0.3 {
		// put a minimum on scale
		lineScale = 0.3
	}

	c := canvas.New(wmm, hmm)
	ctx := canvas.NewContext(c)

	bg := theme.ParseHex(p.Theme.Bg)

	// Layer 0: background fill.
	ctx.SetFillColor(bg)
	ctx.DrawPath(0, 0, canvas.Rectangle(wmm, hmm))

	// Projection + crop -> canvas transform. The crop is the symmetric
	// half-extents (meters) around the center; the center maps to canvas center.
	proj := geo.NewProjector(p.Center)
	cropX := geo.Range{Min: -p.CropHalfX, Max: p.CropHalfX}
	cropY := geo.Range{Min: -p.CropHalfY, Max: p.CropHalfY}
	sx := wmm / cropX.Span()
	sy := hmm / cropY.Span()
	toCanvas := func(lon, lat float64) (float64, float64) {
		mx, my := proj.Project(lat, lon)
		return (mx - cropX.Min) * sx, (my - cropY.Min) * sy
	}

	// Layer 0.5 / 0.8: parks then water (filled polygons).
	fillPolys(ctx, parks, theme.ParseHex(p.Theme.Parks), toCanvas)
	fillPolys(ctx, water, theme.ParseHex(p.Theme.Water), toCanvas)
	drawRivers(ctx, rivers, theme.ParseHex(p.Theme.Water), lineScale, toCanvas)

	// Layer 2: roads, grouped by highway bucket and stroked least->most important.
	drawRoads(ctx, roads, p.Theme, lineScale, toCanvas)

	// Layer 2.2: roads, grouped by highway bucket and stroked least->most important.
	drawRails(ctx, rails, p.Theme, lineScale, toCanvas)

	// Layer 2.5: GPS route overlay, above roads.
	drawRoute(ctx, route, p, toCanvas)

	// Layer 3: gradient fades, top and bottom.
	gradientFade(ctx, theme.ParseHex(p.Theme.GradientColor), wmm, hmm, "bottom")
	gradientFade(ctx, theme.ParseHex(p.Theme.GradientColor), wmm, hmm, "top")

	// Layer 3.5: custom marks. These remain below the primary poster text.
	drawMarks(ctx, p, wmm, hmm, sx, sy, toCanvas)

	// Layer 4: typography.
	drawText(ctx, p, wmm, hmm)

	return write(c, p.OutputFile, p.Format, p.Quality)
}

// drawRivers strokes single-line OSM rivers beneath the road network.
func drawRivers(ctx *canvas.Context, rivers []orb.LineString, col color.RGBA, scale float64, toCanvas func(lon, lat float64) (float64, float64)) {
	if len(rivers) == 0 {
		return
	}
	path := &canvas.Path{}
	for _, river := range rivers {
		if len(river) < 2 {
			continue
		}
		for i, pt := range river {
			x, y := toCanvas(pt[0], pt[1])
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
	}
	ctx.SetStrokeColor(col)
	ctx.SetStrokeWidth(1.5 * mmPerPt * scale)
	ctx.SetStrokeCapper(canvas.RoundCap)
	ctx.SetStrokeJoiner(canvas.RoundJoin)
	ctx.SetFill(nil)
	ctx.DrawPath(0, 0, path)
	ctx.SetStroke(nil)
}

// drawRoute strokes the GPS trace as a single thick accent path above the roads.
func drawRoute(ctx *canvas.Context, route []orb.LineString, p Params, toCanvas func(lon, lat float64) (float64, float64)) {
	if len(route) == 0 {
		return
	}
	col := p.RouteColor
	if col == "" {
		col = p.Theme.Route
	}
	if col == "" {
		col = theme.DefaultRouteColor
	}
	scale := math.Max(0.3, math.Round((math.Min(p.WidthIn, p.HeightIn)/12.0)*10)/10)
	widthPt := p.RouteWidthPt
	if widthPt <= 0 {
		widthPt = RouteWidths["medium"]
	}

	path := &canvas.Path{}
	for _, seg := range route {
		if len(seg) < 2 {
			continue
		}
		for i, pt := range seg {
			x, y := toCanvas(pt[0], pt[1])
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
	}
	ctx.SetStrokeColor(theme.ParseHex(col))
	ctx.SetStrokeWidth(widthPt * scale * mmPerPt)
	ctx.SetStrokeCapper(canvas.RoundCap)
	ctx.SetStrokeJoiner(canvas.RoundJoin)
	ctx.SetFill(nil)
	ctx.DrawPath(0, 0, path)
	ctx.SetStroke(nil)
}

func fillPolys(ctx *canvas.Context, polys []orb.Polygon, col color.RGBA, toCanvas func(lon, lat float64) (float64, float64)) {
	if len(polys) == 0 {
		return
	}
	ctx.SetFillColor(col)
	ctx.SetFillRule(canvas.EvenOdd) // outer + holes within each polygon
	for _, poly := range polys {
		path := &canvas.Path{}
		rings := 0
		for _, ring := range poly {
			if len(ring) < 3 {
				continue
			}
			for i, pt := range ring {
				x, y := toCanvas(pt[0], pt[1])
				if i == 0 {
					path.MoveTo(x, y)
				} else {
					path.LineTo(x, y)
				}
			}
			path.Close()
			rings++
		}
		if rings > 0 {
			// Draw each feature separately so overlapping polygons remain filled.
			// Combining all features into one EvenOdd path would turn overlaps
			// into holes, unlike Python's per-feature polygon plotting.
			ctx.DrawPath(0, 0, path)
		}
	}
	ctx.SetFillRule(canvas.NonZero)
}

func drawRoads(ctx *canvas.Context, roads []osm.Road, th theme.Theme, scale float64, toCanvas func(lon, lat float64) (float64, float64)) {
	// Bucket roads so each color/width group is stroked in a single path.
	type bucket struct {
		path  *canvas.Path
		color color.RGBA
		width float64
	}
	buckets := map[string]*bucket{}
	bucketName := func(hw string) string {
		switch hw {
		case "motorway", "motorway_link":
			return "motorway"
		case "trunk", "trunk_link", "primary", "primary_link":
			return "primary"
		case "secondary", "secondary_link":
			return "secondary"
		case "tertiary", "tertiary_link":
			return "tertiary"
		case "residential", "living_street", "unclassified":
			return "residential"
		default:
			return "default"
		}
	}

	for _, r := range roads {
		if len(r.Line) < 2 {
			continue
		}
		name := bucketName(r.Highway)
		b := buckets[name]
		if b == nil {
			b = &bucket{
				path:  &canvas.Path{},
				color: theme.ParseHex(th.ColorForRoad(r.Highway)),
				width: th.WidthForRoad(r.Highway) * mmPerPt * roadWidthScale * scale,
			}
			buckets[name] = b
		}
		for i, pt := range r.Line {
			x, y := toCanvas(pt[0], pt[1])
			if i == 0 {
				b.path.MoveTo(x, y)
			} else {
				b.path.LineTo(x, y)
			}
		}
	}

	ctx.SetStrokeCapper(canvas.RoundCap)
	ctx.SetStrokeJoiner(canvas.RoundJoin)
	for _, name := range roadDrawOrder {
		b := buckets[name]
		if b == nil {
			continue
		}
		ctx.SetStrokeColor(b.color)
		ctx.SetStrokeWidth(b.width)
		ctx.SetFill(nil)
		ctx.DrawPath(0, 0, b.path)
	}
	ctx.SetStroke(nil)
}

func drawRails(ctx *canvas.Context, rails []osm.Rail, th theme.Theme, scale float64, toCanvas func(lon, lat float64) (float64, float64)) {
	// Bucket rails so each color/width group is stroked in a single path.
	type bucket struct {
		path  *canvas.Path
		color color.RGBA
		width float64
	}
	buckets := map[string]*bucket{}
	bucketName := func(rw string) string {
		switch rw {
		case "rail", "light_rail", "narrow_gauge", "monorail":
			return "rail"
		case "subway":
			return "subway"
		case "tram":
			return "tram"
		case "miniature":
			return "miniature"
		case "funicular":
			return "funicular"
		default:
			return "default"
		}
	}

	for _, r := range rails {
		if len(r.Line) < 2 {
			continue
		}
		name := bucketName(r.Railway)
		b := buckets[name]
		if b == nil {
			b = &bucket{
				path:  &canvas.Path{},
				color: theme.ParseHex(th.ColorForRail(r.Railway)),
				width: railStrokeWidth(th, r.Railway) * scale,
			}
			buckets[name] = b
		}
		for i, pt := range r.Line {
			x, y := toCanvas(pt[0], pt[1])
			if i == 0 {
				b.path.MoveTo(x, y)
			} else {
				b.path.LineTo(x, y)
			}
		}
	}

	ctx.SetStrokeCapper(canvas.RoundCap)
	ctx.SetStrokeJoiner(canvas.RoundJoin)
	for _, name := range railDrawOrder {
		b := buckets[name]
		if b == nil {
			continue
		}
		ctx.SetStrokeColor(b.color)
		ctx.SetStrokeWidth(b.width)
		ctx.SetFill(nil)
		ctx.DrawPath(0, 0, b.path)
	}
	ctx.SetStroke(nil)
}

func railStrokeWidth(th theme.Theme, railway string) float64 {
	return th.WidthForRail(railway) * mmPerPt * railWidthScale
}

// gradientFade draws a bg-colored alpha fade over the bottom or top quarter of
// the canvas, reproducing create_gradient_fade (zorder 10).
func gradientFade(ctx *canvas.Context, col color.RGBA, w, h float64, location string) {
	var y0 float64
	var aStart, aEnd float64 // alpha at y0 and y1
	if location == "bottom" {
		y0 = 0
		aStart, aEnd = 1, 0 // opaque at the very bottom, fading up
	} else {
		y0 = 0.75 * h
		aStart, aEnd = 0, 1 // fading up to opaque at the top
	}

	span := 0.25 * h

	grad := canvas.NewLinearGradient(canvas.Point{X: 0, Y: 0}, canvas.Point{X: 0, Y: span})
	grad.Add(0, withAlphaF(col, aStart))
	grad.Add(1, withAlphaF(col, aEnd))

	ctx.SetFillGradient(grad)
	ctx.DrawPath(0, y0, canvas.Rectangle(w, span))
	ctx.SetFill(nil)
}

func drawText(ctx *canvas.Context, p Params, w, h float64) {
	textCol := theme.ParseHex(p.Theme.Text)
	scale := math.Min(p.WidthIn, p.HeightIn) / 12.0

	const (
		baseMain = 60.0
		baseSub  = 22.0
		baseCoo  = 14.0
		baseAttr = 8.0
	)

	// City name: Latin -> uppercase + letter spacing; otherwise verbatim.
	cityLabel := p.DisplayCity
	var spacedCity string
	if isLatinScript(cityLabel) {
		runes := []rune(strings.ToUpper(cityLabel))
		parts := make([]string, len(runes))
		for i, r := range runes {
			parts[i] = string(r)
		}
		spacedCity = strings.Join(parts, "  ")
	} else {
		spacedCity = cityLabel
	}

	// Adaptive main size for long names (heuristic from the Python code).
	mainSize := baseMain * scale
	if n := len([]rune(cityLabel)); n > 10 {
		mainSize = math.Max(baseMain*scale*(10.0/float64(n)), 10*scale)
	}

	cityFace := p.Faces.Bold.Face(mainSize, textCol, canvas.FontRegular)
	drawCentered(ctx, spacedCity, cityFace, 0.5*w, 0.14*h)

	subFace := p.Faces.Light.Face(baseSub*scale, textCol, canvas.FontRegular)
	drawCentered(ctx, strings.ToUpper(p.DisplayCtry), subFace, 0.5*w, 0.10*h)

	// Decorative separator line.
	ctx.SetStrokeColor(textCol)
	ctx.SetStrokeWidth(1 * scale * mmPerPt)
	ctx.SetStrokeCapper(canvas.ButtCap)
	line := &canvas.Path{}
	line.MoveTo(0.4*w, 0.125*h)
	line.LineTo(0.6*w, 0.125*h)
	ctx.SetFill(nil)
	ctx.DrawPath(0, 0, line)
	ctx.SetStroke(nil)

	// Coordinates (alpha 0.7).
	coordCol := withAlphaF(textCol, 0.7)
	coordFace := p.Faces.Regular.Face(baseCoo*scale, coordCol, canvas.FontRegular)
	drawCentered(ctx, formatCoords(p.Center), coordFace, 0.5*w, 0.07*h)

	// Attribution (alpha 0.5, bottom-right).
	attrCol := withAlphaF(textCol, 0.5)

	// scale copyright font based on poster size

	copyScale := math.Floor(scale*10) / 10
	if copyScale > 1.0 {
		// cap the font scale
		copyScale = 1
	} else if copyScale < 0.2 {
		// put a minimum on font scale
		copyScale = 0.2
	}
	// adjust position of copyright font based on poster size
	copyX := 0.98
	copyY := 0.02
	if w < 152.39 { // width = 6
		copyX = 0.99
	}
	if h < 152.39 { // height = 6
		copyY = 0.01
	}
	attrFace := p.Faces.Light.Face(baseAttr*scale, attrCol, canvas.FontRegular)
	attr := canvas.NewTextLine(attrFace, "© OpenStreetMap contributors", canvas.Right)
	ctx.DrawText(copyX*w, copyY*h, attr)
}

func drawCentered(ctx *canvas.Context, s string, face *canvas.FontFace, x, y float64) {
	if s == "" {
		return
	}
	ctx.DrawText(x, y, canvas.NewTextLine(face, s, canvas.Center))
}

// formatCoords reproduces the coordinate string with N/S and E/W flips.
func formatCoords(c geo.Point) string {
	ns, ew := "N", "E"
	lat, lon := c.Lat, c.Lon
	if lat < 0 {
		ns, lat = "S", -lat
	}
	if lon < 0 {
		ew, lon = "W", -lon
	}
	return fmt.Sprintf("%.4f° %s / %.4f° %s", lat, ns, lon, ew)
}

func withAlphaF(c color.RGBA, a float64) color.RGBA {
	if a < 0 {
		a = 0
	} else if a > 1 {
		a = 1
	}
	// Premultiplied alpha for canvas (color.RGBA is alpha-premultiplied).
	return color.RGBA{
		R: uint8(float64(c.R) * a),
		G: uint8(float64(c.G) * a),
		B: uint8(float64(c.B) * a),
		A: uint8(255 * a),
	}
}

func write(c *canvas.Canvas, file, format string, dpi float64) error {
	switch strings.ToLower(format) {
	case "png":
		// Format inferred from the .png extension; DPI passed as a render option.
		return c.WriteFile(file, renderers.PNG(canvas.DPI(dpi)))
	case "svg":
		return c.WriteFile(file, renderers.SVG())
	case "pdf":
		return c.WriteFile(file, renderers.PDF())
	default:
		return fmt.Errorf("unsupported format: %s", format)
	}
}
