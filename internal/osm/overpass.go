// Package osm fetches roads, water, and parks from the OpenStreetMap Overpass
// API, replacing OSMnx's graph_from_point / features_from_point. Road ways are
// returned as polylines tagged by highway type; water/parks are returned as
// assembled polygons (closed ways and multipolygon relations), and single-line
// rivers are returned as line strings.
package osm

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/paulmach/orb"

	"gomaptoposter/internal/cache"
	"gomaptoposter/internal/geo"
)

var overpassURL = "https://overpass-api.de/api/interpreter"

const (
	httpTimeout = 180 * time.Second
)

// add known free mirrors that don't require API key
// from: https://wiki.openstreetmap.org/wiki/Overpass_API
var mirrors = map[string]string{
	"default": "https://overpass-api.de/api/interpreter",
	"fossgis": "https://overpass-api.de/api/interpreter",
	// Private.coffeee https://overpass.private.coffee/
	"coffee": "https://overpass.private.coffee/api/interpreter",
	// VK Maps https://maps.mail.ru/osm/tools/overpass/
	"mail_ru": "https://maps.mail.ru/osm/tools/overpass/api/interpreter",
	"vk_maps": "https://maps.mail.ru/osm/tools/overpass/api/interpreter",
	// https://ovp.dresel.systems/
	// data is segmented by continent, so need to specify correct one base on location
	"europe":          "https://ovp.dresel.systems/api/interpreter",
	"north_america":   "https://ovp.dresel.systems/api-na/interpreter",
	"central_america": "https://ovp.dresel.systems/api-ca/interpreter",
	"south_america":   "https://ovp.dresel.systems/api-sa/interpreter",
	"asia":            "https://ovp.dresel.systems/api-as/interpreter",
	"africa":          "https://ovp.dresel.systems/api-af/interpreter",
	"oceania":         "https://ovp.dresel.systems/api-oc/interpreter",
}

// excludedHighways mirrors the values OSMnx's network_type="all" filter drops.
var excludedHighways = map[string]bool{
	"abandoned":    true,
	"construction": true,
	"no":           true,
	"planned":      true,
	"platform":     true,
	"proposed":     true,
	"raceway":      true,
	"razed":        true,
}

// excludedRailways
var excludedRailways = map[string]bool{}

// Road is a single street polyline with its OSM highway classification.
type Road struct {
	Highway string
	Line    orb.LineString // points are (lon, lat)
}

// Rail is a single street polyline with its OSM highway classification.
type Rail struct {
	Railway string
	Line    orb.LineString // points are (lon, lat)
}

// --- Overpass JSON model (out geom) ---

type llPoint struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type member struct {
	Type     string    `json:"type"`
	Role     string    `json:"role"`
	Geometry []llPoint `json:"geometry"`
}

type element struct {
	Type     string            `json:"type"`
	Tags     map[string]string `json:"tags"`
	Geometry []llPoint         `json:"geometry"`
	Members  []member          `json:"members"`
}

type overpassResponse struct {
	Elements []element `json:"elements"`
}

func SetMirror(mirror string) error {
	if url, ok := mirrors[mirror]; ok {
		fmt.Printf("Setting mirror: %s: %s\n", mirror, url)
		overpassURL = url
		return nil

	} else {
		return fmt.Errorf("unknown mirror specified")
	}
}

// fetch runs an Overpass query, caching the raw JSON under key.
func fetch(key, query string) (*overpassResponse, error) {
	var raw []byte
	if b, ok := cache.Get(key); ok {
		raw = b
	} else {
		resp, err := postOverpass(query)
		if err != nil {
			return nil, err
		}
		raw = resp
		_ = cache.Set(key, raw)
		// Rate limit between live requests.
		time.Sleep(500 * time.Millisecond)
	}
	var out overpassResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("parsing overpass response: %w", err)
	}
	return &out, nil
}

// maxOverpassAttempts bounds retries on transient throttling/gateway errors.
const maxOverpassAttempts = 4

