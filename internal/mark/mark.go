// Package mark parses and validates map marks supplied on the command line or
// in a CSV file.
package mark

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	"gomaptoposter/assets"
)

const (
	DefaultSymbol     = "dot"
	DefaultPosition   = "bottom"
	DefaultSymbolSize = 10.0
	DefaultNameSize   = 12.0
)

var positions = map[string]bool{
	"left": true, "right": true, "top": true, "bottom": true,
	"topleft": true, "topright": true, "bottomleft": true,
	"bottomright": true, "none": true,
}

// Symbol is one entry from the embedded symbol catalog.
type Symbol struct {
	Name          string
	Glyph         string
	Description   string
	Argument      string
	AltArgument   string
	Groups        []string
	SpacedName    string
	Decimal       string
	UnicodeNumber string
}

// SearchFilters controls catalog searches. Every non-empty filter must match;
// Search matches the global query against any searchable field.
type SearchFilters struct {
	Search      string
	Name        string
	Description string
	Argument    string
	Group       string
}

type Catalog struct {
	all      []Symbol
	argument map[string]Symbol
	alt      map[string]Symbol
}

// All returns catalog entries in source order.
func (c *Catalog) All() []Symbol { return append([]Symbol(nil), c.all...) }

var (
	registryOnce sync.Once
	registry     *Catalog
	registryErr  error
)

// Registry returns the embedded symbol catalog. The CSV is the only source of
// symbol names, aliases, glyphs, and metadata.
func Registry() (*Catalog, error) {
	registryOnce.Do(func() {
		registry, registryErr = loadSymbols()
	})
	return registry, registryErr
}

func loadSymbols() (*Catalog, error) {
	f, err := assets.FS.Open("marks/symbols.csv")
	if err != nil {
		return nil, fmt.Errorf("opening embedded symbol catalog: %w", err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = 9
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("reading embedded symbol header: %w", err)
	}
	want := []string{"Name", "Symbol", "Description", "Argument", "Alt Argument", "Group"}
	if !checkHeaders(header, want) {
		return nil, fmt.Errorf("invalid embedded symbol header %q", header)
	}
	result := &Catalog{argument: map[string]Symbol{}, alt: map[string]Symbol{}}
	for row := 2; ; row++ {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading embedded symbol row %d: %w", row, err)
		}
		s := Symbol{Name: record[0], Glyph: record[1], Description: record[2], Argument: record[3], AltArgument: record[4], Groups: splitGroups(record[5]), SpacedName: record[6], Decimal: record[7], UnicodeNumber: record[8]}
		key := strings.ToLower(strings.TrimSpace(s.Argument))
		if key == "" {
			return nil, fmt.Errorf("embedded symbol row %d has an empty argument", row)
		}
		if _, exists := result.argument[key]; exists {
			return nil, fmt.Errorf("duplicate embedded symbol argument %q", s.Argument)
		}
		if _, exists := result.alt[key]; exists {
			return nil, fmt.Errorf("symbol argument %q collides with an alternate argument", s.Argument)
		}
		result.argument[key] = s
		if alt := strings.ToLower(strings.TrimSpace(s.AltArgument)); alt != "" {
			if _, exists := result.alt[alt]; exists {
				return nil, fmt.Errorf("duplicate embedded symbol alternate argument %q", s.AltArgument)
			}
			if _, exists := result.argument[alt]; exists {
				return nil, fmt.Errorf("symbol alternate argument %q collides with an argument", s.AltArgument)
			}
			result.alt[alt] = s
		}
		result.all = append(result.all, s)
	}
	return result, nil
}

func checkHeaders(a, b []string) bool {
	required := make(map[string]struct{}, len(b))
	for _, value := range b {
		if _, exists := required[value]; exists {
			return false
		}
		required[value] = struct{}{}
	}
	found := make(map[string]struct{}, len(required))
	for _, value := range a {
		if _, wanted := required[value]; !wanted {
			continue
		}
		if _, duplicate := found[value]; duplicate {
			return false
		}
		found[value] = struct{}{}
	}
	return len(found) == len(required)
}

func splitGroups(value string) []string {
	parts := strings.Split(value, ",")
	groups := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			groups = append(groups, part)
		}
	}
	return groups
}

// Lookup resolves a primary or alternate command-line argument.
func Lookup(argument string) (Symbol, error) {
	r, err := Registry()
	if err != nil {
		return Symbol{}, err
	}
	key := strings.ToLower(strings.TrimSpace(argument))
	if s, ok := r.argument[key]; ok {
		return s, nil
	}
	if s, ok := r.alt[key]; ok {
		return s, nil
	}
	return Symbol{}, fmt.Errorf("unknown mark symbol %q", argument)
}

