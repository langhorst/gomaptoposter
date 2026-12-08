package fonts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gomaptoposter/assets"
)

func TestListSourcesFiltersAndSorts(t *testing.T) {
	oldSystem := listSystemEntries
	t.Cleanup(func() { listSystemEntries = oldSystem })
	listSystemEntries = func() ([]LocalFont, error) {
		return []LocalFont{
			{Family: "Zeta", Path: "/Users/test/Library/Fonts/zeta.ttf"},
			{Family: "Alpha", Path: "/Users/test/Library/Fonts/alpha.ttf"},
		}, nil
	}
	cacheDir := t.TempDir()
	regular, err := assets.FS.ReadFile("fonts/Roboto-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "cached.ttf"), regular, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "ignored.ttf"), []byte("not a font"), 0o644); err != nil {
		t.Fatal(err)
	}

	entries, err := List(ListOptions{CacheDir: cacheDir, Sort: "source"})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) < 6 {
		t.Fatalf("list returned %d entries, want app, cache, and system entries", len(entries))
	}
	seen := map[Source]bool{}
	lastRank := -1
	for _, entry := range entries {
		seen[entry.Source] = true
		if sourceRank(entry.Source) < lastRank {
			t.Fatalf("source sort regressed at %+v", entry)
		}
		lastRank = sourceRank(entry.Source)
		if strings.Contains(entry.File, "ignored") {
			t.Fatal("invalid cached font was listed")
		}
	}
	for _, source := range []Source{SourceApp, SourceCache, SourceSystem} {
		if !seen[source] {
			t.Errorf("source %q was not listed", source)
		}
	}

	entries, err = List(ListOptions{Sources: []Source{SourceApp}, Sort: "name"})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("app source returned no fonts")
	}
	for _, entry := range entries {
		if entry.Source != SourceApp || !strings.HasPrefix(entry.File, "%APP%/") {
			t.Fatalf("app entry = %+v", entry)
		}
	}

	entries, err = List(ListOptions{Sources: []Source{SourceSystem}, Search: "alpha", Sort: "name"})
	if err != nil || len(entries) != 1 || entries[0].Name != "Alpha" {
		t.Fatalf("system search = %+v, %v", entries, err)
	}
}

func TestListValidation(t *testing.T) {
	if _, err := List(ListOptions{Sources: []Source{"unknown"}}); err == nil {
		t.Fatal("unknown source was accepted")
	}
	if _, err := List(ListOptions{Sort: "unknown"}); err == nil {
		t.Fatal("unknown sort was accepted")
	}
}

func TestListMissingCacheDirectoryIsEmpty(t *testing.T) {
	entries, err := List(ListOptions{Sources: []Source{SourceCache}, CacheDir: filepath.Join(t.TempDir(), "missing")})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("missing cache entries = %+v", entries)
	}
}
