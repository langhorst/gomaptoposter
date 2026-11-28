package mark

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestRecentStoreRoundsDeduplicatesAndUpdatesRecent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recents.json")
	store, err := LoadRecents(path)
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 11, 27, 10, 0, 0, 123, time.UTC)
	store.Record([]Usage{{Symbol: "heart", Lat: 40.1234567, Lon: -73.7654321}}, first)
	store.Record([]Usage{{Symbol: "heart", Lat: 40.1234566, Lon: -73.7654322}}, first.Add(time.Hour))
	info := store.Info("heart")
	if info.Used != 1 || !info.First.Equal(first) || !info.Recent.Equal(first.Add(time.Hour)) {
		t.Fatalf("info = %#v", info)
	}
	if err := store.Save(path, false); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadRecents(path)
	if err != nil || loaded.Info("heart").Used != 1 {
		t.Fatalf("loaded = %#v, err=%v", loaded, err)
	}
}

func TestRecentStoreRejectsMalformedData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recents.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"symbols":{"heart":{"coordinates":[],"first":"bad","recent":"bad"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRecents(path); err == nil {
		t.Fatal("expected malformed timestamp error")
	}
}

func TestRecentStoreRejectsUnsupportedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recents.json")
	if err := os.WriteFile(path, []byte(`{"version":2,"symbols":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRecents(path); err == nil {
		t.Fatal("expected version error")
	}
}

func TestRecentStoreCreatesMissingDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "recents.json")
	store, err := LoadRecents(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(path, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestSortUsagesAllModesAndStableTies(t *testing.T) {
	first := time.Date(2026, 11, 27, 10, 0, 0, 0, time.UTC)
	store := RecentStore{Version: recentsVersion, Symbols: map[string]recentEntry{
		"a": {Coordinates: []string{"1", "2"}, First: first.Format(time.RFC3339Nano), Recent: first.Add(time.Hour).Format(time.RFC3339Nano)},
		"b": {Coordinates: []string{"1"}, First: first.Add(2 * time.Hour).Format(time.RFC3339Nano), Recent: first.Add(3 * time.Hour).Format(time.RFC3339Nano)},
		"c": {Coordinates: []string{"1", "2"}, First: first.Format(time.RFC3339Nano), Recent: first.Add(time.Hour).Format(time.RFC3339Nano)},
	}}
	tests := []struct {
		mode string
		want []string
	}{
		{"count-desc", []string{"a", "c", "b"}}, {"count-asc", []string{"b", "a", "c"}},
		{"recent-desc", []string{"b", "a", "c"}}, {"recent-asc", []string{"a", "c", "b"}},
		{"used-desc", []string{"b", "a", "c"}}, {"used-asc", []string{"a", "c", "b"}},
	}
	for _, tt := range tests {
		got := []string{"a", "b", "c"}
		SortUsagesStable(got, store, tt.mode)
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %v want %v", tt.mode, got, tt.want)
		}
	}
}