// Search returns catalog entries in CSV order.
func Search(filters SearchFilters) ([]Symbol, error) {
	r, err := Registry()
	if err != nil {
		return nil, err
	}
	var result []Symbol
	for _, s := range r.all {
		if filters.Search != "" && !matchesAny(s, filters.Search) {
			continue
		}
		if filters.Name != "" && !containsFold(s.Name, filters.Name) {
			continue
		}
		if filters.Description != "" && !containsFold(s.Description, filters.Description) {
			continue
		}
		if filters.Argument != "" && !containsFold(s.Argument, filters.Argument) && !containsFold(s.AltArgument, filters.Argument) {
			continue
		}
		if filters.Group != "" && !containsFold(strings.Join(s.Groups, ","), filters.Group) {
			continue
		}
		result = append(result, s)
	}
	return result, nil
}

func matchesAny(s Symbol, query string) bool {
	return containsFold(s.Name, query) || containsFold(s.Description, query) || containsFold(s.Argument, query) || containsFold(s.AltArgument, query) || containsFold(strings.Join(s.Groups, ","), query)
}

func containsFold(value, query string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(query))
}

// Mark describes one map symbol and its optional label.
type Mark struct {
	Lat, Lon    float64
	Center      bool
	Symbol      string
	SymbolColor string
	SymbolSize  float64
	Name        string
	Position    string
	NameColor   string
	NameFont    string
	NameSize    float64
}

// New returns a mark populated with the documented defaults.
func New() Mark {
	return Mark{Symbol: DefaultSymbol, Position: DefaultPosition, SymbolSize: DefaultSymbolSize, NameSize: DefaultNameSize}
}

// ParseCLI parses one --mark declaration. The first argument is coordinates or
// center; comma-bearing trailing arguments identify symbol and label option
// groups, while comma-free arguments are the label text.
func ParseCLI(args []string) (Mark, error) {
	if len(args) == 0 {
		return Mark{}, fmt.Errorf("--mark requires coordinates or center")
	}
	m := New()
	if strings.EqualFold(strings.TrimSpace(args[0]), "center") {
		m.Center = true
	} else {
		lat, lon, err := parsePair(args[0])
		if err != nil {
			return Mark{}, err
		}
		m.Lat, m.Lon = lat, lon
	}
	args = args[1:]
	if len(args) == 0 {
		return m, nil
	}
	if strings.Contains(args[0], ",") {
		if err := parseSymbolOptions(&m, args[0]); err != nil {
			return Mark{}, err
		}
		args = args[1:]
	}
	if len(args) > 0 && !strings.Contains(args[0], ",") {
		m.Name = args[0]
		args = args[1:]
	}
	if len(args) > 0 {
		if !strings.Contains(args[0], ",") {
			return Mark{}, fmt.Errorf("invalid --mark arguments: optional groups must contain commas")
		}
		if err := parseNameOptions(&m, args[0]); err != nil {
			return Mark{}, err
		}
		args = args[1:]
	}
	if len(args) != 0 {
		return Mark{}, fmt.Errorf("invalid --mark: too many arguments")
	}
	return m, nil
}

func parseSymbolOptions(m *Mark, value string) error {
	parts := strings.Split(value, ",")
	if len(parts) > 3 {
		return fmt.Errorf("invalid mark symbol options %q", value)
	}
	if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
		m.Symbol = strings.ToLower(strings.TrimSpace(parts[0]))
	}
	if len(parts) > 1 {
		m.SymbolColor = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 && strings.TrimSpace(parts[2]) != "" {
		size, err := positive(parts[2], "symbol size")
		if err != nil {
			return err
		}
		m.SymbolSize = size
	}
	return validateBasic(m)
}

func parseNameOptions(m *Mark, value string) error {
	parts := strings.Split(value, ",")
	if len(parts) > 4 {
		return fmt.Errorf("invalid mark label options %q", value)
	}
	if len(parts) > 0 && strings.TrimSpace(parts[0]) != "" {
		m.Position = strings.ToLower(strings.TrimSpace(parts[0]))
	}
	if len(parts) > 1 {
		m.NameColor = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		m.NameFont = strings.TrimSpace(parts[2])
	}
	if len(parts) > 3 && strings.TrimSpace(parts[3]) != "" {
		size, err := positive(parts[3], "name size")
		if err != nil {
			return err
		}
		m.NameSize = size
	}
	return validateBasic(m)
}

