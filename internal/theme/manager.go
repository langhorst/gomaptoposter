package theme

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gomaptoposter/assets"
)

// Source identifies a theme search location.
type Source string

const (
	SourceCLI      Source = "cli"
	SourceSettings Source = "settings"
	SourceCurrent  Source = "current"
	SourceOS       Source = "os"
	SourceDefault  Source = "default"
	SourceAll      Source = "all"
)

// Ref describes a resolved theme and where it came from.
type Ref struct {
	Name   string
	Source Source
	Path   string
	Theme  Theme
	Raw    []byte
}

// Resolver searches custom and embedded theme sources in precedence order.
type Resolver struct {
	CLI, Settings, Current, OS string
}

// FilenameForName converts a display name into the sanitized filename stem
// used for lookup and storage.
func FilenameForName(name string) string {
	return SanitizeFilename(strings.ReplaceAll(strings.ToLower(name), " ", "_"))
}

// SanitizeFilename removes dashes and ampersands and collapses repeated
// underscores introduced by their removal.
func SanitizeFilename(filename string) string {
	filename = strings.NewReplacer("-", "", "&", "").Replace(filename)
	for strings.Contains(filename, "__") {
		filename = strings.ReplaceAll(filename, "__", "_")
	}
	return filename
}

var themeNameRE = regexp.MustCompile(`^[A-Za-z0-9_ &-]+$`)

func (r Resolver) dirs() []struct {
	source Source
	dir    string
} {
	return []struct {
		source Source
		dir    string
	}{
		{SourceCLI, r.CLI}, {SourceSettings, r.Settings}, {SourceCurrent, r.Current}, {SourceOS, r.OS},
	}
}

// Find resolves name using the standard precedence order or a requested source.
func (r Resolver) Find(name string, requested Source) (Ref, error) {
	for _, item := range r.dirs() {
		if requested != "" && requested != SourceAll && requested != item.source {
			continue
		}
		if item.dir == "" {
			continue
		}
		path := filepath.Join(item.dir, name+".json")
		b, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return Ref{}, fmt.Errorf("reading theme %q: %w", name, err)
		}
		t, err := parseTheme(b, name, true)
		if err != nil {
			return Ref{}, fmt.Errorf("parsing theme %s: %w", path, err)
		}
		return Ref{Name: name, Source: item.source, Path: path, Theme: t, Raw: b}, nil
	}
	if requested != "" && requested != SourceDefault && requested != SourceAll {
		return Ref{}, fmt.Errorf("theme %q not found in %s", name, requested)
	}
	b, err := assets.FS.ReadFile(filepath.Join("themes", name+".json"))
	if err != nil {
		return Ref{}, fmt.Errorf("theme %q not found", name)
	}
	t, err := parseTheme(b, name, false)
	if err != nil {
		return Ref{}, err
	}
	return Ref{Name: name, Source: SourceDefault, Theme: t, Raw: b}, nil
}

// List returns one entry per theme name, retaining the highest-precedence match.
func (r Resolver) List() ([]Ref, error) {
	return r.ListAt("")
}

// ListAt returns one entry per theme name from the requested source, retaining
// the highest-precedence match when no source is requested.
func (r Resolver) ListAt(requested Source) ([]Ref, error) {
	seen := map[string]bool{}
	var refs []Ref
	for _, item := range r.dirs() {
		if requested != "" && requested != SourceAll && requested != item.source {
			continue
		}
		if item.dir == "" {
			continue
		}
		entries, err := os.ReadDir(item.dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
				continue
			}
			name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			if seen[name] {
				continue
			}
			ref, err := r.Find(name, item.source)
			if err != nil {
				return nil, err
			}
			seen[name] = true
			refs = append(refs, ref)
		}
	}
	if requested != "" && requested != SourceAll && requested != SourceDefault {
		return refs, nil
	}
	names, err := List()
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if seen[name] {
			continue
		}
		ref, err := r.Find(name, SourceDefault)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Name < refs[j].Name })
	return refs, nil
}

// ListAll returns every valid theme entry from every source. It is used by
// --all-themes so same-name themes can be rendered with source-qualified names.
func (r Resolver) ListAll() ([]Ref, error) {
	return r.ListAllAt("")
}

