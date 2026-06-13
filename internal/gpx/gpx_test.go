package gpx

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

const sampleGPX = `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="test">
  <metadata><name>Test Loop</name></metadata>
  <trk>
    <name>Track 1</name>
    <trkseg>
      <trkpt lat="48.8560" lon="2.3500"/>
      <trkpt lat="48.8600" lon="2.3550"/>
      <trkpt lat="48.8580" lon="2.3600"/>
    </trkseg>
  </trk>
</gpx>`

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp: %v", err)
	}
	return path
}

func TestParse(t *testing.T) {
	trk, err := Parse(writeTemp(t, "ride.gpx", sampleGPX))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if trk.Name != "Test Loop" {
		t.Errorf("name=%q want Test Loop", trk.Name)
	}
	if len(trk.Segments) != 1 || len(trk.Segments[0]) != 3 {
		t.Fatalf("expected 1 segment of 3 points, got %+v", trk.Segments)
	}
	// orb points are (lon, lat).
	if trk.Segments[0][0][0] != 2.35 || trk.Segments[0][0][1] != 48.856 {
		t.Errorf("first point wrong: %v", trk.Segments[0][0])
	}
	b := trk.Bounds
	if b.South != 48.856 || b.North != 48.86 || b.West != 2.35 || b.East != 2.36 {
		t.Errorf("bounds wrong: %+v", b)
	}
	c := b.Center()
	if math.Abs(c.Lat-48.858) > 1e-9 || math.Abs(c.Lon-2.355) > 1e-9 {
		t.Errorf("center wrong: %+v", c)
	}
}

func TestParseNameFallbackToFilename(t *testing.T) {
	noName := `<?xml version="1.0"?><gpx><trk><trkseg>
	  <trkpt lat="1.0" lon="1.0"/><trkpt lat="1.1" lon="1.1"/>
	</trkseg></trk></gpx>`
	trk, err := Parse(writeTemp(t, "morning_run.gpx", noName))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if trk.Name != "morning run" {
		t.Errorf("name fallback=%q want 'morning run'", trk.Name)
	}
}

func TestParseEmpty(t *testing.T) {
	empty := `<?xml version="1.0"?><gpx></gpx>`
	if _, err := Parse(writeTemp(t, "empty.gpx", empty)); err == nil {
		t.Error("expected error for gpx with no points")
	}
}
