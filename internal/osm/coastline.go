package osm

import (
	"math"
	"sort"

	"github.com/paulmach/orb"

	"gomaptoposter/internal/geo"
)

const coastlineSnapMeters = 1e-6

type coastPointKey struct {
	x int64
	y int64
}

type coastNode struct {
	point orb.Point
	edges []int
}

type coastEdge struct {
	a int
	b int
}

type coastSegment struct {
	a orb.Point
	b orb.Point
}

type coastDirectedEdge struct {
	edge int
	from int
	to   int
}

// CoastalWater converts OSM coastline lines into water polygons inside the
// requested crop. It follows the OSM convention that land is on the left and
// water is on the right of a directed coastline way.
func CoastalWater(center geo.Point, halfX, halfY float64, coastlines []orb.LineString) []orb.Polygon {
	if halfX <= 0 || halfY <= 0 || len(coastlines) == 0 {
		return nil
	}

	projector := geo.NewProjector(center)
	minX, maxX := -halfX, halfX
	minY, maxY := -halfY, halfY

	var nodes []coastNode
	nodeIDs := make(map[coastPointKey]int)
	edges := make([]coastEdge, 0)
	edgeSet := make(map[[2]int]bool)
	coastSegments := make([]coastSegment, 0)

	pointID := func(p orb.Point) int {
		key := coastPointKey{
			x: int64(math.Round(p[0] / coastlineSnapMeters)),
			y: int64(math.Round(p[1] / coastlineSnapMeters)),
		}
		if id, ok := nodeIDs[key]; ok {
			return id
		}
		id := len(nodes)
		nodeIDs[key] = id
		nodes = append(nodes, coastNode{point: p})
		return id
	}

	addEdge := func(a, b orb.Point) {
		if distanceSquared(a, b) <= coastlineSnapMeters*coastlineSnapMeters {
			return
		}
		ai, bi := pointID(a), pointID(b)
		if ai == bi {
			return
		}
		key := [2]int{ai, bi}
		if key[0] > key[1] {
			key[0], key[1] = key[1], key[0]
		}
		if edgeSet[key] {
			return
		}
		edgeSet[key] = true
		edges = append(edges, coastEdge{a: ai, b: bi})
		edgeID := len(edges) - 1
		nodes[ai].edges = append(nodes[ai].edges, edgeID)
		nodes[bi].edges = append(nodes[bi].edges, edgeID)
	}

	for _, line := range coastlines {
		for i := 1; i < len(line); i++ {
			a := projectPoint(projector, line[i-1])
			b := projectPoint(projector, line[i])
			if clippedA, clippedB, ok := clipSegment(a, b, minX, minY, maxX, maxY); ok {
				addEdge(clippedA, clippedB)
				coastSegments = append(coastSegments, coastSegment{a: clippedA, b: clippedB})
			}
		}
	}

	// The viewport boundary closes coastline paths so polygonization produces
	// regions for bays/oceans that continue beyond the requested crop. Split
	// each boundary side at coastline intersections; otherwise an endpoint on a
	// side would be a distinct graph node from the unsplit corner-to-corner edge.
	boundaryPoints := func(side int) []orb.Point {
		points := make([]orb.Point, 0, len(coastSegments)+2)
		for _, segment := range coastSegments {
			for _, point := range []orb.Point{segment.a, segment.b} {
				if onBoundarySide(point, side, minX, minY, maxX, maxY) {
					points = append(points, point)
				}
			}
		}
		switch side {
		case 0: // bottom, west to east
			points = append(points, orb.Point{minX, minY}, orb.Point{maxX, minY})
			sort.Slice(points, func(i, j int) bool { return points[i][0] < points[j][0] })
		case 1: // right, south to north
			points = append(points, orb.Point{maxX, minY}, orb.Point{maxX, maxY})
			sort.Slice(points, func(i, j int) bool { return points[i][1] < points[j][1] })
		case 2: // top, east to west
			points = append(points, orb.Point{maxX, maxY}, orb.Point{minX, maxY})
			sort.Slice(points, func(i, j int) bool { return points[i][0] > points[j][0] })
		case 3: // left, north to south
			points = append(points, orb.Point{minX, maxY}, orb.Point{minX, minY})
			sort.Slice(points, func(i, j int) bool { return points[i][1] > points[j][1] })
		}
		return dedupePoints(points)
	}
	for side := 0; side < 4; side++ {
		points := boundaryPoints(side)
		for i := 1; i < len(points); i++ {
			addEdge(points[i-1], points[i])
		}
	}
	if len(edges) == 4 && len(coastSegments) == 0 {
		return nil
	}

	faces := polygonizeCoastline(nodes, edges)
	waterRings := make([]orb.Ring, 0, len(faces))
	landRings := make([]orb.Ring, 0, len(faces))
	for _, face := range faces {
		if len(face) < 4 || signedArea(face) <= coastlineSnapMeters {
			continue
		}
		ring := orb.Ring(face)
		if isCoastLand(face, coastSegments) {
			landRings = append(landRings, ring)
		} else {
			waterRings = append(waterRings, ring)
		}
	}
	water := make([]orb.Polygon, 0, len(waterRings))
	for _, ring := range waterRings {
		water = append(water, orb.Polygon{ring})
	}
	// A closed island is a disconnected land face inside a water face. Attach
	// those land rings as holes to the containing water polygon, matching the
	// polygonize behavior used by the Python implementation.
	for _, land := range landRings {
		if len(land) == 0 {
			continue
		}
		probe := faceProbe(land)
		best := -1
		bestArea := math.Inf(1)
		for i := range water {
			if pointInRing(probe, water[i][0]) {
				area := math.Abs(signedArea(water[i][0]))
				if area < bestArea {
					best, bestArea = i, area
				}
			}
		}
		if best >= 0 {
			water[best] = append(water[best], land)
		}
	}
	for i := range water {
		for j := range water[i] {
			water[i][j] = unprojectRing(projector, water[i][j])
		}
	}
	return water
}

