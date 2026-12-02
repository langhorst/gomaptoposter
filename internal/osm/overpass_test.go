package osm

import (
	"encoding/json"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gomaptoposter/internal/cache"
	"gomaptoposter/internal/geo"
)

const roadsFixture = `{"elements":[
  {"type":"way","tags":{"highway":"motorway"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"highway":"construction"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"highway":"residential","area":"yes"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"highway":"footway"},"geometry":[{"lat":0,"lon":0},{"lat":1,"lon":1}]}
]}`

func parseRoadsForTest(raw string) []Road {
	var resp overpassResponse
	_ = json.Unmarshal([]byte(raw), &resp)
	var roads []Road
	for _, e := range resp.Elements {
		if e.Type != "way" || len(e.Geometry) < 2 {
			continue
		}
		hw := e.Tags["highway"]
		if hw == "" || excludedHighways[hw] || e.Tags["area"] == "yes" {
			continue
		}
		roads = append(roads, Road{Highway: hw, Line: toLineString(e.Geometry)})
	}
	return roads
}

func TestRoadFilter(t *testing.T) {
	roads := parseRoadsForTest(roadsFixture)
	if len(roads) != 2 {
		t.Fatalf("expected 2 roads (motorway, footway), got %d", len(roads))
	}
	got := map[string]bool{}
	for _, r := range roads {
		got[r.Highway] = true
	}
	if !got["motorway"] || !got["footway"] {
		t.Errorf("unexpected roads kept: %+v", got)
	}
	if got["construction"] || got["residential"] {
		t.Errorf("excluded roads leaked through: %+v", got)
	}
}

const riversFixture = `{"elements":[
  {"type":"way","tags":{"waterway":"river"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"waterway":"stream"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"waterway":"drain"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"waterway":"canal"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"waterway":"ditch"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"water":"river"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"waterway":"lake"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"highway":"residential"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1}]},
  {"type":"way","tags":{"waterway":"river"},"geometry":[{"lat":0,"lon":0}]},
  {"type":"relation","tags":{"waterway":"river"},"members":[]}
]}`

