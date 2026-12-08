package assets_test

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"testing"

	tdfont "github.com/tdewolff/font"

	"gomaptoposter/assets"
	"gomaptoposter/internal/theme"
)

func TestRequiredRobotoAssetsAreEmbeddedAndValid(t *testing.T) {
	for _, path := range []string{
		"fonts/Roboto-Light.ttf",
		"fonts/Roboto-Regular.ttf",
		"fonts/Roboto-Bold.ttf",
	} {
		t.Run(path, func(t *testing.T) {
			data, err := assets.FS.ReadFile(path)
			if err != nil {
				t.Fatalf("read embedded asset: %v", err)
			}
			if len(data) == 0 {
				t.Fatal("embedded font is empty")
			}
			if _, err := tdfont.ToSFNT(data); err != nil {
				t.Fatalf("decode TrueType font: %v", err)
			}
		})
	}
}

func TestEmbeddedSymbolsCSV(t *testing.T) {
	data, err := assets.FS.ReadFile("marks/symbols.csv")
	if err != nil {
		t.Fatalf("read embedded symbol catalog: %v", err)
	}
	r := csv.NewReader(strings.NewReader(string(data)))
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		t.Fatalf("read CSV header: %v", err)
	}

	required := []string{"Name", "Symbol", "Description", "Argument", "Alt Argument", "Group"}
	indexes := make(map[string]int, len(header))
	for i, column := range header {
		if _, exists := indexes[column]; exists {
			t.Fatalf("duplicate CSV column %q", column)
		}
		indexes[column] = i
	}
	for _, column := range required {
		if _, exists := indexes[column]; !exists {
			t.Fatalf("missing required CSV column %q", column)
		}
	}

	rows := 0
	validRows := 0
	for rowNumber := 2; ; rowNumber++ {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read CSV row %d: %v", rowNumber, err)
		}
		rows++
		if len(record) != len(header) {
			t.Errorf("CSV row %d has %d fields, want %d", rowNumber, len(record), len(header))
			continue
		}
		if record[indexes["Name"]] != "" && record[indexes["Symbol"]] != "" && record[indexes["Argument"]] != "" {
			validRows++
		}
	}
	if rows == 0 {
		t.Fatal("symbol catalog has no data rows")
	}
	if validRows == 0 {
		t.Fatal("symbol catalog has no valid data rows")
	}
}

func TestTerracottaThemeAssetIsValid(t *testing.T) {
	data, err := assets.FS.ReadFile("themes/terracotta.json")
	if err != nil {
		t.Fatalf("read embedded theme: %v", err)
	}
	var got theme.Theme
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode terracotta theme: %v", err)
	}
	if got.Name != "Terracotta" {
		t.Fatalf("theme name = %q, want Terracotta", got.Name)
	}
	if got.Description == "" {
		t.Fatal("theme description is empty")
	}

	colors := map[string]string{
		"bg":               got.Bg,
		"text":             got.Text,
		"gradient_color":   got.GradientColor,
		"water":            got.Water,
		"parks":            got.Parks,
		"road_motorway":    got.RoadMotorway,
		"road_primary":     got.RoadPrimary,
		"road_secondary":   got.RoadSecondary,
		"road_tertiary":    got.RoadTertiary,
		"road_residential": got.RoadResidential,
		"road_default":     got.RoadDefault,
		"rail_default":     got.RailDefault,
	}
	colorPattern := regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	for field, value := range colors {
		if !colorPattern.MatchString(value) {
			t.Errorf("theme color %s = %q, want #RRGGBB", field, value)
		}
	}
}
