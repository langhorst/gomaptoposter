package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"gomaptoposter/internal/config"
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
	if opts.theme != "terracotta" || opts.distance != 18000 || opts.width != 12 || opts.height != 16 || opts.format != "png" || opts.quality != 300 {
		t.Errorf("defaults wrong: %+v", opts)
	}
	if opts.city != "Paris" || opts.country != "France" {
		t.Errorf("inline = values wrong: %+v", opts)
	}
}

func TestParseArgsQualityValues(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want float64
	}{
		{name: "long", args: []string{"--quality", "low"}, want: 150},
		{name: "standard", args: []string{"--quality", "standard"}, want: 300},
		{name: "short", args: []string{"-q", "high"}, want: 600},
		{name: "inline", args: []string{"--quality=ultra"}, want: 900},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts, err := parseArgs(tt.args)
			if err != nil {
				t.Fatalf("parseArgs(%v): %v", tt.args, err)
			}
			if opts.quality != tt.want {
				t.Errorf("quality = %v, want %v", opts.quality, tt.want)
			}
		})
	}
}

func TestSettingsFromOptionsPreservesQuality(t *testing.T) {
	opts := options{quality: 600}
	settings := settingsFromOptions(opts)
	if settings.Quality != opts.quality {
		t.Errorf("settings quality = %v, want %v", settings.Quality, opts.quality)
	}
}

func TestParseArgsInvalidQuality(t *testing.T) {
	for _, args := range [][]string{
		{"--quality", "veryhigh"}, // not part of the documented interface
		{"--quality", "lossless"},
		{"--quality"},
	} {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("parseArgs(%v) expected an error", args)
		}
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

func TestParseArgsNoRecents(t *testing.T) {
	opts, err := parseArgs([]string{"--no-recents"})
	if err != nil || !opts.noRecents {
		t.Fatalf("no-recents = %v, %v", opts.noRecents, err)
	}
}

func TestFavoriteMarksCanonicalizesAliasesAndIsIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := favoriteMarks([]string{"add", "dot", "circle-bullet", "--config-file", path, "--create"}); err != nil {
		t.Fatal(err)
	}
	if err := favoriteMarks([]string{"add", "dot", "--config-file", path}); err != nil {
		t.Fatal(err)
	}
	settings, found, err := config.Load(path, true)
	if err != nil || !found {
		t.Fatalf("load settings: found=%v err=%v", found, err)
	}
	if len(settings.FavoriteSymbols) != 1 || settings.FavoriteSymbols[0] != "circle-bullet" {
		t.Fatalf("favorites = %#v", settings.FavoriteSymbols)
	}
	if err := favoriteMarks([]string{"remove", "dot", "--config-file", path}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	settings, _, err = config.Load(path, true)
	if err != nil || len(settings.FavoriteSymbols) != 0 {
		t.Fatalf("removed favorites = %#v, err=%v", settings.FavoriteSymbols, err)
	}
}

func TestParseArgsMarks(t *testing.T) {
	opts, err := parseArgs([]string{
		"--mark", "40.7,-74.0", "heart,", "Eiffel", "right,",
		"--mark", "center", "star,", "Center", "top,",
		"--marks-file", "marks.csv",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(opts.marks) != 2 || opts.marks[0].Name != "Eiffel" || !opts.marks[1].Center || opts.marksFile != "marks.csv" {
		t.Fatalf("unexpected marks options: %#v", opts)
	}
}
