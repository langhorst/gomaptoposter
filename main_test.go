package main

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paulmach/orb"

	"gomaptoposter/assets"
	"gomaptoposter/internal/config"
	"gomaptoposter/internal/fonts"
	"gomaptoposter/internal/geo"
	"gomaptoposter/internal/mark"
	"gomaptoposter/internal/osm"
	"gomaptoposter/internal/theme"
)

func TestExportDefaultThemePreservesRawJSON(t *testing.T) {
	want, err := assets.FS.ReadFile("themes/terracotta.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := captureMainOutput(t, func() error {
		return exportTheme([]string{"--themes-location", "default", "terracotta"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("exported default theme differs from embedded asset:\n got: %q\nwant: %q", got, string(want))
	}
}

type recordingMapFetcher struct {
	calls  map[string]int
	errors map[string]error
	roads  []osm.Road
	water  []orb.Polygon
	coast  []orb.LineString
	rivers []orb.LineString
	parks  []orb.Polygon
	rails  []osm.Rail
}

func newRecordingMapFetcher() *recordingMapFetcher {
	return &recordingMapFetcher{calls: map[string]int{}, errors: map[string]error{}}
}

func (f *recordingMapFetcher) call(name string) error {
	f.calls[name]++
	return f.errors[name]
}

func (f *recordingMapFetcher) FetchRoads(geo.Point, float64) ([]osm.Road, error) {
	return f.roads, f.call("roads")
}
func (f *recordingMapFetcher) FetchWater(geo.Point, float64) ([]orb.Polygon, error) {
	return f.water, f.call("water")
}
func (f *recordingMapFetcher) FetchCoastline(geo.Point, float64) ([]orb.LineString, error) {
	return f.coast, f.call("coastline")
}
func (f *recordingMapFetcher) FetchRivers(geo.Point, float64) ([]orb.LineString, error) {
	return f.rivers, f.call("rivers")
}
func (f *recordingMapFetcher) FetchParks(geo.Point, float64) ([]orb.Polygon, error) {
	return f.parks, f.call("parks")
}
func (f *recordingMapFetcher) FetchRails(geo.Point, float64) ([]osm.Rail, error) {
	return f.rails, f.call("rails")
}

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

func TestNormalizeActionCommandAcceptsPluralAndSingularForms(t *testing.T) {
	tests := map[string]string{
		"font": "fonts", "fonts": "fonts",
		"mark": "marks", "marks": "marks",
		"theme": "themes", "themes": "themes",
		"setting": "settings", "settings": "settings",
		"generate": "generate",
	}
	for input, want := range tests {
		if got := normalizeActionCommand(input); got != want || !isActionCommand(input) {
			t.Errorf("normalizeActionCommand(%q) = %q, action = %v; want %q", input, got, isActionCommand(input), want)
		}
	}
	if isActionCommand("unknown") || normalizeActionCommand("unknown") != "" {
		t.Error("unknown command was accepted")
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
	if opts.city != "New York" || opts.country != "USA" || len(opts.themes) != 1 || opts.themes[0] != "noir" {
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

func TestParseArgsMultipleThemesDeduplicatesInOrder(t *testing.T) {
	opts, err := parseArgs([]string{"--theme", "noir", "-t", "blueprint", "--theme=noir"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(opts.themes, ","); got != "noir,blueprint" {
		t.Fatalf("themes = %q, want noir,blueprint", got)
	}
}

func TestFetchMapDataFeatureFlags(t *testing.T) {
	for _, tc := range []struct {
		name          string
		noCoastline   bool
		noRails       bool
		wantCoastline int
		wantRails     int
	}{
		{name: "all layers", wantCoastline: 1, wantRails: 1},
		{name: "no coastline", noCoastline: true, wantCoastline: 0, wantRails: 1},
		{name: "no rails", noRails: true, wantCoastline: 1, wantRails: 0},
		{name: "no optional layers", noCoastline: true, noRails: true, wantCoastline: 0, wantRails: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetcher := newRecordingMapFetcher()
			fetcher.roads = []osm.Road{{Highway: "residential", Line: orb.LineString{{0, 0}, {1, 1}}}}
			_, err := fetchMapData(options{noCoastline: tc.noCoastline, noRails: tc.noRails}, geo.Point{}, 1000, 1000, 1000, fetcher)
			if err != nil {
				t.Fatal(err)
			}
			if fetcher.calls["roads"] != 1 || fetcher.calls["water"] != 1 || fetcher.calls["rivers"] != 1 || fetcher.calls["parks"] != 1 {
				t.Fatalf("required/optional calls = %#v", fetcher.calls)
			}
			if fetcher.calls["coastline"] != tc.wantCoastline {
				t.Fatalf("coastline calls = %d, want %d", fetcher.calls["coastline"], tc.wantCoastline)
			}
			if fetcher.calls["rails"] != tc.wantRails {
				t.Fatalf("rail calls = %d, want %d", fetcher.calls["rails"], tc.wantRails)
			}
		})
	}
}

func TestFetchMapDataRoadErrorsAreFatalOptionalErrorsAreIgnored(t *testing.T) {
	optional := newRecordingMapFetcher()
	optional.roads = []osm.Road{{Highway: "residential", Line: orb.LineString{{0, 0}, {1, 1}}}}
	optional.errors["water"] = io.ErrUnexpectedEOF
	optional.errors["coastline"] = io.ErrUnexpectedEOF
	optional.errors["rivers"] = io.ErrUnexpectedEOF
	optional.errors["parks"] = io.ErrUnexpectedEOF
	optional.errors["rails"] = io.ErrUnexpectedEOF
	if _, err := fetchMapData(options{}, geo.Point{}, 1000, 1000, 1000, optional); err != nil {
		t.Fatalf("optional layer error was fatal: %v", err)
	}

	required := newRecordingMapFetcher()
	required.errors["roads"] = io.ErrUnexpectedEOF
	if _, err := fetchMapData(options{}, geo.Point{}, 1000, 1000, 1000, required); err == nil {
		t.Fatal("road error was not fatal")
	}
}

func TestFetchMapDataPrependsCoastlineWater(t *testing.T) {
	fetcher := newRecordingMapFetcher()
	fetcher.roads = []osm.Road{{Highway: "residential", Line: orb.LineString{{0, 0}, {1, 1}}}}
	fetcher.water = []orb.Polygon{{orb.Ring{{0, 0}, {0.1, 0}, {0.1, 0.1}, {0, 0.1}, {0, 0}}}}
	fetcher.coast = []orb.LineString{{{-2, 0}, {2, 0}}}
	data, err := fetchMapData(options{}, geo.Point{}, 1000, 100000, 100000, fetcher)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.water) < 2 {
		t.Fatalf("water layers = %d, want coastline and explicit water", len(data.water))
	}
}

func TestParseArgsDefaults(t *testing.T) {
	opts, err := parseArgs([]string{"--city=Paris", "--country=France"})
	if err != nil {
		t.Fatalf("parseArgs: %v", err)
	}
	if len(opts.themes) != 0 || opts.distance != 18000 || opts.width != 12 || opts.height != 16 || opts.format != "png" || opts.quality != 300 {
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
		{name: "standweb", args: []string{"--quality", "web"}, want: 72},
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
	opts, err := parseArgs([]string{"--output-dir", "out", "--cache-dir", "cache", "--mirror", "europe", "--config-dir", "cfg", "--themes-dir", "themes", "--themes-location", "cli", "--save-settings", "--create", "--no-coastline", "--no-rails"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.outputDir != "out" || opts.cacheDir != "cache" || opts.mirror != "europe" || opts.configDir != "cfg" || opts.themesDir != "themes" || opts.themesLocation != "cli" || !opts.saveSettings || !opts.createPaths || !opts.noCoastline || !opts.noRails {
		t.Fatalf("unexpected feature options: %#v", opts)
	}
}

func TestThemeLocationValues(t *testing.T) {
	for _, value := range []string{"cli", "settings", "current", "os", "default", "all"} {
		if got, err := sourceFromString(value); err != nil || string(got) != value {
			t.Errorf("sourceFromString(%q) = %q, %v", value, got, err)
		}
	}
	if _, err := sourceFromString("themes-location"); err == nil {
		t.Fatal("expected invalid theme location")
	}
	if _, err := parseArgs([]string{"--theme-location", "cli"}); err == nil {
		t.Fatal("expected old --themes-location flag to be rejected")
	}
}

func TestValidateCacheDir(t *testing.T) {
	existing := t.TempDir()
	if got, err := validateCacheDir(existing, false); err != nil || got != existing {
		t.Fatalf("existing cache dir = %q, %v", got, err)
	}
	missing := filepath.Join(t.TempDir(), "cache")
	if _, err := validateCacheDir(missing, false); err == nil {
		t.Fatal("missing cache directory accepted without create")
	}
	got, err := validateCacheDir(missing, true)
	if err != nil || got != missing {
		t.Fatalf("created cache dir = %q, %v", got, err)
	}
	file := filepath.Join(t.TempDir(), "cache-file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := validateCacheDir(file, false); err == nil {
		t.Fatal("cache file accepted as directory")
	}
}

func TestSettingsActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := saveSettingsAction([]string{
		"--config-file", path, "--create", "--city", "Paris", "--country", "France",
		"--distance", "12000", "--all-themes", "--font-family", "Noto Sans",
		"--cache-dir", filepath.Join(t.TempDir(), "cache"), "--mirror", "europe",
	}); err != nil {
		t.Fatal(err)
	}

	settings, found, err := config.Load(path, true)
	if err != nil || !found {
		t.Fatalf("saved settings = %#v, found=%v, err=%v", settings, found, err)
	}
	if settings.City != "Paris" || settings.Distance != 12000 || !settings.AllThemes || settings.Mirror != "europe" {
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
	for _, expected := range []string{"Saved settings:", "distance", "12000", "custom-poster", "--all-themes", "--cache-dir", "--mirror", "europe"} {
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

	if err := deleteSettingsAction([]string{"distance", "all-themes", "cache-dir", "mirror", "--config-file", path}); err != nil {
		t.Fatal(err)
	}
	settings, _, err = config.Load(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Distance != 0 || settings.AllThemes || settings.CacheDir != "" || settings.Mirror != "" {
		t.Fatalf("deleted settings retained values: %#v", settings)
	}
}

func TestSaveSettingsSupportsMultipleThemesAndLocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := saveSettingsAction([]string{
		"--config-file", path, "--create", "--theme", "noir", "--theme", "blueprint", "--themes-location", "cli",
	}); err != nil {
		t.Fatal(err)
	}
	settings, found, err := config.Load(path, true)
	if err != nil || !found {
		t.Fatalf("Load() = %#v, %v, %v", settings, found, err)
	}
	if got := strings.Join(settings.Themes, ","); got != "noir,blueprint" || settings.ThemesLocation != "cli" {
		t.Fatalf("saved settings = %#v", settings)
	}

	output, err := captureMainOutput(t, func() error {
		return showSettingsAction([]string{"--config-file", path})
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"noir, blueprint", "--theme noir --theme blueprint", "--themes-location cli"} {
		if !strings.Contains(output, expected) {
			t.Errorf("settings output missing %q: %s", expected, output)
		}
	}

	if err := deleteSettingsAction([]string{"theme", "themes-location", "--config-file", path}); err != nil {
		t.Fatal(err)
	}
	settings, _, err = config.Load(path, true)
	if err != nil || len(settings.Themes) != 0 || settings.ThemesLocation != "" {
		t.Fatalf("cleared settings = %#v, %v", settings, err)
	}
}

func TestThemeOptionsRejectAllThemesWithSelectedThemes(t *testing.T) {
	if err := validateThemeOptions(options{allThemes: true, themes: []string{"noir"}}); err == nil {
		t.Fatal("expected all-themes conflict")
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

func TestFontListOutputFormatsAndTablePadding(t *testing.T) {
	entries := []fonts.ListEntry{
		{Name: "A", File: "%APP%/a.ttf"},
		{Name: "Medium", File: "%CACHE%/medium.ttf"},
		{Name: "A very long font", File: "%SYSTEM%/long.ttf"},
		{Name: "B", File: "%SYSTEM%/b.ttf"},
		{Name: "C", File: "%SYSTEM%/c.ttf"},
	}
	output, err := captureMainOutput(t, func() error { return writeFontList(entries, "table") })
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != len(entries)+1 || !strings.HasPrefix(lines[0], "Font Name") || !strings.Contains(lines[0], "File") {
		t.Fatalf("table output = %q", output)
	}
	if index := strings.Index(lines[1], "%APP%"); index != len("Font Name")+1 {
		t.Fatalf("table name was not padded to percentile width: %q (file index %d)", lines[1], index)
	}

	for _, format := range []string{"csv", "markdown"} {
		output, err := captureMainOutput(t, func() error { return writeFontList(entries[:1], format) })
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output, "Font Name") || !strings.Contains(output, "File") || !strings.Contains(output, "%APP%/a.ttf") {
			t.Fatalf("%s output = %q", format, output)
		}
	}
}

func TestFontListActionOptionValidation(t *testing.T) {
	for _, args := range [][]string{
		{"--format", "yaml"},
		{"--sort", "path"},
		{"--source", "unknown"},
		{"--search"},
	} {
		if err := listFontsAction(args); err == nil {
			t.Errorf("listFontsAction(%v) accepted invalid arguments", args)
		}
	}
}

func TestFontListCacheDirUsesExplicitAndSavedLocations(t *testing.T) {
	t.Setenv("GOMAPTOPOSTER_FONTS_DIR", "")
	t.Setenv("GOMAPTOPOSTER_CONFIG_FILE", "")
	t.Setenv("GOMAPTOPOSTER_CONFIG_DIR", "")
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := config.Save(configPath, config.Settings{FontsDir: "/saved/fonts"}, false); err != nil {
		t.Fatal(err)
	}
	if got, err := fontListCacheDir(configPath, ""); err != nil || got != "/saved/fonts" {
		t.Fatalf("saved fonts directory = %q, %v", got, err)
	}
	if got, err := fontListCacheDir("", ""); err != nil || filepath.Base(got) != "fonts" {
		t.Fatalf("default fonts directory = %q, %v", got, err)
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

func TestOutputFilenameAtUsesSharedTimestamp(t *testing.T) {
	timestamp := time.Date(2026, time.December, 3, 14, 15, 16, 0, time.UTC)
	first := outputFilenameAt("posters", "New York", "terracotta", "extra", "png", timestamp)
	second := outputFilenameAt("posters", "New York", "noir", "extra", "png", timestamp)
	if !strings.HasSuffix(first, "new_york-terracotta-extra-20261203_141516.png") {
		t.Fatalf("unexpected first output filename: %s", first)
	}
	if !strings.HasSuffix(second, "new_york-noir-extra-20261203_141516.png") {
		t.Fatalf("unexpected second output filename: %s", second)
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

func testThemeJSON(name, description string) []byte {
	return []byte(fmt.Sprintf(`{
  "name": %q,
  "description": %q,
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
}`, name, description))
}

func TestAddThemesIgnoreContinuesWithValidSources(t *testing.T) {
	inputDir, destDir := t.TempDir(), filepath.Join(t.TempDir(), "themes")
	if err := os.WriteFile(filepath.Join(inputDir, "bad.json"), []byte(`{"name":"bad","bg":"invalid"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inputDir, "good.json"), testThemeJSON("good", "valid"), 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := captureMainOutput(t, func() error {
		return addThemes([]string{inputDir, "--themes-dir", destDir, "--create", "--ignore"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "bad.json (bad): invalid theme") || !strings.Contains(output, "(ignored)") {
		t.Fatalf("missing ignored validation output: %s", output)
	}
	if !strings.Contains(output, "good: added") || !strings.Contains(output, "ignored=1") {
		t.Fatalf("missing valid result or ignored summary: %s", output)
	}
	if _, err := os.Stat(filepath.Join(destDir, "good.json")); err != nil {
		t.Fatalf("valid theme was not added: %v", err)
	}
}

func TestAddThemesDuplicateModesUseSemanticContent(t *testing.T) {
	destDir, inputDir := t.TempDir(), t.TempDir()
	existing := testThemeJSON("same", "original")
	if err := os.WriteFile(filepath.Join(destDir, "same.json"), existing, 0o644); err != nil {
		t.Fatal(err)
	}
	// The order differs, but canonical JSON should recognize this as equal.
	reordered := []byte(`{"road_default":"#000000","road_residential":"#000000","road_tertiary":"#000000","road_secondary":"#000000","road_primary":"#000000","road_motorway":"#000000","parks":"#000000","water":"#000000","gradient_color":"#000000","text":"#ffffff","bg":"#000000","description":"original","name":"same"}`)
	input := filepath.Join(inputDir, "incoming.json")
	if err := os.WriteFile(input, reordered, 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := captureMainOutput(t, func() error { return addThemes([]string{input, "--themes-dir", destDir}) })
	if err != nil || !strings.Contains(output, "same: exists") {
		t.Fatalf("semantic duplicate should exist, err=%v output=%s", err, output)
	}

	changed := testThemeJSON("same", "changed")
	if err := os.WriteFile(input, changed, 0o644); err != nil {
		t.Fatal(err)
	}
	output, err = captureMainOutput(t, func() error { return addThemes([]string{input, "--themes-dir", destDir, "--keep", "--diff"}) })
	if err == nil || !strings.Contains(output, "Difference:") || !strings.Contains(output, "duplicate theme name") {
		t.Fatalf("keep should report duplicate and diff, err=%v output=%s", err, output)
	}
	content, readErr := os.ReadFile(filepath.Join(destDir, "same.json"))
	if readErr != nil || string(content) != string(existing) {
		t.Fatalf("keep changed existing theme: %v", readErr)
	}

	output, err = captureMainOutput(t, func() error { return addThemes([]string{input, "--themes-dir", destDir, "--overwrite", "--diff"}) })
	if err != nil || !strings.Contains(output, "Difference:") {
		t.Fatalf("overwrite should report diff and succeed, err=%v output=%s", err, output)
	}
	content, readErr = os.ReadFile(filepath.Join(destDir, "same.json"))
	if readErr != nil || string(content) != string(changed) {
		t.Fatalf("overwrite did not replace existing theme: %v", readErr)
	}
	backups, globErr := filepath.Glob(filepath.Join(destDir, "same.*.json"))
	if globErr != nil || len(backups) != 1 {
		t.Fatalf("overwrite backup count = %d, err=%v; files=%v", len(backups), globErr, backups)
	}
	backupContent, readErr := os.ReadFile(backups[0])
	if readErr != nil || string(backupContent) != string(existing) {
		t.Fatalf("overwrite backup did not preserve old content: %v", readErr)
	}
	output, err = captureMainOutput(t, func() error {
		return addThemes([]string{input, "--themes-dir", destDir, "--quiet"})
	})
	if err != nil || strings.Contains(output, "same: exists") || !strings.Contains(output, "Summary: added=0, exists=1") {
		t.Fatalf("quiet should suppress only the exists result, err=%v output=%s", err, output)
	}
}

func TestParseThemeActionDuplicateModes(t *testing.T) {
	opts, err := parseThemeAction([]string{"--ignore", "--keep", "--diff", "--quiet"})
	if err != nil || !opts.ignore || !opts.keep || !opts.diff || !opts.quiet {
		t.Fatalf("parsed theme add options = %#v, err=%v", opts, err)
	}
	if _, err := parseThemeAction([]string{"--keep", "--overwrite"}); err == nil {
		t.Fatal("expected --keep and --overwrite conflict")
	}
	opts, err = parseThemeAction([]string{"--themes-location", "all"})
	if err != nil || opts.location != "all" {
		t.Fatalf("themes location = %#v, err=%v", opts, err)
	}
	if _, err := parseThemeAction([]string{"--theme-location", "all"}); err == nil {
		t.Fatal("expected old --themes-location argument to be rejected")
	}
}

func TestThemesListFiltersRequestedSource(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "custom.json"), testThemeJSON("Custom", "custom source"), 0o644); err != nil {
		t.Fatal(err)
	}
	output, err := captureMainOutput(t, func() error {
		return listThemesAction([]string{"--themes-dir", dir, "--themes-location", "cli"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "custom [cli]") || strings.Contains(output, "autumn [default]") {
		t.Fatalf("filtered theme list = %s", output)
	}
}

func TestSettingsPersistThemesLocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := saveSettingsAction([]string{"--config-file", path, "--create", "--themes-location", "all"}); err != nil {
		t.Fatal(err)
	}
	settings, found, err := config.Load(path, true)
	if err != nil || !found || settings.ThemesLocation != "all" {
		t.Fatalf("settings = %#v, found=%v, err=%v", settings, found, err)
	}
	if err := deleteSettingsAction([]string{"themes-location", "--config-file", path}); err != nil {
		t.Fatal(err)
	}
	settings, _, err = config.Load(path, true)
	if err != nil || settings.ThemesLocation != "" {
		t.Fatalf("cleared settings = %#v, err=%v", settings, err)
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

func TestValidateCacheDirUsesLegacyEnvironmentWhenUnset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CACHE_DIR", dir)
	if got, err := validateCacheDir("", false); got != dir || err != nil {
		t.Fatalf("Legacy validateCacheDir() = %q, want %q", got, dir)
	}
}

func TestValidateCacheDirUsesEnvironmentWhenUnset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOMAPTOPOSTER_CACHE_DIR", dir)
	if got, err := validateCacheDir("", false); got != dir || err != nil {
		t.Fatalf("validateCacheDir() = %q, want %q", got, dir)
	}
}

func TestValidateCacheDirExplicitOverridesLegacyEnvironment(t *testing.T) {
	envDir := t.TempDir()
	explicitDir := t.TempDir()
	t.Setenv("CACHE_DIR", envDir)
	if got, err := validateCacheDir(explicitDir, false); got != explicitDir || err != nil {
		t.Fatalf("Legacy validateCacheDir() = %q, want %q", got, explicitDir)
	}
}

func TestValidateCacheDirExplicitOverridesEnvironment(t *testing.T) {
	envDir := t.TempDir()
	explicitDir := t.TempDir()
	t.Setenv("GOMAPTOPOSTER_CACHE_DIR", envDir)
	if got, err := validateCacheDir(explicitDir, false); got != explicitDir || err != nil {
		t.Fatalf("validateCacheDir() = %q, want %q", got, explicitDir)
	}
}

func TestValidateFontsDirUsesEnvironmentWhenUnset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOMAPTOPOSTER_FONTS_DIR", dir)
	if got, err := validateFontsDir("", false); got != dir || err != nil {
		t.Fatalf("SetDir() = %q, want %q", got, dir)
	}
}

func TestValidateFontsOverridesEnvironment(t *testing.T) {
	envDir := t.TempDir()
	explicitDir := t.TempDir()
	t.Setenv("GOMAPTOPOSTER_FONTS_DIR", envDir)
	if got, err := validateFontsDir(explicitDir, false); got != explicitDir || err != nil {
		t.Fatalf("SetDir() = %q, want %q", got, explicitDir)
	}
}
