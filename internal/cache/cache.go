// Package cache is a simple on-disk cache of raw response bytes, replacing the
// pickle cache in the Python program. Keys mirror the Python cache keys; values
// are stored as raw JSON so they remain inspectable.
package cache

import (
	"os"
	"path/filepath"
	"strings"
)

var cacheDir = "cache"
var isDirSet = false

func SetDir(requestedCacheDir string) string {
	if requestedCacheDir != "" {
		cacheDir = requestedCacheDir
	} else if d := os.Getenv("CACHE_DIR"); d != "" {
		cacheDir = d
	}
	isDirSet = true
	return cacheDir
}

// Dir returns the cache directory, honoring $CACHE_DIR (default "cache"),
// matching the Python CACHE_DIR behavior.
func Dir() string {
	if !isDirSet {
		return SetDir("")
	}
	return cacheDir
}

// path turns a cache key into a safe file path with a .json extension.
func path(key string) string {
	safe := strings.ReplaceAll(key, string(os.PathSeparator), "_")
	return filepath.Join(Dir(), safe+".json")
}

// Get returns the cached bytes for key, or (nil, false) if absent.
func Get(key string) ([]byte, bool) {
	b, err := os.ReadFile(path(key))
	if err != nil {
		return nil, false
	}
	return b, true
}

// Set writes value under key, creating the cache directory as needed. Errors
// are returned but are non-fatal to callers (caching is best-effort).
func Set(key string, value []byte) error {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path(key), value, 0o644)
}
