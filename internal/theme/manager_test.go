package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateBytes(t *testing.T) {
	b := []byte(`{
  // comments are accepted
  "name": "night_run",
  "description": "dark",
  "bg": "#000",
  "text": "#ffffff",
  "gradient_color": "#000000",
  "water": "#123456",
  "parks": "#123456",
  "road_motorway": "#123456",
  "road_primary": "#123456",
  "road_secondary": "#123456",
  "road_tertiary": "#123456",
  "road_residential": "#123456",
  "road_default": "#123456"
}`)
	th, name, err := ValidateBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	if name != "night_run" || th.Bg != "#000" {
		t.Fatalf("unexpected theme: %q %#v", name, th)
	}
}

func TestValidateBytesNormalizesDisplayNameToFilename(t *testing.T) {
	b := []byte(`{
  "name": "Night Run",
  "description": "dark",
  "bg": "#000000",
  "text": "#ffffff",
  "gradient_color": "#000000",
  "water": "#000000",
  "parks": "#000000",
  "road_motorway": "#000000",
  "road_primary": "#000000",
  "road_secondary": "#000000",
  "road_tertiary": "#000000",
  "road_residential": "#000000",
  "road_default": "#000000"
}`)
	th, filename, err := ValidateBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	if th.Name != "Night Run" || filename != "night_run" {
		t.Fatalf("got name=%q filename=%q", th.Name, filename)
	}
}

func TestValidateBytesSanitizesDashesAndAmpersandsInName(t *testing.T) {
	b := []byte(`{"name":"Water - Deep & Blue","description":"dark","bg":"#000000","text":"#ffffff","gradient_color":"#000000","water":"#000000","parks":"#000000","road_motorway":"#000000","road_primary":"#000000","road_secondary":"#000000","road_tertiary":"#000000","road_residential":"#000000","road_default":"#000000"}`)
	_, filename, err := ValidateBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	if filename != "water_deep_blue" {
		t.Fatalf("filename = %q, want %q", filename, "water_deep_blue")
	}
}

func TestParseThemeAcceptsPreservedFilename(t *testing.T) {
	b := []byte(`{"name":"Water - Deep Blue","description":"dark","bg":"#000000","text":"#ffffff","gradient_color":"#000000","water":"#000000","parks":"#000000","road_motorway":"#000000","road_primary":"#000000","road_secondary":"#000000","road_tertiary":"#000000","road_residential":"#000000","road_default":"#000000"}`)
	if _, err := parseTheme(b, "water_-_deep_blue", true); err != nil {
		t.Fatalf("preserved filename should be accepted: %v", err)
	}
}

func TestSanitizeFilename(t *testing.T) {
	if got := SanitizeFilename("water_-_deep_blue"); got != "water_deep_blue" {
		t.Fatalf("SanitizeFilename() = %q, want %q", got, "water_deep_blue")
	}
	if got := SanitizeFilename("red&blue--_.json"); got != "redblue_.json" {
		t.Fatalf("SanitizeFilename() = %q, want %q", got, "redblue_.json")
	}
}

func TestParseThemeAllowsArbitraryPreservedFilename(t *testing.T) {
	b := []byte(`{"name":"Night Run","description":"x","bg":"#000","text":"#fff","gradient_color":"#000","water":"#000","parks":"#000","road_motorway":"#000","road_primary":"#000","road_secondary":"#000","road_tertiary":"#000","road_residential":"#000","road_default":"#000"}`)
	if _, err := parseTheme(b, "source-name-with-&-dashes", true); err != nil {
		t.Fatalf("preserved filename should be accepted: %v", err)
	}
}

func TestValidateBytesRejectsInvalidNameAndColor(t *testing.T) {
	b := []byte(`{"name":"Bad Name","description":"x","bg":"not-color"}`)
	if _, _, err := ValidateBytes(b); err == nil {
		t.Fatal("expected invalid name error")
	}
	b = []byte(`{"name":"valid","description":"x","bg":"not-color"}`)
	if _, _, err := ValidateBytes(b); err == nil {
		t.Fatal("expected missing/invalid color error")
	}
}

func TestResolverPrefersCLIAndListsDuplicates(t *testing.T) {
	base := `{"name":"custom","description":"x","bg":"#000000","text":"#ffffff","gradient_color":"#000000","water":"#000000","parks":"#000000","road_motorway":"#000000","road_primary":"#000000","road_secondary":"#000000","road_tertiary":"#000000","road_residential":"#000000","road_default":"#000000"}`
	cli, current := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(cli, "custom.json"), []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(current, "custom.json"), []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Resolver{CLI: cli, Current: current}
	ref, err := r.Find("custom", "")
	if err != nil || ref.Source != SourceCLI {
		t.Fatalf("Find() = %#v, %v", ref, err)
	}
	all, err := r.ListAll()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, item := range all {
		if item.Name == "custom" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("expected duplicate sources, got %d", count)
	}
}

func TestResolverListsOnlyRequestedSource(t *testing.T) {
	base := `{"name":"custom","description":"x","bg":"#000000","text":"#ffffff","gradient_color":"#000000","water":"#000000","parks":"#000000","road_motorway":"#000000","road_primary":"#000000","road_secondary":"#000000","road_tertiary":"#000000","road_residential":"#000000","road_default":"#000000"}`
	cli, current := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(cli, "cli-only.json"), []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(current, "current-only.json"), []byte(base), 0o644); err != nil {
		t.Fatal(err)
	}

	r := Resolver{CLI: cli, Current: current}
	refs, err := r.ListAt(SourceCLI)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].Name != "cli-only" || refs[0].Source != SourceCLI {
		t.Fatalf("ListAt(cli) = %#v", refs)
	}

	refs, err = r.ListAllAt(SourceCurrent)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || refs[0].Name != "current-only" || refs[0].Source != SourceCurrent {
		t.Fatalf("ListAllAt(current) = %#v", refs)
	}
}

func TestResolverSourceAllMatchesUnfilteredListings(t *testing.T) {
	r := Resolver{}
	all, err := r.ListAllAt(SourceAll)
	if err != nil {
		t.Fatal(err)
	}
	defaultAll, err := r.ListAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(defaultAll) {
		t.Fatalf("ListAllAt(all) returned %d refs, ListAll returned %d", len(all), len(defaultAll))
	}

	unique, err := r.ListAt(SourceAll)
	if err != nil {
		t.Fatal(err)
	}
	defaultUnique, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(unique) != len(defaultUnique) {
		t.Fatalf("ListAt(all) returned %d refs, List returned %d", len(unique), len(defaultUnique))
	}
}