func postOverpass(query string) ([]byte, error) {
	client := &http.Client{Timeout: httpTimeout}
	var lastErr error

	for attempt := 1; attempt <= maxOverpassAttempts; attempt++ {
		form := url.Values{"data": {query}}
		req, err := http.NewRequest(http.MethodPost, overpassURL, strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("User-Agent", "gomaptoposter/1.0 (https://github.com/maptoposter)")
		req.Header.Set("Accept", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("overpass request failed: %w", err)
		} else {
			body, rerr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if rerr != nil {
				lastErr = rerr
			} else if resp.StatusCode == http.StatusOK {
				return body, nil
			} else {
				lastErr = fmt.Errorf("overpass HTTP %d: %s", resp.StatusCode, truncate(string(body), 200))
				// Only retry transient throttling / gateway statuses.
				if resp.StatusCode != http.StatusTooManyRequests &&
					resp.StatusCode != http.StatusGatewayTimeout &&
					resp.StatusCode != http.StatusBadGateway &&
					resp.StatusCode != http.StatusServiceUnavailable {
					return nil, lastErr
				}
			}
		}

		if attempt < maxOverpassAttempts {
			backoff := time.Duration(attempt*attempt*2) * time.Second
			fmt.Printf("  ⚠ Overpass busy (attempt %d/%d), retrying in %s...\n", attempt, maxOverpassAttempts, backoff)
			time.Sleep(backoff)
		}
	}
	return nil, lastErr
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func bboxStr(b geo.BBox) string {
	return fmt.Sprintf("%f,%f,%f,%f", b.South, b.West, b.North, b.East)
}

func SetCacheDir(dir string) string {
	fmt.Printf("Setting cache: %s\n", dir)
	return cache.SetDir(dir)
}

func cacheKey(name string, c geo.Point, dist float64) string {
	return fmt.Sprintf("%s_%.5f_%.5f_%.0f", name, c.Lat, c.Lon, dist)
}

func roadsQuery(bbox string) string {
	return fmt.Sprintf("[out:json][timeout:120];way[\"highway\"](%s);"+
		"out geom;", bbox)
}

func railsQuery(bbox string) string {
	return fmt.Sprintf("[out:json][timeout:120];"+
		"way[\"railway\"~\"^(disused|funicular|light_rail|miniature|monorail|narrow_gauge|rail|tram)$\"](%s);"+
		"out geom;", bbox)
}

func waterQuery(bbox string) string {
	return fmt.Sprintf("[out:json][timeout:120];("+
		"way[\"natural\"~\"^(water|bay|strait|sea|ocean|harbour)$\"](%[1]s);"+
		"relation[\"natural\"~\"^(water|bay|strait|sea|ocean|harbour)$\"](%[1]s);"+
		"way[\"waterway\"~\"^(riverbank|canal|river|stream|ditch|drain)$\"](%[1]s);"+
		"relation[\"waterway\"~\"^(riverbank|canal|river|stream|ditch|drain)$\"](%[1]s);"+
		"way[\"water\"~\"^(river|stream|drain|canal|ditch)$\"](%[1]s);"+
		"relation[\"water\"~\"^(river|stream|drain|canal|ditch)$\"](%[1]s);"+
		"way[\"place\"~\"^(sea|ocean|bay)$\"](%[1]s);"+
		"relation[\"place\"~\"^(sea|ocean|bay)$\"](%[1]s);"+
		");out geom;", bbox)
}

func riverQuery(bbox string) string {
	return fmt.Sprintf("[out:json][timeout:120];("+
		"way[\"waterway\"~\"^(river|stream|canal|ditch|drain)$\"](%[1]s);"+
		"relation[\"waterway\"~\"^(river|stream|canal|ditch|drain)$\"](%[1]s);"+
		"way[\"water\"~\"^(river|stream|drain|canal|ditch)$\"](%[1]s);"+
		"relation[\"water\"~\"^(river|stream|drain|canal|ditch)$\"](%[1]s);"+
		");out geom;", bbox)
}

func coastlineQuery(bbox string) string {
	return fmt.Sprintf("[out:json][timeout:120];way[\"natural\"=\"coastline\"](%s);"+
		"out geom;", bbox)
}

func parksQuery(bbox string) string {
	return fmt.Sprintf("[out:json][timeout:120];("+
		"way[\"leisure\"=\"park\"](%[1]s);"+
		"relation[\"leisure\"=\"park\"](%[1]s);"+
		"way[\"landuse\"~\"^(grass|cemetery|village_green|vineyard|orchard|plant_nursery|meadow|nature_reserve|garden|farmland)$\"](%[1]s);"+
		"relation[\"landuse\"~\"^(grass|cemetery|village_green|vineyard|orchard|plant_nursery|meadow|nature_reserve|garden|farmland)$\"](%[1]s);"+
		"way[\"natural\"~\"^(fell|grassland|wood|heath|scrub)$\"](%[1]s);"+
		"relation[\"natural\"~\"^(fell|grassland|wood|heath|scrub)$\"](%[1]s);"+
		");out geom;", bbox)
}

// FetchRoads returns road polylines within distMeters of center, excluding the
// non-drawable highway types that OSMnx's network_type="all" filter omits.
func FetchRoads(center geo.Point, distMeters float64) ([]Road, error) {
	bbox := bboxStr(geo.BBoxDegrees(center, distMeters))
	query := roadsQuery(bbox)

	resp, err := fetch(cacheKey("graph", center, distMeters), query)
	if err != nil {
		return nil, err
	}

	var roads []Road
	for _, e := range resp.Elements {
		if e.Type != "way" || len(e.Geometry) < 2 {
			continue
		}
		hw := e.Tags["highway"]
		if hw == "" || excludedHighways[hw] {
			continue
		}
		if e.Tags["area"] == "yes" {
			continue
		}
		roads = append(roads, Road{Highway: hw, Line: toLineString(e.Geometry)})
	}
	return roads, nil
}

// FetchRails returns rails polylines within distMeters of center, excluding
// nothing at the moment, but has ability to exclude them
func FetchRails(center geo.Point, distMeters float64) ([]Rail, error) {
	bbox := bboxStr(geo.BBoxDegrees(center, distMeters))
	query := railsQuery(bbox)

	resp, err := fetch(cacheKey("rails-v1", center, distMeters), query)
	if err != nil {
		return nil, err
	}

	var rails []Rail
	for _, e := range resp.Elements {
		if e.Type != "way" || len(e.Geometry) < 2 {
			continue
		}
		rw := e.Tags["railway"]
		if rw == "" || excludedRailways[rw] {
			continue
		}
		if e.Tags["area"] == "yes" {
			continue
		}
		rails = append(rails, Rail{Railway: rw, Line: toLineString(e.Geometry)})
	}
	return rails, nil
}

// FetchWater returns explicitly mapped water polygons (natural water/bay/strait,
// sea/ocean, and riverbank).
func FetchWater(center geo.Point, distMeters float64) ([]orb.Polygon, error) {
	bbox := bboxStr(geo.BBoxDegrees(center, distMeters))
	query := waterQuery(bbox)
	resp, err := fetch(cacheKey("water-v2", center, distMeters), query)
	if err != nil {
		return nil, err
	}
	return polygonsFrom(resp), nil
}

// FetchRivers returns rivers mapped as single-line waterway ways.
func FetchRivers(center geo.Point, distMeters float64) ([]orb.LineString, error) {
	bbox := bboxStr(geo.BBoxDegrees(center, distMeters))
	query := riverQuery(bbox)
	resp, err := fetch(cacheKey("rivers-v1", center, distMeters), query)
	if err != nil {
		return nil, err
	}
	return riverLinesFrom(resp), nil
}

// FetchCoastline returns coastline ways within distMeters of center. Coastline
// ways are converted into viewport water polygons separately because they are
// open boundary lines rather than water polygons themselves.
func FetchCoastline(center geo.Point, distMeters float64) ([]orb.LineString, error) {
	bbox := bboxStr(geo.BBoxDegrees(center, distMeters))
	query := coastlineQuery(bbox)
	resp, err := fetch(cacheKey("coastline-v1", center, distMeters), query)
	if err != nil {
		return nil, err
	}

	lines := make([]orb.LineString, 0, len(resp.Elements))
	for _, e := range resp.Elements {
		if e.Type != "way" || len(e.Geometry) < 2 {
			continue
		}
		lines = append(lines, toLineString(e.Geometry))
	}
	return lines, nil
}

// FetchParks returns park/green-space polygons (leisure park, landuse grass).
func FetchParks(center geo.Point, distMeters float64) ([]orb.Polygon, error) {
	bbox := bboxStr(geo.BBoxDegrees(center, distMeters))
	query := parksQuery(bbox)
	resp, err := fetch(cacheKey("parks-v2", center, distMeters), query)
	if err != nil {
		return nil, err
	}
	return polygonsFrom(resp), nil
}

func toLineString(pts []llPoint) orb.LineString {
	ls := make(orb.LineString, len(pts))
	for i, p := range pts {
		ls[i] = orb.Point{p.Lon, p.Lat}
	}
	return ls
}

func riverLinesFrom(resp *overpassResponse) []orb.LineString {
	var rivers []orb.LineString
	for _, e := range resp.Elements {
		if e.Type != "way" || len(e.Geometry) < 2 {
			continue
		}
		if !isRiverFeature(e.Tags) {
			continue
		}
		rivers = append(rivers, toLineString(e.Geometry))
	}
	return rivers
}

var riverFeatureValues = map[string]bool{
	"river": true, "stream": true, "drain": true, "canal": true, "ditch": true,
}

func isRiverFeature(tags map[string]string) bool {
	return riverFeatureValues[tags["waterway"]] || riverFeatureValues[tags["water"]]
}

// polygonsFrom converts Overpass elements to polygons: closed ways become
// single-ring polygons; multipolygon relations have their member ways stitched
// into outer/inner rings (inner rings attached as holes to the containing
// outer). Mirrors the Polygon/MultiPolygon filtering in the Python renderer.
func polygonsFrom(resp *overpassResponse) []orb.Polygon {
	var polys []orb.Polygon
	for _, e := range resp.Elements {
		switch e.Type {
		case "way":
			ring := orb.Ring(toLineString(e.Geometry))
			if isClosed(ring) {
				polys = append(polys, orb.Polygon{ring})
			}
		case "relation":
			polys = append(polys, assembleRelation(e)...)
		}
	}
	return polys
}

func assembleRelation(e element) []orb.Polygon {
	var outerWays, innerWays [][]orb.Point
	for _, m := range e.Members {
		if m.Type != "way" || len(m.Geometry) < 2 {
			continue
		}
		pts := make([]orb.Point, len(m.Geometry))
		for i, p := range m.Geometry {
			pts[i] = orb.Point{p.Lon, p.Lat}
		}
		if m.Role == "inner" {
			innerWays = append(innerWays, pts)
		} else { // "outer" or empty role
			outerWays = append(outerWays, pts)
		}
	}

	outerRings := stitchRings(outerWays)
	innerRings := stitchRings(innerWays)

	polys := make([]orb.Polygon, 0, len(outerRings))
	for _, r := range outerRings {
		polys = append(polys, orb.Polygon{r})
	}
	// Attach each inner ring as a hole to the first outer polygon containing it.
	for _, inner := range innerRings {
		if len(inner) == 0 {
			continue
		}
		probe := inner[0]
		for i := range polys {
			if pointInRing(probe, polys[i][0]) {
				polys[i] = append(polys[i], inner)
				break
			}
		}
	}
	return polys
}

// stitchRings joins polyline fragments that share endpoints into closed rings.
// Overpass returns identical coordinates at shared nodes, so exact-match
// stitching is reliable.
func stitchRings(ways [][]orb.Point) []orb.Ring {
	segments := make([][]orb.Point, len(ways))
	copy(segments, ways)

	var rings []orb.Ring
	for len(segments) > 0 {
		cur := segments[0]
		segments = segments[1:]

		for !ringClosed(cur) {
			joined := false
			for i, seg := range segments {
				if samePoint(cur[len(cur)-1], seg[0]) {
					cur = append(cur, seg[1:]...)
				} else if samePoint(cur[len(cur)-1], seg[len(seg)-1]) {
					cur = append(cur, reversed(seg)[1:]...)
				} else if samePoint(cur[0], seg[len(seg)-1]) {
					cur = append(seg[:len(seg)-1], cur...)
				} else if samePoint(cur[0], seg[0]) {
					cur = append(reversed(seg)[:len(seg)-1], cur...)
				} else {
					continue
				}
				segments = append(segments[:i], segments[i+1:]...)
				joined = true
				break
			}
			if !joined {
				break
			}
		}
		if ringClosed(cur) {
			rings = append(rings, orb.Ring(cur))
		}
	}
	return rings
}

func reversed(pts []orb.Point) []orb.Point {
	out := make([]orb.Point, len(pts))
	for i, p := range pts {
		out[len(pts)-1-i] = p
	}
	return out
}

func samePoint(a, b orb.Point) bool {
	return a[0] == b[0] && a[1] == b[1]
}

func ringClosed(pts []orb.Point) bool {
	return len(pts) >= 4 && samePoint(pts[0], pts[len(pts)-1])
}

func isClosed(r orb.Ring) bool {
	return ringClosed([]orb.Point(r))
}

// pointInRing reports whether p is inside ring r using ray casting.
func pointInRing(p orb.Point, r orb.Ring) bool {
	inside := false
	n := len(r)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		xi, yi := r[i][0], r[i][1]
		xj, yj := r[j][0], r[j][1]
		if (yi > p[1]) != (yj > p[1]) &&
			p[0] < (xj-xi)*(p[1]-yi)/(yj-yi)+xi {
			inside = !inside
		}
	}
	return inside
}
