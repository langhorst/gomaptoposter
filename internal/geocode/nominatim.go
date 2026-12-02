// Package geocode resolves a city/country to coordinates via the OpenStreetMap
// Nominatim service, replacing geopy's Nominatim usage in get_coordinates.
package geocode

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"gomaptoposter/internal/cache"
	"gomaptoposter/internal/geo"
)

const (
	nominatimURL = "https://nominatim.openstreetmap.org/search"
	userAgent    = "city_map_poster"
	httpTimeout  = 10 * time.Second
)

var (
	nominatimEndpoint = nominatimURL
	geocodeHTTPClient = &http.Client{Timeout: httpTimeout}
	geocodeDelay      = func() { time.Sleep(1 * time.Second) }
)

type nominatimResult struct {
	Lat         string  `json:"lat"`
	Lon         string  `json:"lon"`
	DisplayName string  `json:"display_name"`
	Class       string  `json:"class"`
	Type        string  `json:"type"`
	AddressType string  `json:"addresstype"`
	Importance  float64 `json:"importance"`
}

// populatedPlace reports whether a result is a city/town/village node rather
// than an administrative boundary centroid, which gives a far better-centered
// poster (e.g. Venice's islands vs. the municipality centroid).
// look at AddressType as well since sometimes county and city have same name and want city
func (r nominatimResult) populatedPlace() bool {
	if r.Class != "place" && !(r.Class == "boundary" && r.Type == "administrative") {
		return false
	}
	switch r.Type {
	case "city", "town", "village", "municipality", "borough", "suburb", "hamlet":
		return true
	case "administrative":
		addrTypes := []string{"city", "town", "village", "municipality", "borough", "suburb", "hamlet"}
		if slices.Contains(addrTypes, r.AddressType) {
			return true
		}
	}
	return false
}

// pick chooses the best result: the highest-importance populated place if any,
// otherwise the first (highest-importance) result overall.
func pick(results []nominatimResult) nominatimResult {
	for _, r := range results {
		if r.populatedPlace() {
			return r
		}
	}
	return results[0]
}

// GetCoordinates returns the coordinates for "city, country", using a local
// cache to avoid repeat lookups (mirrors get_coordinates, including the 1s
// politeness delay before a live request).
func GetCoordinates(city, country string) (geo.Point, error) {
	key := fmt.Sprintf("coords_%s_%s", lower(city), lower(country))
	if b, ok := cache.Get(key); ok {
		var p geo.Point
		if json.Unmarshal(b, &p) == nil {
			fmt.Printf("✓ Using cached coordinates for %s, %s\n", city, country)
			return p, nil
		}
	}

	fmt.Println("Looking up coordinates...")

	// Respect Nominatim's usage policy with a small delay.
	geocodeDelay()

	q := url.Values{}
	q.Set("q", fmt.Sprintf("%s, %s", city, country))
	q.Set("format", "json")
	q.Set("limit", "10")

	req, err := http.NewRequest(http.MethodGet, nominatimEndpoint+"?"+q.Encode(), nil)
	if err != nil {
		return geo.Point{}, err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := geocodeHTTPClient.Do(req)
	if err != nil {
		return geo.Point{}, fmt.Errorf("geocoding failed for %s, %s: %w", city, country, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return geo.Point{}, fmt.Errorf("geocoding failed for %s, %s: HTTP %d", city, country, resp.StatusCode)
	}

	var results []nominatimResult

	if err := json.NewDecoder(resp.Body).Decode(&results); err != nil {
		return geo.Point{}, fmt.Errorf("decoding geocode response: %w", err)
	}
	if len(results) == 0 {
		return geo.Point{}, fmt.Errorf("could not find coordinates for %s, %s", city, country)
	}

	best := pick(results)
	lat, err1 := strconv.ParseFloat(best.Lat, 64)
	lon, err2 := strconv.ParseFloat(best.Lon, 64)
	if err1 != nil || err2 != nil {
		return geo.Point{}, fmt.Errorf("invalid coordinates in geocode response")
	}
	p := geo.Point{Lat: lat, Lon: lon}

	if best.DisplayName != "" {
		fmt.Printf("✓ Found: %s\n", best.DisplayName)
	}
	fmt.Printf("✓ Coordinates: %v, %v\n", p.Lat, p.Lon)

	if b, err := json.Marshal(p); err == nil {
		_ = cache.Set(key, b)
	}
	return p, nil
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
