// Package theme loads poster color themes (mirrors load_theme /
// get_available_themes in the Python create_map_poster.py) and maps OSM road
// types to colors and stroke widths (get_edge_colors_by_type /
// get_edge_widths_by_type).
package theme

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io/fs"
	"sort"
	"strings"

	"gomaptoposter/assets"
)

// Theme holds the hex color palette for a poster. Field tags match the keys in
// the theme JSON files under assets/themes.
type Theme struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	Bg              string `json:"bg"`
	Text            string `json:"text"`
	GradientColor   string `json:"gradient_color"`
	Water           string `json:"water"`
	Parks           string `json:"parks"`
	RoadMotorway    string `json:"road_motorway"`
	RoadPrimary     string `json:"road_primary"`
	RoadSecondary   string `json:"road_secondary"`
	RoadTertiary    string `json:"road_tertiary"`
	RoadResidential string `json:"road_residential"`
	RoadDefault     string `json:"road_default"`

	// these are optional for backwards compatibility
	RailDefault string `json:"rail_default,omitempty"`
	MarkDefault string `json:"mark_default,omitempty"`
	// Route is an optional accent color for an overlaid GPS trace. Themes that
	// omit it fall back to DefaultRouteColor.
	Route string `json:"route,omitempty"`
}

// DefaultRouteColor is a vivid red used for GPS route overlays when neither the
// theme nor the --route-color flag specifies one.
const DefaultRouteColor = "#E63946"

const themesDir = "themes"

// terracotta is the embedded fallback used when a theme file is missing,
// matching the fallback dict in load_theme.
var terracotta = Theme{
	Name:            "Terracotta",
	Description:     "Mediterranean warmth - burnt orange and clay tones on cream",
	Bg:              "#F5EDE4",
	Text:            "#8B4513",
	GradientColor:   "#F5EDE4",
	Water:           "#A8C4C4",
	Parks:           "#E8E0D0",
	RoadMotorway:    "#A0522D",
	RoadPrimary:     "#B8653A",
	RoadSecondary:   "#C9846A",
	RoadTertiary:    "#D9A08A",
	RoadResidential: "#E5C4B0",
	RoadDefault:     "#D9A08A",
	RailDefault:     "#B87333",
}

// List returns the available theme names (file basenames without .json),
// sorted, mirroring get_available_themes.
func List() ([]string, error) {
	entries, err := fs.ReadDir(assets.FS, themesDir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			names = append(names, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(names)
	return names, nil
}

// Get loads a theme by name. If the file is missing it falls back to the
// embedded terracotta theme (mirroring load_theme's behavior).
func Get(name string) (Theme, error) {
	data, err := assets.FS.ReadFile(fmt.Sprintf("%s/%s.json", themesDir, name))
	if err != nil {
		return terracotta, nil
	}
	var t Theme
	if err := json.Unmarshal(data, &t); err != nil {
		return Theme{}, fmt.Errorf("parsing theme %q: %w", name, err)
	}
	return t, nil
}

// firstHighway normalizes an OSM highway tag value, which may be a single
// string or (in Overpass data already split) a string. The Python code took the
// first element of a list; for ways we receive a single tag value.
func firstHighway(highway string) string {
	if highway == "" {
		return "unclassified"
	}
	return highway
}

// firstRailway normalizes an OSM railway tag value, which may be a single
// string or (in Overpass data already split) a string. The Python code took the
// first element of a list; for ways we receive a single tag value.
func firstRailway(railway string) string {
	if railway == "" {
		return "unclassified"
	}
	return railway
}

// ColorForRoad returns the hex color for a road's highway type, reproducing the
// hierarchy buckets in get_edge_colors_by_type.
func (t Theme) ColorForRoad(highway string) string {
	switch firstHighway(highway) {
	case "motorway", "motorway_link":
		return t.RoadMotorway
	case "trunk", "trunk_link", "primary", "primary_link":
		return t.RoadPrimary
	case "secondary", "secondary_link":
		return t.RoadSecondary
	case "tertiary", "tertiary_link":
		return t.RoadTertiary
	case "residential", "living_street", "unclassified":
		return t.RoadResidential
	default:
		return t.RoadDefault
	}
}

// ColorForRail returns the hex color for a rail's type, reproducing the
// hierarchy buckets in get_edge_colors_by_type.
func (t Theme) ColorForRail(rail string) string {
	// not all themes have RailDefault defined
	if t.RailDefault != "" {
		return t.RailDefault
	} else {
		return t.RoadResidential
	}
}

// ColorField returns a named theme color for mark configuration.
func (t Theme) ColorField(name string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bg":
		return t.Bg, t.Bg != ""
	case "text":
		return t.Text, t.Text != ""
	case "gradient_color":
		return t.GradientColor, t.GradientColor != ""
	case "water":
		return t.Water, t.Water != ""
	case "parks":
		return t.Parks, t.Parks != ""
	case "road_motorway":
		return t.RoadMotorway, t.RoadMotorway != ""
	case "road_primary":
		return t.RoadPrimary, t.RoadPrimary != ""
	case "road_secondary":
		return t.RoadSecondary, t.RoadSecondary != ""
	case "road_tertiary":
		return t.RoadTertiary, t.RoadTertiary != ""
	case "road_residential":
		return t.RoadResidential, t.RoadResidential != ""
	case "road_default":
		return t.RoadDefault, t.RoadDefault != ""
	case "rail_default":
		return t.RailDefault, t.RailDefault != ""
	case "mark_default":
		return t.MarkDefault, t.MarkDefault != ""
	default:
		return "", false
	}
}

// MarkDefaultColor returns mark_default when present, otherwise text.
func (t Theme) MarkDefaultColor() string {
	if t.MarkDefault != "" {
		return t.MarkDefault
	}
	return t.Text
}

// WidthFor returns the matplotlib line width (in points) for a road's highway
// type, reproducing get_edge_widths_by_type.
func (t Theme) WidthForRoad(highway string) float64 {
	switch firstHighway(highway) {
	case "motorway", "motorway_link":
		return 1.2
	case "trunk", "trunk_link", "primary", "primary_link":
		return 1.0
	case "secondary", "secondary_link":
		return 0.8
	case "tertiary", "tertiary_link":
		return 0.6
	default:
		return 0.4
	}
}

// WidthForRails returns the matplotlib line width (in points) for a rails's
// type, reproducing get_edge_widths_by_type.
func (t Theme) WidthForRail(rail string) float64 {
	switch firstHighway(rail) {
	case "rail", "light_rail", "narrow_gauge", "monorail":
		return 1.2
	case "subway":
		return 1.1
	case "funicular":
		return 1.1
	case "tram":
		return 0.9
	case "miniature":
		return 0.6
	default:
		return 1.0
	}
}

// ParseHex converts a "#RRGGBB" (or "#RGB") string to a color.RGBA with full
// opacity. Invalid input returns opaque black.
func ParseHex(s string) color.RGBA {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		// Expand shorthand #RGB to #RRGGBB.
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return color.RGBA{A: 255}
	}
	var r, g, b uint8
	_, err := fmt.Sscanf(s, "%02x%02x%02x", &r, &g, &b)
	if err != nil {
		return color.RGBA{A: 255}
	}
	return color.RGBA{R: r, G: g, B: b, A: 255}
}
