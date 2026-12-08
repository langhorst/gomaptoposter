package mark

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseCLIOptionalGroups(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want Mark
	}{
		{name: "symbol only", args: []string{"40.7,-74.0", "heart,"}, want: Mark{Lat: 40.7, Lon: -74, Symbol: "heart", Position: DefaultPosition, SymbolSize: DefaultSymbolSize, NameSize: DefaultNameSize}},
		{name: "label options", args: []string{"40.7,-74.0", "Mark Name", "right,#fff,Roboto,16"}, want: Mark{Lat: 40.7, Lon: -74, Symbol: DefaultSymbol, Position: "right", SymbolSize: DefaultSymbolSize, Name: "Mark Name", NameColor: "#fff", NameFont: "Roboto", NameSize: 16}},
		{name: "empty defaults", args: []string{"40.7,-74.0", "heart,", "Mark Name", ",,,16"}, want: Mark{Lat: 40.7, Lon: -74, Symbol: "heart", Position: DefaultPosition, SymbolSize: DefaultSymbolSize, Name: "Mark Name", NameSize: 16}},
		{name: "center", args: []string{"center", "star,", "Center", "top,"}, want: Mark{Center: true, Symbol: "star", Position: "top", SymbolSize: DefaultSymbolSize, Name: "Center", NameSize: DefaultNameSize}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseCLI(tt.args)
			if err != nil {
				t.Fatalf("ParseCLI(%v): %v", tt.args, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseCLI(%v) = %#v, want %#v", tt.args, got, tt.want)
			}
		})
	}
}

func TestParseCLIRejectsAmbiguousOptionalArguments(t *testing.T) {
	for _, args := range [][]string{
		{"40.7,-74.0", "heart", "Mark Name"},
		{"40.7,-74.0", "Mark Name", "top"},
		{"40.7,-74.0", "unknown,"},
		{"40.7,-74.0", "Mark", ",,Roboto,0"},
	} {
		if _, err := ParseCLI(args); err == nil {
			t.Errorf("ParseCLI(%v) expected an error", args)
		}
	}
}

func TestCheckHeadersChecksRequiredColumnsAsAnUnorderedSet(t *testing.T) {
	want := []string{"Name", "Symbol", "Description", "Argument", "Alt Argument", "Group"}
	tests := []struct {
		name string
		got  []string
		need []string
		want bool
	}{
		{name: "same columns with extras", got: []string{"Group", "Name", "Extra", "Argument", "Symbol", "Description", "Alt Argument"}, need: want, want: true},
		{name: "different order", got: []string{"Symbol", "Name", "Description", "Argument", "Alt Argument", "Group"}, need: want, want: true},
		{name: "missing required column", got: []string{"Name", "Symbol", "Description", "Argument", "Group"}, need: want, want: false},
		{name: "duplicate required column", got: []string{"Name", "Symbol", "Description", "Argument", "Alt Argument", "Group", "Name"}, need: want, want: false},
		{name: "duplicate expected column", got: []string{"Name", "Symbol", "Description", "Argument", "Alt Argument", "Group"}, need: []string{"Name", "Symbol", "Description", "Argument", "Alt Argument", "Group", "Name"}, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := checkHeaders(tc.got, tc.need)
			if got != tc.want {
				t.Fatalf("checkHeaders(%v, %v) = %v, want %v", tc.got, want, got, tc.want)
			}
		})
	}
}

func TestLoadCSVAndCenterValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marks.csv")
	contents := "latitude,longitude,symbol,symbol_color,symbol_size,name,position,name_color,name_font,name_size\n" +
		"40.7,-74.0,star,#fff,14,One,left,,,\n" +
		",,,,,center,,,,\n"
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadCSV(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Lat != 40.7 || got[0].SymbolSize != 14 || !got[1].Center {
		t.Fatalf("unexpected CSV marks: %#v", got)
	}

	duplicate := "latitude,longitude,symbol,symbol_color,symbol_size,name,position,name_color,name_font,name_size\n,,,,,center,,,,\n,,,,,center,,,,\n"
	if err := os.WriteFile(path, []byte(duplicate), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCSV(path); err == nil {
		t.Error("duplicate center rows should fail")
	}
}

func TestCombineOrderAndCenterOverride(t *testing.T) {
	cli := []Mark{{Name: "X"}, {Name: "Y"}, {Center: true, Name: "CLI center"}}
	file := []Mark{{Name: "A"}, {Name: "B"}, {Center: true, Name: "CSV center"}}
	got := Combine(cli, file)
	var names []string
	for _, m := range got {
		names = append(names, m.Name)
	}
	want := []string{"B", "A", "CLI center", "Y", "X"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("Combine names = %v, want %v", names, want)
	}
}

func TestEmbeddedSymbolRegistryAndSearch(t *testing.T) {
	r, err := Registry()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.all) < 300 {
		t.Fatalf("embedded symbol count = %d, want >= 300", len(r.all))
	}
	dot, err := Lookup("dot")
	if err != nil {
		t.Fatal(err)
	}
	if dot.Argument != "circle-bullet" || dot.Glyph != "•" {
		t.Fatalf("dot lookup = %#v, want circle-bullet bullet", dot)
	}
	byAlt, err := Lookup("&")
	if err != nil || byAlt.Argument != "ampersand" {
		t.Fatalf("alternate lookup = %#v, %v", byAlt, err)
	}
	items, err := Search(SearchFilters{Search: "arrow"})
	if err != nil || len(items) == 0 {
		t.Fatalf("arrow search = %d items, %v", len(items), err)
	}
	for _, item := range items {
		if !containsFold(item.Name, "arrow") && !containsFold(item.Description, "arrow") && !containsFold(item.Argument, "arrow") && !containsFold(item.AltArgument, "arrow") && !containsFold(stringsJoin(item.Groups), "arrow") {
			t.Errorf("arrow search returned non-matching item %#v", item)
		}
	}
	items, err = Search(SearchFilters{Argument: "heart"})
	if err != nil || len(items) == 0 {
		t.Fatalf("heart argument search returned no items: %v", err)
	}
}

func stringsJoin(values []string) string {
	result := ""
	for i, value := range values {
		if i > 0 {
			result += ","
		}
		result += value
	}
	return result
}
