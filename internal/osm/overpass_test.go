package osm

import (
	"encoding/json"
	"os"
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

func TestFeatureQueries(t *testing.T) {
	bbox := "1.000000,2.000000,3.000000,4.000000"
	tests := []struct {
		name      string
		query     string
		required  []string
		forbidden []string
	}{
		{"roads", roadsQuery(bbox), []string{`way["highway"](` + bbox + `)`, "out geom"}, []string{`relation["highway"](` + bbox + `)`, `node["highway"](` + bbox + `)`}},
		{"rails", railsQuery(bbox), []string{`way["railway"~"^(disused|funicular|light_rail|miniature|monorail|narrow_gauge|rail|tram)$"](` + bbox + `)`, "out geom"}, []string{`relation["railway"](` + bbox + `)`, `node["railway"](` + bbox + `)`}},
		{"water", waterQuery(bbox), []string{`way["natural"~"^(water|bay|strait|sea|ocean|harbour)$"](` + bbox + `)`, `relation["natural"~"^(water|bay|strait|sea|ocean|harbour)$"](` + bbox + `)`, `way["place"~"^(sea|ocean|bay)$"](` + bbox + `)`, "out geom"}, []string{`node["natural"~"^(water|bay|strait|sea|ocean|harbour)$"](` + bbox + `)`, `node["place"~"^(sea|ocean|bay)$"](` + bbox + `)`}},
		{"rivers", riverQuery(bbox), []string{`way["waterway"~"^(river|stream|canal|ditch|drain)$"](` + bbox + `)`, `relation["waterway"~"^(river|stream|canal|ditch|drain)$"](` + bbox + `)`, "out geom"}, []string{`node["waterway"~"^(river|stream|canal|ditch|drain)$"](` + bbox + `)`}},
		{"coastline", coastlineQuery(bbox), []string{`way["natural"="coastline"](` + bbox + `)`, "out geom"}, []string{`relation["natural"="coastline"](` + bbox + `)`, `node["natural"="coastline"](` + bbox + `)`}},
		{"parks", parksQuery(bbox), []string{`way["leisure"="park"](` + bbox + `)`, `relation["leisure"="park"](` + bbox + `)`, `way["natural"~"^(fell|grassland|wood|heath|scrub)$"](` + bbox + `)`, "out geom"}, []string{`node["leisure"="park"](` + bbox + `)`}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertQueryContract(t, tc.query, tc.required, tc.forbidden)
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
		statement := strings.Trim(strings.Join(strings.Fields(raw), " "), "()")
		if statement == "" {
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

func assertQueryContract(t *testing.T, query string, required, forbidden []string) {
	t.Helper()
	counts, statements := queryStatements(query)
	set := map[string]bool{}
	for _, statement := range statements {
		set[statement] = true
		if counts[statement] > 1 {
			t.Errorf("query statement repeated %d times: %q", counts[statement], statement)
		}
	}
	for _, want := range required {
		want = strings.Trim(strings.Join(strings.Fields(want), " "), "()")
		if !set[want] {
			t.Errorf("query missing required statement %q; got %v", want, statements)
		}
	}
	for _, unwanted := range forbidden {
		unwanted = strings.Trim(strings.Join(strings.Fields(unwanted), " "), "()")
		if set[unwanted] {
			t.Errorf("query contains forbidden statement %q", unwanted)
		}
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