func TestRiverLines(t *testing.T) {
	var resp overpassResponse
	if err := json.Unmarshal([]byte(riversFixture), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	rivers := riverLinesFrom(&resp)
	if len(rivers) != 6 {
		t.Fatalf("expected six river-like lines, got %d", len(rivers))
	}
	if got := rivers[0]; len(got) != 2 || got[0][0] != 0 || got[0][1] != 0 || got[1][0] != 1 || got[1][1] != 0 {
		t.Errorf("unexpected river geometry: %v", got)
	}
}

type querySelectorExpectation struct {
	element string
	key     string
	values  []string
	paired  bool
}

type queryContract struct {
	name      string
	query     string
	selectors []querySelectorExpectation
}

func featureQueryContracts(bbox string) []queryContract {
	return []queryContract{
		{name: "roads", query: roadsQuery(bbox), selectors: []querySelectorExpectation{{element: "way", key: "highway"}}},
		{name: "rails", query: railsQuery(bbox), selectors: []querySelectorExpectation{{element: "way", key: "railway", values: []string{"disused", "funicular", "light_rail", "miniature", "monorail", "narrow_gauge", "rail", "tram"}}}},
		{name: "water", query: waterQuery(bbox), selectors: []querySelectorExpectation{
			{element: "way", key: "natural", values: []string{"water", "bay", "strait", "sea", "ocean", "harbour"}, paired: true},
			{element: "way", key: "waterway", values: []string{"riverbank", "canal", "river", "stream", "ditch", "drain"}, paired: true},
			{element: "way", key: "water", values: []string{"river", "stream", "drain", "canal", "ditch"}, paired: true},
			{element: "way", key: "place", values: []string{"sea", "ocean", "bay"}, paired: true},
		}},
		{name: "rivers", query: riverQuery(bbox), selectors: []querySelectorExpectation{
			{element: "way", key: "waterway", values: []string{"river", "stream", "canal", "ditch", "drain"}, paired: true},
			{element: "way", key: "water", values: []string{"river", "stream", "drain", "canal", "ditch"}, paired: true},
		}},
		{name: "coastline", query: coastlineQuery(bbox), selectors: []querySelectorExpectation{{element: "way", key: "natural", values: []string{"coastline"}}}},
		{name: "parks", query: parksQuery(bbox), selectors: []querySelectorExpectation{
			{element: "way", key: "leisure", values: []string{"park"}, paired: true},
			{element: "way", key: "landuse", values: []string{"grass", "cemetery", "village_green", "vineyard", "orchard", "plant_nursery", "meadow", "nature_reserve", "garden", "farmland"}, paired: true},
			{element: "way", key: "natural", values: []string{"fell", "grassland", "wood", "heath", "scrub"}, paired: true},
		}},
	}
}

func TestFeatureQueriesContainExpectedSelectors(t *testing.T) {
	for _, contract := range featureQueryContracts("1.000000,2.000000,3.000000,4.000000") {
		t.Run(contract.name, func(t *testing.T) {
			selectors := parseQuerySelectors(t, contract.query)
			for _, expected := range contract.selectors {
				assertSelectorValues(t, selectors, expected.element, expected.key, expected.values)
				if expected.paired {
					assertSelectorValues(t, selectors, "relation", expected.key, expected.values)
				}
			}
		})
	}
}

func TestFeatureQueriesRejectUnexpectedSelectors(t *testing.T) {
	for _, contract := range featureQueryContracts("1.000000,2.000000,3.000000,4.000000") {
		t.Run(contract.name, func(t *testing.T) {
			selectors := parseQuerySelectors(t, contract.query)
			expected := map[string]bool{}
			for _, selector := range contract.selectors {
				expected[selector.element+"|"+selector.key] = true
				if selector.paired {
					expected["relation|"+selector.key] = true
				}
			}
			for key := range selectors {
				if !expected[key] {
					t.Errorf("unexpected query selector %q", key)
				}
			}
		})
	}
}

func TestFetchRoadsUsesCachedResponse(t *testing.T) {
	dir := t.TempDir()
	oldDir := cache.Dir()
	t.Cleanup(func() { cache.SetDir(oldDir) })
	SetCacheDir(dir)
	center := geo.Point{Lat: 1, Lon: 2}
	if err := cache.Set(cacheKey("graph", center, 100), []byte(roadsFixture)); err != nil {
		t.Fatal(err)
	}
	roads, err := FetchRoads(center, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(roads) != 2 {
		t.Fatalf("cached roads = %d, want 2", len(roads))
	}
}

func TestFetchCoastlineUsesCachedResponse(t *testing.T) {
	dir := t.TempDir()
	oldDir := cache.Dir()
	t.Cleanup(func() { cache.SetDir(oldDir) })
	SetCacheDir(dir)
	center := geo.Point{Lat: 1, Lon: 2}
	raw := `{"elements":[{"type":"way","tags":{"natural":"coastline"},"geometry":[{"lat":1,"lon":2},{"lat":1.1,"lon":2.1}]},{"type":"node","tags":{"natural":"coastline"}}]}`
	if err := cache.Set(cacheKey("coastline-v1", center, 100), []byte(raw)); err != nil {
		t.Fatal(err)
	}
	lines, err := FetchCoastline(center, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || len(lines[0]) != 2 {
		t.Fatalf("cached coastline = %+v", lines)
	}
}

func TestSetMirrorAndCacheDir(t *testing.T) {
	oldURL := overpassURL
	t.Cleanup(func() { overpassURL = oldURL })
	if err := SetMirror("europe"); err != nil {
		t.Fatal(err)
	}
	if overpassURL != mirrors["europe"] {
		t.Fatalf("overpass URL = %q, want %q", overpassURL, mirrors["europe"])
	}
	if err := SetMirror("missing"); err == nil {
		t.Fatal("unknown mirror was accepted")
	}
	dir := t.TempDir()
	if got := SetCacheDir(dir); got != dir || cache.Dir() != dir {
		t.Fatalf("cache directory = %q / %q, want %q", got, cache.Dir(), dir)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}

func queryStatements(query string) (map[string]int, []string) {
	counts := map[string]int{}
	for _, raw := range strings.Split(query, ";") {
		raw = strings.TrimSpace(raw)
		if strings.HasPrefix(raw, "(") {
			raw = strings.TrimPrefix(raw, "(")
		}
		statement := strings.Join(strings.Fields(raw), " ")
		if statement == "" {
			continue
		}
		if statement == ")" {
			continue
		}
		counts[statement]++
	}
	statements := make([]string, 0, len(counts))
	for statement := range counts {
		statements = append(statements, statement)
	}
	return counts, statements
}

var selectorPattern = regexp.MustCompile(`^(way|relation)\["([^"]+)"(?:([=~])"([^"]+)")?\]\(([^)]+)\)$`)

func parseQuerySelectors(t *testing.T, query string) map[string]map[string]bool {
	t.Helper()
	counts, statements := queryStatements(query)
	selectors := map[string]map[string]bool{}
	outGeom := false
	for _, statement := range statements {
		if counts[statement] > 1 {
			t.Errorf("query statement repeated %d times: %q", counts[statement], statement)
		}
		if statement == "out geom" {
			outGeom = true
			continue
		}
		if strings.HasPrefix(statement, "[out:") {
			continue
		}
		match := selectorPattern.FindStringSubmatch(statement)
		if match == nil {
			t.Errorf("unrecognized query selector: %q", statement)
			continue
		}
		key := match[1] + "|" + match[2]
		if _, exists := selectors[key]; exists {
			t.Errorf("query selector group repeated: %q", key)
		}
		values := map[string]bool{}
		if match[3] == "=" {
			values[match[4]] = true
		} else if match[3] == "~" {
			value := strings.TrimPrefix(match[4], "^")
			value = strings.TrimSuffix(value, "$")
			value = strings.TrimPrefix(value, "(")
			value = strings.TrimSuffix(value, ")")
			for _, item := range strings.Split(value, "|") {
				values[item] = true
			}
		}
		selectors[key] = values
	}
	if !outGeom {
		t.Error(`query is missing "out geom"`)
	}
	return selectors
}

func assertSelectorValues(t *testing.T, selectors map[string]map[string]bool, element, key string, expected []string) {
	t.Helper()
	actual, ok := selectors[element+"|"+key]
	if !ok {
		t.Errorf("query missing selector %s|%s", element, key)
		return
	}
	want := map[string]bool{}
	for _, value := range expected {
		want[value] = true
	}
	missing := make([]string, 0)
	for value := range want {
		if !actual[value] {
			missing = append(missing, value)
		}
	}
	extra := make([]string, 0)
	for value := range actual {
		if !want[value] {
			extra = append(extra, value)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 {
		t.Errorf("selector %s|%s is missing values: %s", element, key, strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		t.Errorf("selector %s|%s has extra values: %s", element, key, strings.Join(extra, ", "))
	}
}

// A multipolygon relation: one outer square built from two open ways, plus an
// inner square hole built from one closed way.
const relFixture = `{"elements":[
  {"type":"relation","tags":{"natural":"water","type":"multipolygon"},"members":[
    {"type":"way","role":"outer","geometry":[{"lat":0,"lon":0},{"lat":0,"lon":10},{"lat":10,"lon":10}]},
    {"type":"way","role":"outer","geometry":[{"lat":10,"lon":10},{"lat":10,"lon":0},{"lat":0,"lon":0}]},
    {"type":"way","role":"inner","geometry":[{"lat":3,"lon":3},{"lat":3,"lon":7},{"lat":7,"lon":7},{"lat":7,"lon":3},{"lat":3,"lon":3}]}
  ]}
]}`

func TestPolygonAssembly(t *testing.T) {
	var resp overpassResponse
	if err := json.Unmarshal([]byte(relFixture), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	polys := polygonsFrom(&resp)
	if len(polys) != 1 {
		t.Fatalf("expected 1 polygon, got %d", len(polys))
	}
	if len(polys[0]) != 2 {
		t.Fatalf("expected outer ring + 1 hole, got %d rings", len(polys[0]))
	}
	outer := polys[0][0]
	if !isClosed(outer) {
		t.Errorf("outer ring not closed: %v", outer)
	}
}

const closedWayFixture = `{"elements":[
  {"type":"way","tags":{"leisure":"park"},"geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1},{"lat":1,"lon":1},{"lat":1,"lon":0},{"lat":0,"lon":0}]}
]}`

func TestClosedWayPolygon(t *testing.T) {
	var resp overpassResponse
	if err := json.Unmarshal([]byte(closedWayFixture), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	polys := polygonsFrom(&resp)
	if len(polys) != 1 || len(polys[0]) != 1 {
		t.Fatalf("expected one single-ring polygon, got %+v", polys)
	}
}

func TestOpenWayIsExcludedFromPolygons(t *testing.T) {
	var resp overpassResponse
	if err := json.Unmarshal([]byte(`{"elements":[{"type":"way","geometry":[{"lat":0,"lon":0},{"lat":0,"lon":1},{"lat":1,"lon":1}]}]}`), &resp); err != nil {
		t.Fatal(err)
	}
	if polys := polygonsFrom(&resp); len(polys) != 0 {
		t.Fatalf("open way produced polygons: %+v", polys)
	}
}