// ListAllAt returns every valid theme entry from the requested source. With no
// source requested or SourceAll, it returns every entry from every source.
func (r Resolver) ListAllAt(requested Source) ([]Ref, error) {
	var refs []Ref
	for _, item := range r.dirs() {
		if requested != "" && requested != SourceAll && requested != item.source {
			continue
		}
		if item.dir == "" {
			continue
		}
		entries, err := os.ReadDir(item.dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
				continue
			}
			name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			ref, err := r.Find(name, item.source)
			if err != nil {
				return nil, err
			}
			refs = append(refs, ref)
		}
	}
	if requested != "" && requested != SourceAll && requested != SourceDefault {
		return refs, nil
	}
	defaults, err := List()
	if err != nil {
		return nil, err
	}
	for _, name := range defaults {
		ref, err := r.Find(name, SourceDefault)
		if err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}
	sort.SliceStable(refs, func(i, j int) bool {
		if refs[i].Name == refs[j].Name {
			return refs[i].Source < refs[j].Source
		}
		return refs[i].Name < refs[j].Name
	})
	return refs, nil
}

// ValidateBytes validates a custom theme and returns its normalized filename
// stem. The original, display-friendly name remains in Theme.Name.
func ValidateBytes(data []byte) (Theme, string, error) {
	var raw struct {
		Name string `json:"name"`
	}
	clean, err := stripComments(data)
	if err != nil {
		return Theme{}, "", err
	}
	if err := json.Unmarshal(clean, &raw); err != nil {
		return Theme{}, "", err
	}
	if strings.TrimSpace(raw.Name) == "" {
		return Theme{}, "", fmt.Errorf("name is required")
	}
	if !themeNameRE.MatchString(raw.Name) {
		return Theme{}, "", fmt.Errorf("name may contain letters, numbers, spaces, dashes, ampersands, and underscores: %s", raw.Name)
	}
	filename := FilenameForName(raw.Name)
	t, err := parseTheme(clean, filename, true)
	return t, filename, err
}

// CanonicalJSON strips supported comments and returns deterministic JSON for
// semantic comparisons. Object key order and formatting do not affect the
// result; array order and values remain significant.
func CanonicalJSON(data []byte) ([]byte, error) {
	clean, err := stripComments(data)
	if err != nil {
		return nil, err
	}
	var value interface{}
	if err := json.Unmarshal(clean, &value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func parseTheme(data []byte, filename string, custom bool) (Theme, error) {
	clean, err := stripComments(data)
	if err != nil {
		return Theme{}, err
	}
	var t Theme
	if err := json.Unmarshal(clean, &t); err != nil {
		return Theme{}, err
	}
	if custom {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(clean, &fields); err != nil {
			return Theme{}, err
		}
		for _, field := range []string{"name", "description", "bg", "text", "gradient_color", "water", "parks", "road_motorway", "road_primary", "road_secondary", "road_tertiary", "road_residential", "road_default"} {
			if _, ok := fields[field]; !ok {
				return Theme{}, fmt.Errorf("%s is required", field)
			}
		}
		if strings.TrimSpace(t.Name) == "" || !themeNameRE.MatchString(t.Name) {
			return Theme{}, fmt.Errorf("invalid theme name %q", t.Name)
		}
		if err := validateTheme(t); err != nil {
			return Theme{}, err
		}
	}
	return t, nil
}

func validateTheme(t Theme) error {
	fields := map[string]string{"bg": t.Bg, "text": t.Text, "gradient_color": t.GradientColor, "water": t.Water, "parks": t.Parks, "road_motorway": t.RoadMotorway, "road_primary": t.RoadPrimary, "road_secondary": t.RoadSecondary, "road_tertiary": t.RoadTertiary, "road_residential": t.RoadResidential, "road_default": t.RoadDefault}
	for name, value := range fields {
		if value == "" {
			return fmt.Errorf("%s is required", name)
		}
		if !validHex(value) {
			return fmt.Errorf("%s must be a hex color", name)
		}
	}
	if t.Route != "" && !validHex(t.Route) {
		return fmt.Errorf("route must be a hex color")
	}
	return nil
}

func validHex(s string) bool {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 3 && len(s) != 6 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

func stripComments(src []byte) ([]byte, error) {
	var out bytes.Buffer
	inString, escaped, line, block := false, false, false, false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if line {
			if c == '\n' {
				line = false
				out.WriteByte(c)
			}
			continue
		}
		if block {
			if c == '*' && i+1 < len(src) && src[i+1] == '/' {
				block = false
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
			line = true
			i++
			continue
		}
		if c == '/' && i+1 < len(src) && src[i+1] == '*' {
			block = true
			i++
			continue
		}
		out.WriteByte(c)
	}
	if block {
		return nil, fmt.Errorf("unterminated block comment")
	}
	return bytes.TrimSpace(out.Bytes()), nil
}
