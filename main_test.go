package main

import (
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gomaptoposter/internal/config"
	"gomaptoposter/internal/geo"
	"gomaptoposter/internal/mark"
	"gomaptoposter/internal/theme"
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

func TestSettingsActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := saveSettingsAction([]string{
		"--config-file", path, "--create", "--city", "Paris", "--country", "France",
		"--distance", "12000", "--all-themes", "--font-family", "Noto Sans",
	}); err != nil {
		t.Fatal(err)
	}

	settings, found, err := config.Load(path, true)
	if err != nil || !found {
		t.Fatalf("saved settings = %#v, found=%v, err=%v", settings, found, err)
	}
	if settings.City != "Paris" || settings.Distance != 12000 || !settings.AllThemes {
		t.Fatalf("unexpected saved settings: %#v", settings)
	}

	oldArgv := os.Args
	os.Args = []string{"custom-poster"}
	t.Cleanup(func() { os.Args = oldArgv })
	output, err := captureMainOutput(t, func() error {
		return showSettingsAction([]string{"--config-file", path})
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"Saved settings:", "distance", "12000", "custom-poster", "--all-themes"} {
		if !strings.Contains(output, expected) {
			t.Errorf("show output missing %q: %s", expected, output)
		}
	}

	exportPath := filepath.Join(t.TempDir(), "export.json")
	if err := exportSettingsAction([]string{"--config-file", path, "--output", exportPath}); err != nil {
		t.Fatal(err)
	}
	if err := exportSettingsAction([]string{"--config-file", path, "--output", exportPath}); err == nil {
		t.Fatal("expected export overwrite error")
	}
	if err := exportSettingsAction([]string{"--config-file", path, "--output", exportPath, "--overwrite"}); err != nil {
		t.Fatal(err)
	}

	if err := deleteSettingsAction([]string{"distance", "all-themes", "--config-file", path}); err != nil {
		t.Fatal(err)
	}
	settings, _, err = config.Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Distance != 0 || settings.AllThemes {
		t.Fatalf("deleted settings retained values: %#v", settings)
	}
}

func TestSettingsActionsRequireExistingConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")
	if err := showSettingsAction([]string{"--config-file", path}); err == nil {
		t.Fatal("expected missing config error from show")
	}
	if err := exportSettingsAction([]string{"--config-file", path}); err == nil {
		t.Fatal("expected missing config error from export")
	}
	if err := deleteSettingsAction([]string{"distance", "--config-file", path}); err == nil {
		t.Fatal("expected missing config error from delete")
	}
}

