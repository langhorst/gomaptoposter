// Package config handles persistent gomaptoposter settings and platform paths.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Settings mirrors the user-facing generation options. Action and path-control
// flags are intentionally not represented here.
type Settings struct {
	City            string   `json:"city,omitempty"`
	Country         string   `json:"country,omitempty"`
	Latitude        string   `json:"latitude,omitempty"`
	Longitude       string   `json:"longitude,omitempty"`
	CountryLabel    string   `json:"country_label,omitempty"`
	Themes          []string `json:"themes,omitempty"`
	ThemesLocation  string   `json:"themes_location,omitempty"`
	AllThemes       bool     `json:"all_themes,omitempty"`
	Distance        int      `json:"distance,omitempty"`
	Width           float64  `json:"width,omitempty"`
	Height          float64  `json:"height,omitempty"`
	Quality         float64  `json:"quality,omitempty"`
	DisplayCity     string   `json:"display_city,omitempty"`
	DisplayCtry     string   `json:"display_country,omitempty"`
	FontFamily      string   `json:"font_family,omitempty"`
	Format          string   `json:"format,omitempty"`
	GPX             string   `json:"gpx,omitempty"`
	Buffer          float64  `json:"buffer,omitempty"`
	RouteColor      string   `json:"route_color,omitempty"`
	RouteWidth      string   `json:"route_width,omitempty"`
	OutputDir       string   `json:"output_dir,omitempty"`
	CacheDir        string   `json:"cache_dir,omitempty"`
	FontsDir        string   `json:"fonts_dir,omitempty"`
	FavoriteSymbols []string `json:"favorite_symbols,omitempty"`
	Mirror          string   `json:"mirror,omitempty"`
}

// DataDir returns the application data directory for the current platform.
func DataDir() (string, error) {
	var base string
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "Library", "Application Support")
	case "windows":
		base = os.Getenv("LocalAppData")
		if base == "" {
			return "", fmt.Errorf("LocalAppData is not set")
		}
	default:
		base = os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(base, "gomaptoposter"), nil
}

// Paths resolves explicit CLI/environment configuration locations. Explicit
// locations are relative to the working directory.
func Paths(fileArg, dirArg string) (path, dataDir string, explicit bool, err error) {
	dataDir, err = DataDir()
	if err != nil {
		return "", "", false, err
	}
	if fileArg != "" && dirArg != "" {
		return "", "", false, fmt.Errorf("--config-file and --config-dir are mutually exclusive")
	}
	// A CLI location takes precedence over both environment variables. Do not
	// let the unused environment counterpart create a false conflict.
	if fileArg == "" && dirArg == "" {
		fileArg = os.Getenv("GOMAPTOPOSTER_CONFIG_FILE")
		dirArg = os.Getenv("GOMAPTOPOSTER_CONFIG_DIR")
	}
	if fileArg != "" {
		return filepath.Clean(fileArg), dataDir, true, nil
	}
	if dirArg != "" {
		return filepath.Join(filepath.Clean(dirArg), "config.json"), dataDir, true, nil
	}
	return filepath.Join(dataDir, "config.json"), dataDir, false, nil
}

// Load reads settings. A missing default config is normal; a missing explicit
// config path is an error unless the caller is preparing to create it.
func Load(path string, explicit bool) (Settings, bool, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Settings{}, false, nil
	}
	if err != nil {
		return Settings{}, false, fmt.Errorf("reading settings %s: %w", path, err)
	}
	cleaned, err := stripComments(b)
	if err != nil {
		return Settings{}, false, err
	}
	var s Settings
	if err := json.Unmarshal(cleaned, &s); err != nil {
		return Settings{}, false, fmt.Errorf("parsing settings %s: %w", path, err)
	}
	return s, true, nil
}

// Save writes settings using stable two-space JSON.
func Save(path string, s Settings, create bool) error {
	dir := filepath.Dir(path)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if !create {
			return fmt.Errorf("settings directory %s does not exist (use --create)", dir)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return os.WriteFile(path, b, 0o644)
}

// stripComments accepts JSON5-style // and /* */ comments while preserving
// comment-like text inside quoted strings.
func stripComments(src []byte) ([]byte, error) {
	var out bytes.Buffer
	inString, escaped, lineComment, blockComment := false, false, false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if lineComment {
			if c == '\n' {
				lineComment = false
				out.WriteByte(c)
			}
			continue
		}
		if blockComment {
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				blockComment = false
				i++
			}
			continue
		}
		if inString {
			out.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out.WriteByte(c)
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '/' {
			lineComment = true
			i++
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '*' {
			blockComment = true
			i++
			continue
		}
		out.WriteByte(c)
	}
	if blockComment {
		return nil, fmt.Errorf("unterminated block comment")
	}
	return []byte(strings.TrimSpace(out.String())), nil
}
