package fonts

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gomaptoposter/assets"
)

func isolateCacheState(t *testing.T) {
	t.Helper()
	oldDir := fontCacheDir
	t.Cleanup(func() {
		fontCacheDir = oldDir
	})
	fontCacheDir = "fonts"
}

func TestClosestWeightURL(t *testing.T) {
	tests := []struct {
		name       string
		urls       map[int]string
		wantWeight int
		want       int
	}{
		{name: "exact", urls: map[int]string{300: "light", 400: "regular"}, wantWeight: 400, want: 400},
		{name: "nearest lower", urls: map[int]string{200: "two", 600: "six"}, wantWeight: 300, want: 200},
		{name: "nearest higher", urls: map[int]string{200: "two", 600: "six"}, wantWeight: 550, want: 600},
		{name: "empty", urls: map[int]string{}, wantWeight: 400, want: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := closestWeightURL(tc.urls, tc.wantWeight); got != tc.urls[tc.want] {
				t.Fatalf("closestWeightURL() = %q, want %q", got, tc.urls[tc.want])
			}
		})
	}
}

func TestFindLocalMatching(t *testing.T) {
	old := listLocalFonts
	t.Cleanup(func() { listLocalFonts = old })
	listLocalFonts = func() ([]LocalFont, error) {
		return []LocalFont{
			{Family: "Alpha Sans", Path: "/fonts/alpha.ttf"},
			{Family: "Alpha Sans", Path: "/fonts/alpha-bold.ttf"},
			{Family: "Beta", Path: "/fonts/alpha-file.ttf"},
		}, nil
	}

	got, err := FindLocal("alpha sans")
	if err != nil || len(got) != 2 || got[0].Family != "Alpha Sans" || got[1].Family != "Alpha Sans" {
		t.Fatalf("exact FindLocal() = %+v, %v", got, err)
	}
	got, err = FindLocal("alpha-file")
	if err != nil || len(got) != 1 || got[0].Family != "Beta" {
		t.Fatalf("filename FindLocal() = %+v, %v", got, err)
	}
}

func TestFamilyFromBytes(t *testing.T) {
	b, err := assets.FS.ReadFile("fonts/Roboto-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if fam, err := familyFromBytes("Roboto", b); err != nil || fam == nil {
		t.Fatalf("valid font = %v, %v", fam, err)
	}
	if _, err := familyFromBytes("broken", []byte("not a font")); err == nil {
		t.Fatal("invalid font was accepted")
	}
}

func TestLoadRoboto(t *testing.T) {
	faces, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if faces == nil || faces.Bold == nil || faces.Regular == nil || faces.Light == nil || faces.Symbols == nil {
		t.Fatalf("incomplete Roboto faces: %+v", faces)
	}
}

func TestLoadCachedFamilyFallbacksMissingWeights(t *testing.T) {
	oldDir := fontCacheDir
	t.Cleanup(func() { fontCacheDir = oldDir })
	dir := t.TempDir()
	fontCacheDir = dir
	b, err := assets.FS.ReadFile("fonts/Roboto-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test_regular.ttf"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	faces, ok := loadCachedFamily("test")
	if !ok || faces.Bold != faces.Regular || faces.Light != faces.Regular {
		t.Fatalf("cached fallback = ok %v, faces %+v", ok, faces)
	}

	if err := os.WriteFile(filepath.Join(dir, "invalid_regular.ttf"), []byte("bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := loadCachedFamily("invalid"); ok {
		t.Fatal("invalid regular cache was accepted")
	}
}

func TestDownloadGoogleFontParsesWeightsAndCachesFiles(t *testing.T) {
	oldDir, oldEndpoint, oldClient := fontCacheDir, googleFontsEndpoint, fontHTTPClient
	t.Cleanup(func() { fontCacheDir, googleFontsEndpoint, fontHTTPClient = oldDir, oldEndpoint, oldClient })
	fontCacheDir = t.TempDir()
	googleFontsEndpoint = "https://fonts.test/css2"
	b, err := assets.FS.ReadFile("fonts/Roboto-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	fontHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/css2" {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(b))), Header: make(http.Header), Request: r}, nil
		}
		body := `@font-face { font-weight: 300; src: url(https://fonts.test/light.ttf); }
@font-face { font-weight: 400; src: url(https://fonts.test/regular.ttf); }
@font-face { font-weight: 700; src: url(https://fonts.test/bold.ttf); }`
		if got := r.URL.Query().Get("family"); !strings.Contains(got, "Test+Family") && !strings.Contains(got, "Test Family") {
			t.Errorf("family query = %q", got)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}

	faces, err := downloadGoogleFont("Test Family")
	if err != nil || faces == nil {
		t.Fatalf("downloadGoogleFont() = %+v, %v", faces, err)
	}
	for _, weight := range []string{"light", "regular", "bold"} {
		if _, err := os.Stat(filepath.Join(fontCacheDir, "test_family_"+weight+".ttf")); err != nil {
			t.Errorf("cached %s font: %v", weight, err)
		}
	}
}

func TestFetchGoogleCSSRejectsHTTPStatus(t *testing.T) {
	oldEndpoint, oldClient := googleFontsEndpoint, fontHTTPClient
	t.Cleanup(func() { googleFontsEndpoint, fontHTTPClient = oldEndpoint, oldClient })
	googleFontsEndpoint = "https://fonts.test/css2"
	fontHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader("failure")), Header: make(http.Header)}, nil
	})}
	if _, err := fetchGoogleCSS("Test", []int{400}); err == nil || !strings.Contains(err.Error(), "google fonts HTTP 502") {
		t.Fatalf("fetchGoogleCSS() error = %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
