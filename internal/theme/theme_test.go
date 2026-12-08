package theme

import (
	"image/color"
	"testing"
)

func TestColorAndWidthRoadHierarchy(t *testing.T) {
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
		if got := th.ColorForRoad(c.highway); got != c.color {
			t.Errorf("ColorForRoad(%q)=%q want %q", c.highway, got, c.color)
		}
		if got := th.WidthForRoad(c.highway); got != c.width {
			t.Errorf("WidthForRoad(%q)=%v want %v", c.highway, got, c.width)
		}
	}
}

func TestColorAndWidthRailHierarchy(t *testing.T) {
	th, err := Get("terracotta")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	cases := []struct {
		railway string
		color   string
		width   float64
	}{
		{"rail", th.RailDefault, 1.2},
		{"light_rail", th.RailDefault, 1.2},
		{"narrow_gauge", th.RailDefault, 1.2},
		{"monorail", th.RailDefault, 1.2},
		{"subway", th.RailDefault, 1.1},
		{"tram", th.RailDefault, 0.9},
		{"miniature", th.RailDefault, 0.6},
		{"funicular", th.RailDefault, 1.1},
		{"default", th.RailDefault, 1.0},

		// Missing railway maps to "unclassified" (Python get default) -> residential.
		{"", th.RailDefault, 1.0},
	}
	for _, c := range cases {
		if got := th.ColorForRail(c.railway); got != c.color {
			t.Errorf("ColorForRail(%q)=%q want %q", c.railway, got, c.color)
		}
		if got := th.WidthForRail(c.railway); got != c.width {
			t.Errorf("WidthForRail(%q)=%v want %v", c.railway, got, c.width)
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

func TestMarkColorFields(t *testing.T) {
	th, err := Get("terracotta")
	if err != nil {
		t.Fatal(err)
	}
	if got := th.MarkDefaultColor(); got != th.Text {
		t.Errorf("MarkDefaultColor() = %q, want text color %q", got, th.Text)
	}
	th.MarkDefault = "#123456"
	if got := th.MarkDefaultColor(); got != th.MarkDefault {
		t.Errorf("MarkDefaultColor() = %q, want %q", got, th.MarkDefault)
	}
	if got, ok := th.ColorField("road_motorway"); !ok || got != th.RoadMotorway {
		t.Errorf("ColorField(road_motorway) = %q, %v", got, ok)
	}
	if _, ok := th.ColorField("missing"); ok {
		errorf := "ColorField(missing) unexpectedly succeeded"
		t.Error(errorf)
	}
}

func TestCanonicalJSONIgnoresObjectOrderAndComments(t *testing.T) {
	left := []byte(`{
  // formatting differs
  "name": "sample",
  "colors": {"water": "#fff", "parks": "#000"}
}`)
	right := []byte(`{"colors":{"parks":"#000","water":"#fff"},"name":"sample"}`)
	gotLeft, err := CanonicalJSON(left)
	if err != nil {
		t.Fatal(err)
	}
	gotRight, err := CanonicalJSON(right)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotLeft) != string(gotRight) {
		t.Fatalf("canonical JSON differs for reordered objects: %s != %s", gotLeft, gotRight)
	}
}

func TestCanonicalJSONDetectsContentChanges(t *testing.T) {
	base, err := CanonicalJSON([]byte(`{"name":"sample","value":"one"}`))
	if err != nil {
		t.Fatal(err)
	}
	changed, err := CanonicalJSON([]byte(`{"name":"sample","value":"two"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(base) == string(changed) {
		t.Fatal("canonical JSON did not preserve changed values")
	}
}
