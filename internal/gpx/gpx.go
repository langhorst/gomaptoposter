// Package gpx parses GPX files into route polylines and their geographic
// bounds, used to drive the map area when a GPS trace (rather than a city) is
// the input.
package gpx

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/paulmach/orb"

	"gomaptoposter/internal/geo"
)

// Track is the parsed result: one or more polyline segments (track segments
// and/or routes), a display name, and the lat/lon bounds of all points.
type Track struct {
	Name     string
	Segments []orb.LineString // points are (lon, lat)
	Bounds   geo.BBox
}

// --- GPX XML model (we only need point coordinates and names) ---

type gpxPoint struct {
	Lat float64 `xml:"lat,attr"`
	Lon float64 `xml:"lon,attr"`
}

type gpxSeg struct {
	Points []gpxPoint `xml:"trkpt"`
}

type gpxTrk struct {
	Name string   `xml:"name"`
	Segs []gpxSeg `xml:"trkseg"`
}

type gpxRte struct {
	Name   string     `xml:"name"`
	Points []gpxPoint `xml:"rtept"`
}

type gpxDoc struct {
	XMLName  xml.Name `xml:"gpx"`
	MetaName string   `xml:"metadata>name"`
	Tracks   []gpxTrk `xml:"trk"`
	Routes   []gpxRte `xml:"rte"`
}

// Parse reads a GPX file and returns its track/route segments, a name, and the
// bounds enclosing every point. Track segments are preferred; <rte> routes are
// included as additional segments.
func Parse(path string) (*Track, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading gpx: %w", err)
	}

	var doc gpxDoc
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parsing gpx: %w", err)
	}

	var segments []orb.LineString
	first := true
	var minLat, minLon, maxLat, maxLon float64
	accumulate := func(pts []gpxPoint) {
		if len(pts) < 2 {
			return
		}
		seg := make(orb.LineString, 0, len(pts))
		for _, pt := range pts {
			seg = append(seg, orb.Point{pt.Lon, pt.Lat})
			if first {
				minLat, maxLat = pt.Lat, pt.Lat
				minLon, maxLon = pt.Lon, pt.Lon
				first = false
			} else {
				minLat = min(minLat, pt.Lat)
				maxLat = max(maxLat, pt.Lat)
				minLon = min(minLon, pt.Lon)
				maxLon = max(maxLon, pt.Lon)
			}
		}
		segments = append(segments, seg)
	}

	name := doc.MetaName
	for _, trk := range doc.Tracks {
		if name == "" {
			name = trk.Name
		}
		for _, seg := range trk.Segs {
			accumulate(seg.Points)
		}
	}
	for _, rte := range doc.Routes {
		if name == "" {
			name = rte.Name
		}
		accumulate(rte.Points)
	}

	if len(segments) == 0 {
		return nil, fmt.Errorf("no track points found in %s", path)
	}

	if name == "" {
		// Fall back to the filename stem, title-cased ("morning_run" -> "Morning Run").
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		base = strings.NewReplacer("_", " ", "-", " ").Replace(base)
		name = strings.TrimSpace(base)
	}

	return &Track{
		Name:     name,
		Segments: segments,
		Bounds:   geo.BBox{South: minLat, West: minLon, North: maxLat, East: maxLon},
	}, nil
}
