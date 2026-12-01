package osm

import (
	"encoding/json"
	"testing"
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
		name  string
		query string
		want  string
	}{
		{"water", waterQuery(bbox), `[out:json][timeout:120];(way["natural"~"^(water|bay|strait)$"](1.000000,2.000000,3.000000,4.000000);relation["natural"~"^(water|bay|strait)$"](1.000000,2.000000,3.000000,4.000000);way["waterway"~"^(riverbank|river|stream|canal|ditch|drain)$"](1.000000,2.000000,3.000000,4.000000);relation["waterway"~"^(riverbank|river|stream|canal|ditch|drain)$"](1.000000,2.000000,3.000000,4.000000);way["water"~"^(river|stream|drain|canal|ditch)$"](1.000000,2.000000,3.000000,4.000000);relation["water"~"^(river|stream|drain|canal|ditch)$"](1.000000,2.000000,3.000000,4.000000););out geom;`},
		{"rivers", riverQuery(bbox), `[out:json][timeout:120];(way["waterway"~"^(river|stream|canal|ditch|drain)$"](1.000000,2.000000,3.000000,4.000000);relation["waterway"~"^(river|stream|canal|ditch|drain)$"](1.000000,2.000000,3.000000,4.000000);way["water"~"^(river|stream|drain|canal|ditch)$"](1.000000,2.000000,3.000000,4.000000);relation["water"~"^(river|stream|drain|canal|ditch)$"](1.000000,2.000000,3.000000,4.000000););out geom;`},
		{"parks", parksQuery(bbox), `[out:json][timeout:120];(way["leisure"="park"](1.000000,2.000000,3.000000,4.000000);relation["leisure"="park"](1.000000,2.000000,3.000000,4.000000);way["landuse"~"^(grass|cemetery|village_green|vineyard|orchard|plant_nursery|meadow|nature_reserve|garden|farmland)$"](1.000000,2.000000,3.000000,4.000000);relation["landuse"~"^(grass|cemetery|village_green|vineyard|orchard|plant_nursery|meadow|nature_reserve|garden|farmland)$"](1.000000,2.000000,3.000000,4.000000);way["natural"~"^(fell|grassland|wood|heath|scrub)$"](1.000000,2.000000,3.000000,4.000000);relation["natural"~"^(fell|grassland|wood|heath|scrub)$"](1.000000,2.000000,3.000000,4.000000););out geom;`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.query != tc.want {
				t.Errorf("query = %q\nwant  %q", tc.query, tc.want)
			}
		})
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
