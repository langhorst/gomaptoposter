// Package geo provides a pure-Go local projection (lat/lon -> meters) and the
// crop/bbox math, replacing pyproj + get_crop_limits from the Python program.
package geo

import "math"

// metersPerDegree is the approximate length of one degree of latitude in meters
// (also used for longitude after scaling by cos(lat)).
const metersPerDegree = 111320.0

// Point is a geographic coordinate in degrees.
type Point struct {
	Lat float64
	Lon float64
}

// Projector maps lat/lon to a local equirectangular plane in meters, centered
// on a reference point. It is accurate enough at city scale and avoids
// PROJ/cgo. This stands in for pyproj's UTM projection; visual output matches
// for these crops.
type Projector struct {
	lat0 float64
	lon0 float64
	kx   float64 // meters per degree of longitude at lat0
}

// NewProjector returns a Projector centered on the given point.
func NewProjector(center Point) Projector {
	return Projector{
		lat0: center.Lat,
		lon0: center.Lon,
		kx:   metersPerDegree * math.Cos(center.Lat*math.Pi/180),
	}
}

// Project converts a lat/lon point to local meters (x east, y north).
func (p Projector) Project(lat, lon float64) (x, y float64) {
	x = (lon - p.lon0) * p.kx
	y = (lat - p.lat0) * metersPerDegree
	return x, y
}

// Unproject converts local meter coordinates back into latitude/longitude
// degrees. It is the inverse of Project for geometry assembled in the local
// projection before being passed to renderers that expect lon/lat points.
func (p Projector) Unproject(x, y float64) (lat, lon float64) {
	lon = p.lon0 + x/p.kx
	lat = p.lat0 + y/metersPerDegree
	return lat, lon
}

// Range is an inclusive [Min, Max] interval in meters.
type Range struct {
	Min float64
	Max float64
}

// Span returns Max - Min.
func (r Range) Span() float64 { return r.Max - r.Min }

// BBox is a geographic bounding box in degrees (south/west/north/east).
type BBox struct {
	South, West, North, East float64
}

// BBoxDegrees returns the lat/lon bounding box covering +/- distMeters around
// center, used to build Overpass queries.
func BBoxDegrees(center Point, distMeters float64) BBox {
	dLat := distMeters / metersPerDegree
	dLon := distMeters / (metersPerDegree * math.Cos(center.Lat*math.Pi/180))
	return BBox{
		South: center.Lat - dLat,
		West:  center.Lon - dLon,
		North: center.Lat + dLat,
		East:  center.Lon + dLon,
	}
}

// Center returns the midpoint of the bounding box.
func (b BBox) Center() Point {
	return Point{Lat: (b.South + b.North) / 2, Lon: (b.West + b.East) / 2}
}

// HalfExtents projects the bbox corners around its center and returns the
// half-width/half-height in meters (the distance from center to each edge).
func (b BBox) HalfExtents() (halfX, halfY float64) {
	c := b.Center()
	p := NewProjector(c)
	ex, _ := p.Project(c.Lat, b.East)
	_, ny := p.Project(b.North, c.Lon)
	return math.Abs(ex), math.Abs(ny)
}

// FitContain expands the route's half-extents (plus buffer, already applied by
// the caller) so the final crop matches the poster aspect ratio while fully
// containing the route — the opposite of CropLimits, which cuts inward. Returns
// the symmetric half-width/half-height in meters.
func FitContain(routeHalfX, routeHalfY, width, height float64) (halfX, halfY float64) {
	if routeHalfX <= 0 && routeHalfY <= 0 {
		routeHalfX, routeHalfY = 500, 500 // degenerate (single point): default ~1km box
	}
	aspect := width / height
	if routeHalfY == 0 || routeHalfX/routeHalfY > aspect {
		// Route is wider than the poster: keep x, expand y.
		halfX = routeHalfX
		halfY = routeHalfX / aspect
	} else {
		// Route is taller: keep y, expand x.
		halfY = routeHalfY
		halfX = routeHalfY * aspect
	}
	return halfX, halfY
}

// CropLimits computes the projected meter ranges (x, y) centered on the poster
// point, cut inward to match the poster aspect ratio so the map fills the
// canvas exactly. Reproduces get_crop_limits (create_map_poster.py:373-406):
// the center projects to (0,0) in local coords.
func CropLimits(distMeters, width, height float64) (x, y Range) {
	aspect := width / height
	halfX := distMeters
	halfY := distMeters
	if aspect > 1 { // landscape -> reduce height
		halfY = halfX / aspect
	} else { // portrait -> reduce width
		halfX = halfY * aspect
	}
	return Range{Min: -halfX, Max: halfX}, Range{Min: -halfY, Max: halfY}
}
