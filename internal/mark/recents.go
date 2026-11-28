package mark

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const recentsVersion = 1

type Usage struct {
	Symbol string
	Lat    float64
	Lon    float64
}

type RecentInfo struct {
	Used   int
	First  time.Time
	Recent time.Time
}

type RecentStore struct {
	Version int                    `json:"version"`
	Symbols map[string]recentEntry `json:"symbols"`
}

type recentEntry struct {
	Coordinates []string `json:"coordinates"`
	First       string   `json:"first"`
	Recent      string   `json:"recent"`
}

func LoadRecents(path string) (RecentStore, error) {
	s := RecentStore{Version: recentsVersion, Symbols: map[string]recentEntry{}}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("reading recents %s: %w", path, err)
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return RecentStore{}, fmt.Errorf("parsing recents %s: %w", path, err)
	}
	if s.Version != recentsVersion {
		return RecentStore{}, fmt.Errorf("unsupported recents version %d", s.Version)
	}
	if s.Symbols == nil {
		s.Symbols = map[string]recentEntry{}
	}
	for symbol, entry := range s.Symbols {
		if entry.First == "" || entry.Recent == "" {
			return RecentStore{}, fmt.Errorf("invalid recents entry for %q", symbol)
		}
		if _, err := time.Parse(time.RFC3339Nano, entry.First); err != nil {
			return RecentStore{}, fmt.Errorf("invalid first timestamp for %q: %w", symbol, err)
		}
		if _, err := time.Parse(time.RFC3339Nano, entry.Recent); err != nil {
			return RecentStore{}, fmt.Errorf("invalid recent timestamp for %q: %w", symbol, err)
		}
	}
	return s, nil
}

func (s RecentStore) Save(path string, create bool) error {
	if s.Version == 0 {
		s.Version = recentsVersion
	}
	if s.Symbols == nil {
		s.Symbols = map[string]recentEntry{}
	}
	dir := filepath.Dir(path)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if !create {
			return fmt.Errorf("recents directory %s does not exist (use --create)", dir)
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

func (s *RecentStore) Record(usages []Usage, now time.Time) {
	if s.Symbols == nil {
		s.Symbols = map[string]recentEntry{}
	}
	if s.Version == 0 {
		s.Version = recentsVersion
	}
	for _, usage := range usages {
		if usage.Symbol == "" {
			continue
		}
		entry := s.Symbols[usage.Symbol]
		key := CoordinateKey(usage.Lat, usage.Lon)
		seen := false
		for _, existing := range entry.Coordinates {
			if existing == key {
				seen = true
				break
			}
		}
		if !seen {
			entry.Coordinates = append(entry.Coordinates, key)
		}
		if entry.First == "" {
			entry.First = now.UTC().Format(time.RFC3339Nano)
		}
		entry.Recent = now.UTC().Format(time.RFC3339Nano)
		s.Symbols[usage.Symbol] = entry
	}
}

func CoordinateKey(lat, lon float64) string {
	return fmt.Sprintf("%.6f,%.6f", math.Round(lat*1e6)/1e6, math.Round(lon*1e6)/1e6)
}

func (s RecentStore) Info(symbol string) RecentInfo {
	e, ok := s.Symbols[symbol]
	if !ok {
		return RecentInfo{}
	}
	info := RecentInfo{Used: len(e.Coordinates)}
	info.First, _ = time.Parse(time.RFC3339Nano, e.First)
	info.Recent, _ = time.Parse(time.RFC3339Nano, e.Recent)
	return info
}

func SortUsagesStable(symbols []string, store RecentStore, mode string) {
	sort.SliceStable(symbols, func(i, j int) bool {
		a, b := store.Info(symbols[i]), store.Info(symbols[j])
		switch mode {
		case "count-desc":
			if a.Used != b.Used {
				return a.Used > b.Used
			}
		case "count-asc":
			if a.Used != b.Used {
				return a.Used < b.Used
			}
		case "recent-desc":
			if !a.Recent.Equal(b.Recent) {
				return a.Recent.After(b.Recent)
			}
		case "recent-asc":
			if !a.Recent.Equal(b.Recent) {
				return a.Recent.Before(b.Recent)
			}
		case "used-desc":
			if !a.First.Equal(b.First) {
				return a.First.After(b.First)
			}
		case "used-asc":
			if !a.First.Equal(b.First) {
				return a.First.Before(b.First)
			}
		}
		return false
	})
}
