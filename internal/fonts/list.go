package fonts

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tdfont "github.com/tdewolff/font"
	"golang.org/x/image/font/sfnt"

	"gomaptoposter/assets"
)

// Source identifies where a font file came from.
type Source string

const (
	SourceApp    Source = "app"
	SourceCache  Source = "cache"
	SourceSystem Source = "system"
)

// ListOptions controls font inventory filtering and ordering.
type ListOptions struct {
	Search   string
	Sources  []Source
	Sort     string
	CacheDir string
}

// ListEntry is one usable font file available to the application.
type ListEntry struct {
	Name   string
	Path   string
	File   string
	Source Source
}

var listSystemEntries = func() ([]LocalFont, error) { return ListLocal() }

// List returns usable app, cached, and system fonts according to opts.
func List(opts ListOptions) ([]ListEntry, error) {
	sources, err := normalizeSources(opts.Sources)
	if err != nil {
		return nil, err
	}
	include := map[Source]bool{}
	for _, source := range sources {
		include[source] = true
	}

	entries := make([]ListEntry, 0)
	if include[SourceApp] {
		app, err := listAppEntries()
		if err != nil {
			return nil, err
		}
		entries = append(entries, app...)
	}
	if include[SourceCache] {
		cache, err := listCachedEntries(opts.CacheDir)
		if err != nil {
			return nil, err
		}
		entries = append(entries, cache...)
	}
	if include[SourceSystem] {
		system, err := listSystemEntries()
		if err != nil {
			return nil, err
		}
		for _, font := range system {
			entries = append(entries, ListEntry{Name: font.Family, Path: font.Path, Source: SourceSystem, File: systemFile(font.Path)})
		}
	}

	search := strings.ToLower(strings.TrimSpace(opts.Search))
	filtered := entries[:0]
	for _, entry := range entries {
		if search != "" && !strings.Contains(strings.ToLower(entry.Name), search) && !strings.Contains(strings.ToLower(filepath.Base(entry.Path)), search) && !strings.Contains(strings.ToLower(entry.File), search) {
			continue
		}
		filtered = append(filtered, entry)
	}
	entries = filtered
	for i := range entries {
		entries[i].File = displayFile(entries[i], opts.CacheDir)
	}
	if opts.Sort == "" || opts.Sort == "source" {
		sort.SliceStable(entries, func(i, j int) bool {
			if sourceRank(entries[i].Source) != sourceRank(entries[j].Source) {
				return sourceRank(entries[i].Source) < sourceRank(entries[j].Source)
			}
			return entryNameLess(entries[i], entries[j])
		})
	} else if opts.Sort == "name" {
		sort.SliceStable(entries, func(i, j int) bool {
			left, right := strings.ToLower(entries[i].Name), strings.ToLower(entries[j].Name)
			if left != right {
				return left < right
			}
			if sourceRank(entries[i].Source) != sourceRank(entries[j].Source) {
				return sourceRank(entries[i].Source) < sourceRank(entries[j].Source)
			}
			return entries[i].File < entries[j].File
		})
	} else {
		return nil, fmt.Errorf("invalid font list sort %q (choose source or name)", opts.Sort)
	}
	return entries, nil
}

func normalizeSources(values []Source) ([]Source, error) {
	if len(values) == 0 {
		return []Source{SourceApp, SourceCache, SourceSystem}, nil
	}
	result := make([]Source, 0, len(values))
	seen := map[Source]bool{}
	for _, source := range values {
		source = Source(strings.ToLower(string(source)))
		if source != SourceApp && source != SourceCache && source != SourceSystem {
			return nil, fmt.Errorf("invalid font list source %q (choose app, cache, or system)", source)
		}
		if !seen[source] {
			seen[source] = true
			result = append(result, source)
		}
	}
	return result, nil
}

func listAppEntries() ([]ListEntry, error) {
	files, err := assets.FS.ReadDir("fonts")
	if err != nil {
		return nil, err
	}
	entries := make([]ListEntry, 0, len(files))
	for _, file := range files {
		if file.IsDir() || !isFontFile(file.Name()) {
			continue
		}
		path := filepath.ToSlash(filepath.Join("fonts", file.Name()))
		data, err := assets.FS.ReadFile(path)
		if err != nil {
			return nil, err
		}
		name, err := fontFamilyName(data)
		if err != nil {
			return nil, fmt.Errorf("reading app font %s: %w", file.Name(), err)
		}
		entries = append(entries, ListEntry{Name: name, Path: path, Source: SourceApp})
	}
	return entries, nil
}

func listCachedEntries(dir string) ([]ListEntry, error) {
	if dir == "" {
		dir = fontCacheDir
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	entries := make([]ListEntry, 0)
	err := filepath.WalkDir(dir, func(path string, info os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() || !isFontFile(info.Name()) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		name, err := fontFamilyName(data)
		if err != nil {
			return nil
		}
		entries = append(entries, ListEntry{Name: name, Path: path, Source: SourceCache})
		return nil
	})
	return entries, err
}

func fontFamilyName(data []byte) (string, error) {
	sfntData, err := tdfont.ToSFNT(data)
	if err != nil {
		return "", err
	}
	collection, err := sfnt.ParseCollection(sfntData)
	if err != nil {
		return "", err
	}
	if collection.NumFonts() == 0 {
		return "", fmt.Errorf("font contains no faces")
	}
	font, err := collection.Font(0)
	if err != nil {
		return "", err
	}
	var buffer sfnt.Buffer
	name, err := font.Name(&buffer, sfnt.NameIDFamily)
	if err != nil || strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("font family name is unavailable")
	}
	return name, nil
}

func isFontFile(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ttf", ".ttc", ".otf", ".woff", ".woff2":
		return true
	default:
		return false
	}
}

func systemFile(path string) string { return filepath.Base(path) }

func displayFile(entry ListEntry, cacheDir string) string {
	switch entry.Source {
	case SourceApp:
		return "%APP%/" + filepath.Base(entry.Path)
	case SourceCache:
		if cacheDir == "" {
			cacheDir = fontCacheDir
		}
		rel, err := filepath.Rel(cacheDir, entry.Path)
		if err != nil || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || rel == ".." {
			rel = filepath.Base(entry.Path)
		}
		return "%CACHE%/" + filepath.ToSlash(rel)
	default:
		return "%SYSTEM%/" + filepath.ToSlash(entry.File)
	}
}

func sourceRank(source Source) int {
	switch source {
	case SourceApp:
		return 0
	case SourceCache:
		return 1
	default:
		return 2
	}
}

func entryNameLess(left, right ListEntry) bool {
	nameLeft, nameRight := strings.ToLower(left.Name), strings.ToLower(right.Name)
	if nameLeft != nameRight {
		return nameLeft < nameRight
	}
	return left.File < right.File
}