func unprojectRing(projector geo.Projector, ring orb.Ring) orb.Ring {
	out := make(orb.Ring, len(ring))
	for i, point := range ring {
		lat, lon := projector.Unproject(point[0], point[1])
		out[i] = orb.Point{lon, lat}
	}
	return out
}

func onBoundarySide(point orb.Point, side int, minX, minY, maxX, maxY float64) bool {
	switch side {
	case 0:
		return math.Abs(point[1]-minY) <= coastlineSnapMeters
	case 1:
		return math.Abs(point[0]-maxX) <= coastlineSnapMeters
	case 2:
		return math.Abs(point[1]-maxY) <= coastlineSnapMeters
	case 3:
		return math.Abs(point[0]-minX) <= coastlineSnapMeters
	default:
		return false
	}
}

func dedupePoints(points []orb.Point) []orb.Point {
	if len(points) < 2 {
		return points
	}
	result := points[:1]
	for _, point := range points[1:] {
		if distanceSquared(point, result[len(result)-1]) > coastlineSnapMeters*coastlineSnapMeters {
			result = append(result, point)
		}
	}
	return result
}

func projectPoint(p geo.Projector, point orb.Point) orb.Point {
	x, y := p.Project(point[1], point[0])
	return orb.Point{x, y}
}

func distanceSquared(a, b orb.Point) float64 {
	dx, dy := a[0]-b[0], a[1]-b[1]
	return dx*dx + dy*dy
}

// clipSegment clips a segment against an axis-aligned rectangle using the
// Liang-Barsky algorithm while preserving its direction.
func clipSegment(a, b orb.Point, minX, minY, maxX, maxY float64) (orb.Point, orb.Point, bool) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	u0, u1 := 0.0, 1.0
	for _, edge := range [][2]float64{
		{-dx, a[0] - minX},
		{dx, maxX - a[0]},
		{-dy, a[1] - minY},
		{dy, maxY - a[1]},
	} {
		p, q := edge[0], edge[1]
		if math.Abs(p) < coastlineSnapMeters {
			if q < 0 {
				return orb.Point{}, orb.Point{}, false
			}
			continue
		}
		r := q / p
		if p < 0 {
			if r > u1 {
				return orb.Point{}, orb.Point{}, false
			}
			if r > u0 {
				u0 = r
			}
		} else {
			if r < u0 {
				return orb.Point{}, orb.Point{}, false
			}
			if r < u1 {
				u1 = r
			}
		}
	}
	return orb.Point{a[0] + u0*dx, a[1] + u0*dy}, orb.Point{a[0] + u1*dx, a[1] + u1*dy}, true
}

