package geocode

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"gomaptoposter/internal/cache"
	"gomaptoposter/internal/geo"
)

func TestLower(t *testing.T) {
	if got := lower("New Bedford, MA 123!"); got != "new bedford, ma 123!" {
		t.Fatalf("lower() = %q", got)
	}
}

func TestPopulatedPlace(t *testing.T) {
	tests := []struct {
		name   string
		result nominatimResult
		want   bool
	}{
		{name: "place city", result: nominatimResult{Class: "place", Type: "city"}, want: true},
		{name: "place hamlet", result: nominatimResult{Class: "place", Type: "hamlet"}, want: true},
		{name: "administrative city address", result: nominatimResult{Class: "boundary", Type: "administrative", AddressType: "city"}, want: true},
		{name: "administrative suburb address", result: nominatimResult{Class: "boundary", Type: "administrative", AddressType: "suburb"}, want: true},
		{name: "administrative county address", result: nominatimResult{Class: "boundary", Type: "administrative", AddressType: "county"}, want: false},
		{name: "place lake", result: nominatimResult{Class: "place", Type: "lake"}, want: false},
		{name: "non-place city", result: nominatimResult{Class: "boundary", Type: "city"}, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.result.populatedPlace(); got != tc.want {
				t.Fatalf("populatedPlace() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPickPrefersPopulatedPlace(t *testing.T) {
	results := []nominatimResult{
		{DisplayName: "administrative", Class: "boundary", Type: "administrative", AddressType: "county"},
		{DisplayName: "city", Class: "boundary", Type: "administrative", AddressType: "city"},
	}
	if got := pick(results); got.DisplayName != "city" {
		t.Fatalf("pick() = %q, want city", got.DisplayName)
	}
}

func TestGetCoordinatesRequestsAndCaches(t *testing.T) {
	dir := t.TempDir()
	oldDir := cache.Dir()
	oldEndpoint := nominatimEndpoint
	oldClient := geocodeHTTPClient
	oldDelay := geocodeDelay
	t.Cleanup(func() {
		cache.SetDir(oldDir)
		nominatimEndpoint = oldEndpoint
		geocodeHTTPClient = oldClient
		geocodeDelay = oldDelay
	})
	cache.SetDir(dir)
	if err := cache.Set("coords_venice_italy", []byte("not cached json")); err != nil {
		t.Fatal(err)
	}
	delayCalled := false
	geocodeDelay = func() { delayCalled = true }

	requests := 0
	geocodeHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.Header.Get("User-Agent") != userAgent {
			t.Errorf("User-Agent = %q, want %q", r.Header.Get("User-Agent"), userAgent)
		}
		if got := r.URL.Query().Get("q"); got != "Venice, Italy" {
			t.Errorf("q = %q", got)
		}
		if got := r.URL.Query().Get("format"); got != "json" {
			t.Errorf("format = %q", got)
		}
		if got := r.URL.Query().Get("limit"); got != "10" {
			t.Errorf("limit = %q", got)
		}
		return response(http.StatusOK, `[{"lat":"45.43","lon":"12.33","display_name":"Venice","class":"place","type":"city"}]`), nil
	})}
	nominatimEndpoint = "https://nominatim.test/search"

	want := geo.Point{Lat: 45.43, Lon: 12.33}
	got, err := GetCoordinates("Venice", "Italy")
	if err != nil || got != want {
		t.Fatalf("GetCoordinates() = %+v, %v; want %+v", got, err, want)
	}
	if !delayCalled || requests != 1 {
		t.Fatalf("live lookup delay/request count = %v/%d", delayCalled, requests)
	}

	geocodeDelay = func() { t.Fatal("cache hit invoked live-request delay") }
	got, err = GetCoordinates("VENICE", "ITALY")
	if err != nil || got != want {
		t.Fatalf("cached GetCoordinates() = %+v, %v; want %+v", got, err, want)
	}
	if requests != 1 {
		t.Fatalf("cached lookup made %d requests, want 1", requests)
	}
}

func TestGetCoordinatesErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		code int
		want string
	}{
		{name: "empty", body: "[]", code: http.StatusOK, want: "could not find coordinates"},
		{name: "invalid json", body: "not json", code: http.StatusOK, want: "decoding geocode response"},
		{name: "invalid coordinates", body: `[{"lat":"north","lon":"12.3"}]`, code: http.StatusOK, want: "invalid coordinates"},
		{name: "http failure", body: "failure", code: http.StatusBadGateway, want: "HTTP 502"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			oldEndpoint, oldClient, oldDelay, oldDir := nominatimEndpoint, geocodeHTTPClient, geocodeDelay, cache.Dir()
			t.Cleanup(func() {
				nominatimEndpoint, geocodeHTTPClient, geocodeDelay = oldEndpoint, oldClient, oldDelay
				cache.SetDir(oldDir)
			})
			cache.SetDir(t.TempDir())
			geocodeDelay = func() {}
			geocodeHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return response(tc.code, tc.body), nil
			})}
			nominatimEndpoint = "https://nominatim.test/search"

			_, err := GetCoordinates("Test", tc.name)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestPickFallsBackToFirstResult(t *testing.T) {
	results := []nominatimResult{{DisplayName: "first"}, {DisplayName: "second"}}
	if got := pick(results); got.DisplayName != "first" {
		t.Fatalf("pick() = %q, want first", got.DisplayName)
	}
}

func TestGetCoordinatesTransportFailure(t *testing.T) {
	oldEndpoint, oldClient, oldDelay, oldDir := nominatimEndpoint, geocodeHTTPClient, geocodeDelay, cache.Dir()
	t.Cleanup(func() {
		nominatimEndpoint, geocodeHTTPClient, geocodeDelay = oldEndpoint, oldClient, oldDelay
		cache.SetDir(oldDir)
	})
	cache.SetDir(t.TempDir())
	geocodeDelay = func() {}
	nominatimEndpoint = "https://nominatim.test/search"
	geocodeHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})}

	_, err := GetCoordinates("Test", "Country")
	if err == nil || !strings.Contains(err.Error(), "geocoding failed for Test, Country") {
		t.Fatalf("error = %v", err)
	}
}

func response(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
