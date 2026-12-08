package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCommentedJSONAndSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	input := `{
  // keep this comment only while reading
  "city": "Paris",
  "distance": 18000,
  "unknown": true
}`
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	s, found, err := Load(path, true)
	if err != nil || !found {
		t.Fatalf("Load() = %#v, %v, %v", s, found, err)
	}
	if s.City != "Paris" || s.Distance != 18000 {
		t.Fatalf("unexpected settings: %#v", s)
	}
	if err := Save(path, s, false); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "keep this comment") {
		t.Error("saved settings retained a comment")
	}
	if !strings.Contains(string(b), "  \"city\": \"Paris\"") {
		t.Error("saved settings are not two-space indented")
	}
}

func TestSaveAndLoadCacheAndMirrorSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Settings{CacheDir: "/tmp/map-cache", Mirror: "europe"}
	if err := Save(path, want, false); err != nil {
		t.Fatal(err)
	}
	got, found, err := Load(path, true)
	if err != nil || !found {
		t.Fatalf("Load() = %#v, %v, %v", got, found, err)
	}
	if got.CacheDir != want.CacheDir || got.Mirror != want.Mirror {
		t.Fatalf("settings = %#v, want %#v", got, want)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"cache_dir": "/tmp/map-cache"`) || !strings.Contains(string(data), `"mirror": "europe"`) {
		t.Fatalf("saved settings missing new fields: %s", data)
	}
}

func TestSaveAndLoadMultipleThemesAndLocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	want := Settings{Themes: []string{"noir", "blueprint"}, ThemesLocation: "cli"}
	if err := Save(path, want, false); err != nil {
		t.Fatal(err)
	}
	got, found, err := Load(path, true)
	if err != nil || !found {
		t.Fatalf("Load() = %#v, %v, %v", got, found, err)
	}
	if strings.Join(got.Themes, ",") != "noir,blueprint" || got.ThemesLocation != "cli" {
		t.Fatalf("settings = %#v", got)
	}
}

func TestLoadRejectsLegacyScalarTheme(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"themes":"noir"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(path, true); err == nil {
		t.Fatal("expected scalar theme to be rejected")
	}
}

func TestSaveRequiresCreateForMissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "config.json")
	if err := Save(path, Settings{City: "Paris"}, false); err == nil {
		t.Fatal("expected missing-directory error")
	}
	if err := Save(path, Settings{City: "Paris"}, true); err != nil {
		t.Fatal(err)
	}
}
