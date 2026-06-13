package geo

import (
	"math"
	"testing"
)

func TestCropLimitsPortrait(t *testing.T) {
	// 12x16 -> aspect 0.75 < 1 -> shrink x, keep y at dist.
	x, y := CropLimits(6000, 12, 16)
	if math.Abs(y.Span()-12000) > 1e-6 {
		t.Errorf("portrait y span=%v want 12000", y.Span())
	}
	if math.Abs(x.Span()-9000) > 1e-6 {
		t.Errorf("portrait x span=%v want 9000", x.Span())
	}
	// Aspect of crop matches poster aspect.
	if math.Abs(x.Span()/y.Span()-12.0/16.0) > 1e-9 {
		t.Errorf("crop aspect mismatch: %v", x.Span()/y.Span())
	}
}

func TestCropLimitsLandscape(t *testing.T) {
	// 16x12 -> aspect 1.333 > 1 -> shrink y, keep x at dist.
	x, y := CropLimits(6000, 16, 12)
	if math.Abs(x.Span()-12000) > 1e-6 {
		t.Errorf("landscape x span=%v want 12000", x.Span())
	}
	if math.Abs(y.Span()-9000) > 1e-6 {
		t.Errorf("landscape y span=%v want 9000", y.Span())
	}
}

func TestProjectCenterIsOrigin(t *testing.T) {
	c := Point{Lat: 48.8566, Lon: 2.3522}
	p := NewProjector(c)
	x, y := p.Project(c.Lat, c.Lon)
	if math.Abs(x) > 1e-6 || math.Abs(y) > 1e-6 {
		t.Errorf("center should project to origin, got (%v,%v)", x, y)
	}
}

func TestProjectMeters(t *testing.T) {
	c := Point{Lat: 0, Lon: 0}
	p := NewProjector(c)
	// One degree north at the equator ~= 111320 m.
	_, y := p.Project(1, 0)
	if math.Abs(y-111320) > 1 {
		t.Errorf("1 deg north = %v m, want ~111320", y)
	}
}

func TestFitContainExpands(t *testing.T) {
	// A wide route (4000 x 1000) in a portrait 12x16 poster must expand the y
	// extent to match aspect while keeping x; nothing is clipped.
	hx, hy := FitContain(4000, 1000, 12, 16)
	if hx != 4000 {
		t.Errorf("halfX=%v want 4000 (kept)", hx)
	}
	if hy <= 1000 {
		t.Errorf("halfY=%v should expand beyond route extent 1000", hy)
	}
	if math.Abs(hx/hy-12.0/16.0) > 1e-9 {
		t.Errorf("aspect mismatch: %v", hx/hy)
	}
	// Containment: final half-extents must cover the route.
	if hx < 4000 || hy < 1000 {
		t.Errorf("route not contained: (%v,%v)", hx, hy)
	}
}

func TestFitContainTallRoute(t *testing.T) {
	// A tall route in a portrait poster keeps y and expands x.
	hx, hy := FitContain(500, 5000, 12, 16)
	if hy != 5000 {
		t.Errorf("halfY=%v want 5000 (kept)", hy)
	}
	if hx <= 500 {
		t.Errorf("halfX=%v should expand beyond 500", hx)
	}
	if math.Abs(hx/hy-12.0/16.0) > 1e-9 {
		t.Errorf("aspect mismatch: %v", hx/hy)
	}
}

func TestFitContainDegenerate(t *testing.T) {
	hx, hy := FitContain(0, 0, 12, 16)
	if hx <= 0 || hy <= 0 {
		t.Errorf("degenerate route should produce a default box, got (%v,%v)", hx, hy)
	}
}

func TestBBoxHalfExtents(t *testing.T) {
	b := BBox{South: -0.5, West: -0.5, North: 0.5, East: 0.5}
	hx, hy := b.HalfExtents()
	if math.Abs(hy-0.5*metersPerDegree) > 1 {
		t.Errorf("halfY=%v want ~%v", hy, 0.5*metersPerDegree)
	}
	if hx <= 0 {
		t.Errorf("halfX should be positive, got %v", hx)
	}
}

func TestBBoxDegrees(t *testing.T) {
	c := Point{Lat: 0, Lon: 0}
	b := BBoxDegrees(c, 111320) // ~1 degree each way at equator
	if math.Abs(b.North-1) > 1e-3 || math.Abs(b.South+1) > 1e-3 {
		t.Errorf("bbox lat bounds off: %+v", b)
	}
}
