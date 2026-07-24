package render

import (
	"testing"

	"gomaptoposter/internal/geo"
)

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
