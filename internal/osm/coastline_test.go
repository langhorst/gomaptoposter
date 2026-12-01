package osm

import (
	"strings"
	"testing"

	"github.com/paulmach/orb"

	"gomaptoposter/internal/geo"
)

func TestCoastlineQuery(t *testing.T) {
	query := coastlineQuery("1,2,3,4")
	if !strings.Contains(query, `way["natural"="coastline"]`) {
		t.Fatalf("coastline query = %q", query)
	}
	if !strings.Contains(query, "out geom") {
		t.Fatalf("coastline query does not request geometry: %q", query)
	}
}

func TestCoastalWaterFromOpenCoastline(t *testing.T) {
	// Coastline direction is west to east, so land is north and water is south.
	coast := []orb.LineString{{{-2, 0}, {2, 0}}}
	polys := CoastalWater(geo.Point{}, 1, 1, coast)
	if len(polys) != 1 {
		t.Fatalf("expected one coastal polygon, got %d", len(polys))
	}
	if !pointInRing(orb.Point{0, -0.5 / 111320}, polys[0][0]) {
		t.Fatal("water-side region was not generated")
	}
	if pointInRing(orb.Point{0, 0.5 / 111320}, polys[0][0]) {
		t.Fatal("land-side region was incorrectly generated as water")
	}
}

func TestCoastalWaterRespectsReversedCoastlineDirection(t *testing.T) {
	// Reversing the way puts land south and water north.
	coast := []orb.LineString{{{2, 0}, {-2, 0}}}
	polys := CoastalWater(geo.Point{}, 1, 1, coast)
	if len(polys) != 1 {
		t.Fatalf("expected one coastal polygon, got %d", len(polys))
	}
	if !pointInRing(orb.Point{0, 0.5 / 111320}, polys[0][0]) || pointInRing(orb.Point{0, -0.5 / 111320}, polys[0][0]) {
		t.Fatal("reversed coastline did not select the opposite water side")
	}
}

func TestCoastalWaterStitchesFragments(t *testing.T) {
	coast := []orb.LineString{{{-2, 0}, {0, 0}}, {{0, 0}, {2, 0}}}
	polys := CoastalWater(geo.Point{}, 1, 1, coast)
	if len(polys) != 1 || !pointInRing(orb.Point{0, -0.5 / 111320}, polys[0][0]) {
		t.Fatalf("stitched coastline did not produce expected water: %+v", polys)
	}
}

func TestCoastalWaterKeepsIslandAsHole(t *testing.T) {
	// Counter-clockwise island boundary has land on its left/interior side.
	island := orb.LineString{{-0.25, -0.25}, {0.25, -0.25}, {0.25, 0.25}, {-0.25, 0.25}, {-0.25, -0.25}}
	polys := CoastalWater(geo.Point{}, 100000, 100000, []orb.LineString{island})
	if len(polys) != 1 {
		t.Fatalf("expected one water polygon around island, got %d", len(polys))
	}
	if len(polys[0]) != 2 {
		t.Fatalf("expected island land ring to be attached as a hole, got %d rings", len(polys[0]))
	}
	if !pointInRing(orb.Point{0.8, 0.8}, polys[0][0]) {
		t.Fatal("water outside island was not generated")
	}
	if !pointInRing(orb.Point{0, 0}, polys[0][1]) {
		t.Fatal("island hole does not cover the island")
	}
}

func TestPlaceBayPointDoesNotBecomePolygon(t *testing.T) {
	var resp overpassResponse
	resp.Elements = []element{{Type: "node", Tags: map[string]string{"name": "Buzzards Bay", "place": "bay"}}}
	if polys := polygonsFrom(&resp); len(polys) != 0 {
		t.Fatalf("point-only bay produced polygons: %+v", polys)
	}
}