func TestHelpUsesRequestedCommandName(t *testing.T) {
	output, err := captureMainOutput(t, func() error {
		return printCommandHelp("theme", "poster-tool")
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "poster-tool theme list") || strings.Contains(output, "gomaptoposter theme list") {
		t.Fatalf("unexpected command-specific help: %s", output)
	}

	output, err = captureMainOutput(t, func() error {
		printExamples("poster-tool")
		return nil
	})
	if !strings.Contains(output, "poster-tool --city") || strings.Contains(output, "gomaptoposter --city") {
		t.Fatalf("unexpected general help: %s", output)
	}
}

func TestCommandHelpHasConsistentSections(t *testing.T) {
	for _, kind := range []string{"generate", "theme", "font", "mark", "settings"} {
		t.Run(kind, func(t *testing.T) {
			output, err := captureMainOutput(t, func() error {
				return printCommandHelp(kind, "poster-tool")
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, section := range []string{"Usage:", "Examples:", "Options:", "Notes:"} {
				if !strings.Contains(output, section) {
					t.Errorf("help output missing %q: %s", section, output)
				}
			}
			if strings.Contains(output, "gomaptoposter") || !strings.Contains(output, "poster-tool") {
				t.Errorf("help output did not use supplied command name: %s", output)
			}
		})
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

func TestFavoriteMarksSupportsConfigDirAndEnvironment(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "settings")
	if err := favoriteMarks([]string{"add", "heart", "--config-dir", dir, "--create"}); err != nil {
		t.Fatal(err)
	}
	settings, found, err := config.Load(filepath.Join(dir, "config.json"), true)
	if err != nil || !found || len(settings.FavoriteSymbols) != 1 {
		t.Fatalf("config-dir settings = %#v, %v, %v", settings, found, err)
	}

	envDir := filepath.Join(t.TempDir(), "env-settings")
	t.Setenv("GOMAPTOPOSTER_CONFIG_DIR", envDir)
	if err := favoriteMarks([]string{"add", "dot", "--create"}); err != nil {
		t.Fatal(err)
	}
	settings, found, err = config.Load(filepath.Join(envDir, "config.json"), true)
	if err != nil || !found || len(settings.FavoriteSymbols) != 1 || settings.FavoriteSymbols[0] != "circle-bullet" {
		t.Fatalf("environment settings = %#v, %v, %v", settings, found, err)
	}
}

func TestRecordRecentUsageResolvesCenterAndDeduplicates(t *testing.T) {
	dir := t.TempDir()
	center := geo.Point{Lat: 40.1234567, Lon: -73.7654321}
	marks := []mark.Mark{
		{Symbol: "heart", Lat: center.Lat, Lon: center.Lon},
		{Symbol: "heart", Center: true},
		{Symbol: "heart", Lat: 41, Lon: -74},
	}
	if err := recordRecentUsage(marks, center, filepath.Join(dir, "config.json"), false, false); err != nil {
		t.Fatal(err)
	}
	store, err := mark.LoadRecents(filepath.Join(dir, "recents.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Info("suit-heart-solid").Used; got != 2 {
		t.Fatalf("center/dedup used = %d, want 2", got)
	}
}

func TestRecordRecentUsageCanBeDisabled(t *testing.T) {
	dir := t.TempDir()
	if err := recordRecentUsage([]mark.Mark{{Symbol: "heart", Lat: 1, Lon: 2}}, geo.Point{}, filepath.Join(dir, "config.json"), true, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "recents.json")); !os.IsNotExist(err) {
		t.Fatalf("recents file exists or unexpected error: %v", err)
	}
}

func TestMarkListFiltersSearchesAndAutoEnablesExtended(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := config.Save(configPath, config.Settings{FavoriteSymbols: []string{"circle-bullet", "suit-heart-solid"}}, false); err != nil {
		t.Fatal(err)
	}
	store, err := mark.LoadRecents(filepath.Join(dir, "recents.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	store.Record([]mark.Usage{{Symbol: "suit-heart-solid", Lat: 40, Lon: -73}}, now)
	if err := store.Save(filepath.Join(dir, "recents.json"), false); err != nil {
		t.Fatal(err)
	}

	output, err := captureMainOutput(t, func() error {
		return listMarks([]string{"--favorites", "--argument", "heart", "--config-file", configPath, "--format", "csv"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "fav") || !strings.Contains(output, "suit-heart-solid") || strings.Contains(output, "circle-bullet") {
		t.Fatalf("favorite output = %s", output)
	}

	output, err = captureMainOutput(t, func() error {
		return listMarks([]string{"--recents", "--no-extended", "--config-file", configPath, "--format", "csv"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output, "fav") || !strings.Contains(output, "suit-heart-solid") || strings.Contains(output, "circle-bullet") {
		t.Fatalf("recent output = %s", output)
	}
}

func TestMarkListOptionValidationAndExtendedFormats(t *testing.T) {
	if err := listMarks([]string{"--favorites", "--recents"}); err == nil {
		t.Fatal("expected incompatible filter error")
	}
	if err := listMarks([]string{"--sort", "count-desc"}); err == nil {
		t.Fatal("expected sort context error")
	}
	if err := listMarks([]string{"--recents", "--sort", "unknown"}); err == nil {
		t.Fatal("expected invalid sort error")
	}

	symbol, err := mark.Lookup("heart")
	if err != nil {
		t.Fatal(err)
	}
	row := markListRow{Symbol: symbol, Favorite: true, Info: mark.RecentInfo{Used: 2, First: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), Recent: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)}}
	for _, format := range []string{"table", "csv", "markdown"} {
		output, err := captureMainOutput(t, func() error { return writeMarkList([]markListRow{row}, format, true) })
		if err != nil {
			t.Fatal(err)
		}
		for _, expected := range []string{"fav", "recent", "first", "used", "Y", "2026-01-03", "2026-01-02", "2"} {
			if !strings.Contains(output, expected) {
				t.Errorf("%s output missing %q: %s", format, expected, output)
			}
		}
	}
}

func captureMainOutput(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	callErr := fn()
	_ = w.Close()
	os.Stdout = old
	b, readErr := io.ReadAll(r)
	_ = r.Close()
	if callErr == nil {
		callErr = readErr
	}
	return string(b), callErr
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

func TestAddThemesReportsAllInputErrorsBeforeWriting(t *testing.T) {
	inputDir := t.TempDir()
	destDir := filepath.Join(t.TempDir(), "themes")
	if err := os.WriteFile(filepath.Join(inputDir, "bad-one.json"), []byte(`{"name":"bad one","bg":"not-a-color"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inputDir, "bad-two.json"), []byte(`{"name":"bad two","text":"not-a-color"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	valid := []byte(`{
  "name": "valid",
  "description": "valid theme",
  "bg": "#000000",
  "text": "#ffffff",
  "gradient_color": "#000000",
  "water": "#000000",
  "parks": "#000000",
  "road_motorway": "#000000",
  "road_primary": "#000000",
  "road_secondary": "#000000",
  "road_tertiary": "#000000",
  "road_residential": "#000000",
  "road_default": "#000000"
}`)
	if err := os.WriteFile(filepath.Join(inputDir, "valid.json"), valid, 0o644); err != nil {
		t.Fatal(err)
	}

	output, err := captureMainOutput(t, func() error {
		return addThemes([]string{inputDir, "--themes-dir", destDir, "--create"})
	})
	if err == nil {
		t.Fatal("expected theme add to report validation errors")
	}
	for _, name := range []string{"bad-one.json", "bad-two.json"} {
		if !strings.Contains(output, name) {
			t.Errorf("error output missing %s: %s", name, output)
		}
	}
	if !strings.Contains(output, "Error: theme ") || !strings.Contains(output, "(bad one): invalid theme") {
		t.Fatalf("expected source-context error output: %s", output)
	}
	if strings.Contains(output, ": added") || strings.Contains(output, ": exists") {
		t.Fatalf("theme results should be withheld when validation fails: %s", output)
	}
	if !strings.Contains(output, "Summary: ok=1, warnings=0, errors=2, total=3") {
		t.Fatalf("unexpected error summary: %s", output)
	}
	if _, statErr := os.Stat(filepath.Join(destDir, "valid.json")); !os.IsNotExist(statErr) {
		t.Fatalf("valid theme was written despite input errors: %v", statErr)
	}
}

func TestAddThemesKeepsSanitizedSourceFilename(t *testing.T) {
	inputDir := t.TempDir()
	destDir := filepath.Join(t.TempDir(), "themes")
	filename := "water_-_deep_blue.json"
	data := []byte(`{
	  "name": "Water - Deep Blue",
  "description": "valid theme",
  "bg": "#000000",
  "text": "#ffffff",
  "gradient_color": "#000000",
  "water": "#000000",
  "parks": "#000000",
  "road_motorway": "#000000",
  "road_primary": "#000000",
  "road_secondary": "#000000",
  "road_tertiary": "#000000",
  "road_residential": "#000000",
  "road_default": "#000000"
}`)
	if err := os.WriteFile(filepath.Join(inputDir, filename), data, 0o644); err != nil {
		t.Fatal(err)
	}

	output, err := captureMainOutput(t, func() error {
		return addThemes([]string{inputDir, "--themes-dir", destDir, "--create", "--keep-filename"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "Warning: theme ") || !strings.Contains(output, "(Water - Deep Blue): source filename contains suspect characters") {
		t.Fatalf("expected suspect filename warning, got: %s", output)
	}
	if !strings.Contains(output, "Water - Deep Blue: added") {
		t.Fatalf("expected added result, got: %s", output)
	}
	if !strings.Contains(output, "Summary: added=1, exists=0, warnings=1, total=1") {
		t.Fatalf("unexpected added summary: %s", output)
	}
	if _, err := os.Stat(filepath.Join(destDir, filename)); err != nil {
		t.Fatalf("source filename was not preserved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destDir, "water_deep_blue.json")); !os.IsNotExist(err) {
		t.Fatalf("name-derived filename was installed: %v", err)
	}
	resolver := theme.Resolver{CLI: destDir}
	ref, err := resolver.Find("water_-_deep_blue", "")
	if err != nil {
		t.Fatalf("sanitized theme could not be loaded: %v", err)
	}
	if ref.Source != theme.SourceCLI {
		t.Fatalf("loaded theme source = %q, want %q", ref.Source, theme.SourceCLI)
	}
	output, err = captureMainOutput(t, func() error {
		return addThemes([]string{inputDir, "--themes-dir", destDir, "--keep-filename"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "Water - Deep Blue: exists") {
		t.Fatalf("expected existing result, got: %s", output)
	}
	if !strings.Contains(output, "Summary: added=0, exists=1, warnings=1, total=1") {
		t.Fatalf("unexpected existing summary: %s", output)
	}
}

func TestThemeSourceFilenamePreservesDashesAmpersandsAndUnderscores(t *testing.T) {
	cases := map[string]string{
		"water_-_deep_blue.json": "water_-_deep_blue",
		"red&blue--_.json":       "red&blue--_",
	}
	for input, want := range cases {
		got, err := themeSourceFilename(input)
		if err != nil {
			t.Fatalf("themeSourceFilename(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("themeSourceFilename(%q) = %q, want %q", input, got, want)
		}
	}
}
