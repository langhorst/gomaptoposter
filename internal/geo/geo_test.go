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

func TestBBoxDegrees(t *testing.T) {
	c := Point{Lat: 0, Lon: 0}
	b := BBoxDegrees(c, 111320) // ~1 degree each way at equator
	if math.Abs(b.North-1) > 1e-3 || math.Abs(b.South+1) > 1e-3 {
		t.Errorf("bbox lat bounds off: %+v", b)
	}
}