// LoadCSV reads the exact documented mark CSV schema.
func LoadCSV(path string) ([]Mark, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening marks file %s: %w", path, err)
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = 10
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("reading marks header: %w", err)
	}
	expected := []string{"latitude", "longitude", "symbol", "symbol_color", "symbol_size", "name", "position", "name_color", "name_font", "name_size"}
	for i := range expected {
		if header[i] != expected[i] {
			return nil, fmt.Errorf("invalid marks header: column %d is %q, want %q", i+1, header[i], expected[i])
		}
	}
	var result []Mark
	centerCount := 0
	for row := 2; ; row++ {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading marks row %d: %w", row, err)
		}
		m := New()
		m.Symbol = strings.ToLower(strings.TrimSpace(record[2]))
		if m.Symbol == "" {
			m.Symbol = DefaultSymbol
		}
		m.SymbolColor = strings.TrimSpace(record[3])
		m.Name = record[5]
		m.Position = strings.ToLower(strings.TrimSpace(record[6]))
		if m.Position == "" {
			m.Position = DefaultPosition
		}
		m.NameColor = strings.TrimSpace(record[7])
		m.NameFont = strings.TrimSpace(record[8])
		if record[4] != "" {
			m.SymbolSize, err = positive(record[4], "symbol size")
			if err != nil {
				return nil, fmt.Errorf("marks row %d: %w", row, err)
			}
		}
		if record[9] != "" {
			m.NameSize, err = positive(record[9], "name size")
			if err != nil {
				return nil, fmt.Errorf("marks row %d: %w", row, err)
			}
		}
		latText, lonText := strings.TrimSpace(record[0]), strings.TrimSpace(record[1])
		if latText == "" && lonText == "" && strings.EqualFold(strings.TrimSpace(m.Name), "center") {
			m.Center = true
			centerCount++
			if centerCount > 1 {
				return nil, fmt.Errorf("marks row %d: only one center mark is allowed", row)
			}
		} else {
			if latText == "" || lonText == "" {
				return nil, fmt.Errorf("marks row %d: latitude and longitude are required", row)
			}
			m.Lat, m.Lon, err = parsePair(latText + "," + lonText)
			if err != nil {
				return nil, fmt.Errorf("marks row %d: %w", row, err)
			}
		}
		if err := validateBasic(&m); err != nil {
			return nil, fmt.Errorf("marks row %d: %w", row, err)
		}
		result = append(result, m)
	}
	return result, nil
}

// Combine returns marks in drawing order. CLI center marks replace CSV center
// marks, and each input source is reversed to make earlier declarations topmost.
func Combine(cli, file []Mark) []Mark {
	cliHasCenter := false
	for _, m := range cli {
		cliHasCenter = cliHasCenter || m.Center
	}
	result := make([]Mark, 0, len(cli)+len(file))
	for i := len(file) - 1; i >= 0; i-- {
		if cliHasCenter && file[i].Center {
			continue
		}
		result = append(result, file[i])
	}
	for i := len(cli) - 1; i >= 0; i-- {
		result = append(result, cli[i])
	}
	return result
}

func parsePair(s string) (float64, float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("mark coordinates must be lat,long: %q", s)
	}
	lat, err := coordinate(parts[0])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid mark latitude: %w", err)
	}
	lon, err := coordinate(parts[1])
	if err != nil {
		return 0, 0, fmt.Errorf("invalid mark longitude: %w", err)
	}
	if lat < -90 || lat > 90 {
		return 0, 0, fmt.Errorf("mark latitude %v is outside -90..90", lat)
	}
	if lon < -180 || lon > 180 {
		return 0, 0, fmt.Errorf("mark longitude %v is outside -180..180", lon)
	}
	return lat, lon, nil
}

func coordinate(s string) (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("%q is not numeric", strings.TrimSpace(s))
	}
	return f, nil
}

func positive(s, label string) (float64, error) {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return 0, fmt.Errorf("invalid %s %q", label, strings.TrimSpace(s))
	}
	return f, nil
}

func validateBasic(m *Mark) error {
	if _, err := Lookup(m.Symbol); err != nil {
		return err
	}
	if !positions[m.Position] {
		return fmt.Errorf("unknown mark position %q", m.Position)
	}
	if m.SymbolSize <= 0 || m.NameSize <= 0 {
		return fmt.Errorf("mark sizes must be positive")
	}
	return nil
}
