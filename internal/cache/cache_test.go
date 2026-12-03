package cache

import (
	"os"
	"path/filepath"
	"testing"
)

func isolateCacheState(t *testing.T) {
	t.Helper()
	oldDir, oldSet := cacheDir, isDirSet
	t.Cleanup(func() {
		cacheDir, isDirSet = oldDir, oldSet
	})
	cacheDir, isDirSet = "cache", false
}

func TestSetDirExplicitAndCacheRoundTrip(t *testing.T) {
	isolateCacheState(t)
	dir := t.TempDir()
	if got := SetDir(dir); got != dir || Dir() != dir {
		t.Fatalf("Dir() = %q, want %q", Dir(), dir)
	}
	if err := Set("example/key", []byte("cached")); err != nil {
		t.Fatal(err)
	}
	if got, ok := Get("example/key"); !ok || string(got) != "cached" {
		t.Fatalf("Get() = %q, %v", got, ok)
	}
	if _, err := os.Stat(filepath.Join(dir, "example_key.json")); err != nil {
		t.Fatal(err)
	}
}
