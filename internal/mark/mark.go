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
)

const (
	DefaultSymbol     = "dot"
	DefaultPosition   = "bottom"
	DefaultSymbolSize = 10.0
	DefaultNameSize   = 12.0
)

// Symbols maps accepted symbol names to their glyphs.
var Symbols = map[string]string{
	"dot":           "⏺",
	"star":          "★",
	"star-solid":    "★",
	"star-outline":  "☆",
	"heart":         "♥︎",
	"heart-solid":   "♥︎",
	"heart-outline": "♡",
	"smiley":        "☺︎",
	"x-spot":        "✘",
	"nuclear":       "☢︎",
	"bio":           "☣︎",
	"skulls":        "☠︎",
	"anchor":        "⚓︎",
	"circle":        "o",
	"no":            "⃠",
	"warning":       "⚠",
	"bang":          "!",
}

var positions = map[string]bool{
	"left": true, "right": true, "top": true, "bottom": true,
	"topleft": true, "topright": true, "bottomleft": true,
	"bottomright": true, "none": true,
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
	if _, ok := Symbols[m.Symbol]; !ok {
		return fmt.Errorf("unknown mark symbol %q", m.Symbol)
	}
	if !positions[m.Position] {
		return fmt.Errorf("unknown mark position %q", m.Position)
	}
	if m.SymbolSize <= 0 || m.NameSize <= 0 {
		return fmt.Errorf("mark sizes must be positive")
	}
	return nil
}
