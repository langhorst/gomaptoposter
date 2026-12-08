package render

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"gomaptoposter/internal/fonts"
	"gomaptoposter/internal/geo"
	"gomaptoposter/internal/mark"
	"gomaptoposter/internal/theme"

	"github.com/paulmach/orb"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers"
)

func TestFillPolysPreservesOverlapsAndHoles(t *testing.T) {
	square := func(x0, y0, x1, y1 float64) orb.Ring {
		return orb.Ring{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}, {x0, y0}}
	}
	polys := []orb.Polygon{
		{square(0, 0, 60, 60)},
		{square(40, 40, 100, 100)},
		{square(0, 0, 30, 30), square(10, 10, 20, 20)},
	}
	c := canvas.New(100, 100)
	fillPolys(canvas.NewContext(c), polys, color.RGBA{R: 255, A: 255}, func(lon, lat float64) (float64, float64) {
		return lon, lat
	})
	var buf bytes.Buffer
	if err := c.Write(&buf, renderers.PNG(canvas.DPI(25.4))); err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, alpha := img.At(50, 50).RGBA(); alpha == 0 {
		t.Fatal("overlapping polygon area was not filled")
	}
	if _, _, _, alpha := img.At(15, 15).RGBA(); alpha != 0 {
		t.Fatal("polygon hole was filled")
	}
}

func TestIsLatinScript(t *testing.T) {
	cases := []struct {
		text string
		want bool
	}{
		{"Paris", true},
		{"New York", true},
		{"São Paulo", true}, // Latin-1 supplement
		{"東京", false},       // Japanese
		{"मुंबई", false},    // Devanagari
		{"القاهرة", false},  // Arabic
		{"", true},
		{"12345", true}, // no alpha -> default Latin
	}
	for _, c := range cases {
		if got := isLatinScript(c.text); got != c.want {
			t.Errorf("isLatinScript(%q)=%v want %v", c.text, got, c.want)
		}
	}
}

func TestResolveRouteWidth(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"", RouteWidths["medium"], true},
		{"thin", 1.5, true},
		{"MEDIUM", 2.4, true},
		{"thick", 3.5, true},
		{"xthick", 5.0, true},
		{"4.2", 4.2, true},
		{"0", 0, false},
		{"-1", 0, false},
		{"huge", 0, false},
	}
	for _, c := range cases {
		got, err := ResolveRouteWidth(c.in)
		if c.ok {
			if err != nil {
				t.Errorf("ResolveRouteWidth(%q) error: %v", c.in, err)
			} else if got != c.want {
				t.Errorf("ResolveRouteWidth(%q)=%v want %v", c.in, got, c.want)
			}
		} else if err == nil {
			t.Errorf("ResolveRouteWidth(%q) expected error, got %v", c.in, got)
		}
	}
}

func TestRailStrokeWidthUsesRailScale(t *testing.T) {
	th, err := theme.Get("terracotta")
	if err != nil {
		t.Fatal(err)
	}
	want := th.WidthForRail("rail") * mmPerPt * railWidthScale
	if got := railStrokeWidth(th, "rail"); got != want {
		t.Fatalf("rail stroke width = %v, want %v", got, want)
	}
	if got := railStrokeWidth(th, "tram"); got >= th.WidthForRail("tram")*mmPerPt {
		t.Fatalf("rail scale was not applied: got %v", got)
	}
}

func TestFormatCoords(t *testing.T) {
	cases := []struct {
		p    geo.Point
		want string
	}{
		{geo.Point{Lat: 40.7128, Lon: -74.0060}, "40.7128° N / 74.0060° W"},
		{geo.Point{Lat: -33.8688, Lon: 151.2093}, "33.8688° S / 151.2093° E"},
		{geo.Point{Lat: 48.8566, Lon: 2.3522}, "48.8566° N / 2.3522° E"},
	}
	for _, c := range cases {
		if got := formatCoords(c.p); got != c.want {
			t.Errorf("formatCoords(%+v)=%q want %q", c.p, got, c.want)
		}
	}
}

func TestLabelCandidatesUseOppositeAndCrossSideFallbacks(t *testing.T) {
	got := labelCandidates("top", 5, 95, 100, 100)
	if len(got) < 3 || got[0] != "top" || got[1] != "bottom" || got[2] != "right" {
		t.Fatalf("top-left candidates = %v, want top, bottom, right first", got)
	}
	got = labelCandidates("left", 0, 50, 100, 100)
	if len(got) < 2 || got[0] != "left" || got[1] != "right" {
		t.Fatalf("left-edge candidates = %v, want left, right first", got)
	}
}

func TestValidateMarksColorReferences(t *testing.T) {
	th, err := theme.Get("terracotta")
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateMarks([]mark.Mark{{SymbolColor: "road_motorway", NameColor: "#fff"}}, []theme.Theme{th}); err != nil {
		t.Fatalf("valid mark colors rejected: %v", err)
	}
	if err := ValidateMarks([]mark.Mark{{SymbolColor: "not_a_theme_field"}}, []theme.Theme{th}); err == nil {
		t.Error("unknown theme color field should fail")
	}
}

func TestPositionedTextCanBeTestedWithEmbeddedFont(t *testing.T) {
	faces, err := fonts.Load("")
	if err != nil {
		t.Fatal(err)
	}
	text, x, y := positionedText(faces.Bold.Face(12, theme.ParseHex("#fff")), "label", "right", 50, 50, 10, 10)
	bounds := text.Bounds().Translate(x, y)
	if bounds.X0 < 60 || bounds.X1 <= bounds.X0 {
		t.Fatalf("right-positioned label bounds = %#v", bounds)
	}
	if faces.Symbols == nil {
		t.Fatal("embedded Noto Sans Symbols 2 font was not loaded")
	}
}

func TestCenterMarkUsesCanvasCenter(t *testing.T) {
	x, y := markCanvasPoint(mark.Mark{Center: true}, 200, 100, func(float64, float64) (float64, float64) {
		return -1, -1
	})
	if x != 100 || y != 50 {
		t.Fatalf("center mark point = (%v, %v), want (100, 50)", x, y)
	}
}

func TestLabelOffset(t *testing.T) {
	if x, y := labelOffset("left", 2, 3); x != 100 || y != 150 {
		t.Fatalf("left offset = (%v, %v), want (100, 150)", x, y)
	}
	if x, y := labelOffset("top", 2, 3); x != 50 || y != 75 {
		t.Fatalf("top offset = (%v, %v), want (50, 75)", x, y)
	}
	if x, y := labelOffset("topleft", 2, 3); x != 100 || y != 75 {
		t.Fatalf("diagonal offset = (%v, %v), want (100, 75)", x, y)
	}
}
