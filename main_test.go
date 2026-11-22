package main

import (
	"math"
	"testing"
)

func TestParseLatLon(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"40.776676", 40.776676},
		{"-73.971321", -73.971321},
		{"40 46 36 N", 40 + 46.0/60 + 36.0/3600},
		{"73 58 16 W", -(73 + 58.0/60 + 16.0/3600)},
		{"48° 51' 24\" N", 48 + 51.0/60 + 24.0/3600},
	}
	for _, c := range cases {
		got, err := parseLatLon(c.in)
		if err != nil {
			t.Errorf("parseLatLon(%q) error: %v", c.in, err)
			continue
		}
		if math.Abs(got-c.want) > 1e-6 {
			t.Errorf("parseLatLon(%q)=%v want %v", c.in, got, c.want)
		}
	}
}

func TestParseArgsShortFlags(t *testing.T) {
	opts, err := parseArgs([]string{
		"-c", "New York", "-C", "USA", "-t", "noir", "-d", "12000",
		"-lat", "40.7", "-long", "-74.0", "-dc", "NYC", "-dC", "United States",
		"-W", "10", "-H", "14", "-f", "svg",
	})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if opts.city != "New York" || opts.country != "USA" || opts.theme != "noir" {
		t.Errorf("basic flags wrong: %+v", opts)
	}
	if opts.distance != 12000 || opts.width != 10 || opts.height != 14 {
		t.Errorf("numeric flags wrong: %+v", opts)
	}
	if opts.latitude != "40.7" || opts.longitude != "-74.0" {
		t.Errorf("lat/long wrong: %+v", opts)
	}
	if opts.displayCity != "NYC" || opts.displayCtry != "United States" {
		t.Errorf("display flags wrong: %+v", opts)
	}
	if opts.format != "svg" {
		t.Errorf("format wrong: %+v", opts)
	}
}

func TestParseArgsDefaults(t *testing.T) {
	opts, err := parseArgs([]string{"--city=Paris", "--country=France"})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if opts.theme != "terracotta" || opts.distance != 18000 || opts.width != 12 || opts.height != 16 || opts.format != "png" {
		t.Errorf("defaults wrong: %+v", opts)
	}
	if opts.city != "Paris" || opts.country != "France" {
		t.Errorf("inline = values wrong: %+v", opts)
	}
}

func TestParseArgsInvalidFormat(t *testing.T) {
	if _, err := parseArgs([]string{"-f", "gif"}); err == nil {
		t.Error("expected error for invalid format")
	}
}

func TestParseArgsFeatureFlags(t *testing.T) {
	opts, err := parseArgs([]string{"--output-dir", "out", "--config-dir", "cfg", "--themes-dir", "themes", "--theme-location", "cli", "--save-settings", "--create"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.outputDir != "out" || opts.configDir != "cfg" || opts.themesDir != "themes" || opts.themeLocation != "cli" || !opts.saveSettings || !opts.createPaths {
		t.Fatalf("unexpected feature options: %#v", opts)
	}
}