// polygonizeCoastline walks the bounded faces of the planar line graph. Each
// returned face has counter-clockwise winding and is bounded by coastline or
// viewport edges.
func polygonizeCoastline(nodes []coastNode, edges []coastEdge) [][]orb.Point {
	adjacency := make([][]coastDirectedEdge, len(nodes))
	for i, edge := range edges {
		adjacency[edge.a] = append(adjacency[edge.a], coastDirectedEdge{i, edge.a, edge.b})
		adjacency[edge.b] = append(adjacency[edge.b], coastDirectedEdge{i, edge.b, edge.a})
	}
	for i := range adjacency {
		sort.Slice(adjacency[i], func(a, b int) bool {
			pa := nodes[adjacency[i][a].to].point
			pb := nodes[adjacency[i][b].to].point
			origin := nodes[i].point
			return math.Atan2(pa[1]-origin[1], pa[0]-origin[0]) < math.Atan2(pb[1]-origin[1], pb[0]-origin[0])
		})
	}

	visited := make(map[[2]int]bool)
	faces := make([][]orb.Point, 0)
	for from, outgoing := range adjacency {
		for _, start := range outgoing {
			key := [2]int{from, start.to}
			if visited[key] {
				continue
			}
			face := make([]orb.Point, 0)
			currentFrom, currentTo := from, start.to
			for steps := 0; steps <= len(edges)*2; steps++ {
				visited[[2]int{currentFrom, currentTo}] = true
				face = append(face, nodes[currentFrom].point)
				next := nextFaceEdge(currentFrom, currentTo, adjacency)
				if next < 0 {
					face = nil
					break
				}
				nextTo := adjacency[currentTo][next].to
				currentFrom, currentTo = currentTo, nextTo
				if currentFrom == from && currentTo == start.to {
					face = append(face, nodes[currentFrom].point)
					break
				}
			}
			if len(face) >= 4 && face[len(face)-1] == face[0] {
				faces = append(faces, face)
			}
		}
	}
	return faces
}

func nextFaceEdge(from, to int, adjacency [][]coastDirectedEdge) int {
	if to < 0 || to >= len(adjacency) {
		return -1
	}
	outgoing := adjacency[to]
	reverse := -1
	for i, edge := range outgoing {
		if edge.to == from {
			reverse = i
			break
		}
	}
	if reverse < 0 || len(outgoing) == 0 {
		return -1
	}
	return (reverse - 1 + len(outgoing)) % len(outgoing)
}

func signedArea(ring []orb.Point) float64 {
	area := 0.0
	for i := 1; i < len(ring); i++ {
		area += ring[i-1][0]*ring[i][1] - ring[i][0]*ring[i-1][1]
	}
	return area / 2
}

func isCoastLand(face []orb.Point, segments []coastSegment) bool {
	if len(segments) == 0 {
		return false
	}
	probe := faceProbe(face)

	nearest := segments[0]
	nearestDistance := pointSegmentDistanceSquared(probe, nearest.a, nearest.b)
	for _, segment := range segments[1:] {
		distance := pointSegmentDistanceSquared(probe, segment.a, segment.b)
		if distance < nearestDistance {
			nearest, nearestDistance = segment, distance
		}
	}
	dx, dy := nearest.b[0]-nearest.a[0], nearest.b[1]-nearest.a[1]
	cx, cy := probe[0]-nearest.a[0], probe[1]-nearest.a[1]
	return dx*cy-dy*cx > 0
}

func faceProbe(face []orb.Point) orb.Point {
	for i := 1; i < len(face); i++ {
		a, b := face[i-1], face[i]
		dx, dy := b[0]-a[0], b[1]-a[1]
		length := math.Hypot(dx, dy)
		if length <= coastlineSnapMeters {
			continue
		}
		// Faces are counter-clockwise, so the left normal points inward.
		const offset = 1e-4
		return orb.Point{
			(a[0]+b[0])/2 - dy/length*offset,
			(a[1]+b[1])/2 + dx/length*offset,
		}
	}
	return face[0]
}

func pointSegmentDistanceSquared(p, a, b orb.Point) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	if dx == 0 && dy == 0 {
		return distanceSquared(p, a)
	}
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / (dx*dx + dy*dy)
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return distanceSquared(p, orb.Point{a[0] + t*dx, a[1] + t*dy})
}
