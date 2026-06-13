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
