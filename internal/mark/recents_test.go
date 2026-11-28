package mark

import (
	"os"
	"path/filepath"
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
