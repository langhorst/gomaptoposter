package theme

import (
	"image/color"
	"testing"
)

func TestColorAndWidthHierarchy(t *testing.T) {
	th, err := Get("terracotta")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	cases := []struct {
		highway string
		color   string
		width   float64
	}{
		{"motorway", th.RoadMotorway, 1.2},
		{"motorway_link", th.RoadMotorway, 1.2},
		{"trunk", th.RoadPrimary, 1.0},
		{"primary", th.RoadPrimary, 1.0},
		{"secondary", th.RoadSecondary, 0.8},
		{"tertiary", th.RoadTertiary, 0.6},
		{"residential", th.RoadResidential, 0.4},
		{"living_street", th.RoadResidential, 0.4},
		{"footway", th.RoadDefault, 0.4},
		// Missing highway maps to "unclassified" (Python get default) -> residential.
		{"", th.RoadResidential, 0.4},
	}
	for _, c := range cases {
		if got := th.ColorFor(c.highway); got != c.color {
			t.Errorf("ColorFor(%q)=%q want %q", c.highway, got, c.color)
		}
		if got := th.WidthFor(c.highway); got != c.width {
			t.Errorf("WidthFor(%q)=%v want %v", c.highway, got, c.width)
		}
	}
}

func TestList(t *testing.T) {
	names, err := List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(names) != 17 {
		t.Errorf("expected 17 themes, got %d", len(names))
	}
	if names[0] != "autumn" {
		t.Errorf("expected sorted list starting with autumn, got %q", names[0])
	}
}

func TestGetFallback(t *testing.T) {
	th, err := Get("does_not_exist")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if th.Name != "Terracotta" {
		t.Errorf("missing theme should fall back to Terracotta, got %q", th.Name)
	}
}

func TestParseHex(t *testing.T) {
	cases := []struct {
		in   string
		want color.RGBA
	}{
		{"#F5EDE4", color.RGBA{0xF5, 0xED, 0xE4, 0xFF}},
		{"000000", color.RGBA{0, 0, 0, 0xFF}},
		{"#FFF", color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}},
		{"nothex", color.RGBA{0, 0, 0, 0xFF}}, // wrong length -> opaque black
	}
	for _, c := range cases {
		if got := ParseHex(c.in); got != c.want {
			t.Errorf("ParseHex(%q)=%v want %v", c.in, got, c.want)
		}
	}
}
