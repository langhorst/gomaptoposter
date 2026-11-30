// Command gomaptoposter generates minimalist city map posters. It is a Go port
// of the Python maptoposter (create_map_poster.py): geocode a city, fetch OSM
// roads/water/parks, and render a themed poster to PNG/SVG/PDF.
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/paulmach/orb"

	"gomaptoposter/internal/fonts"
	"gomaptoposter/internal/geo"
	"gomaptoposter/internal/geocode"
	"gomaptoposter/internal/gpx"
	"gomaptoposter/internal/osm"
	"gomaptoposter/internal/render"
	"gomaptoposter/internal/theme"
)

const postersDir = "posters"

type options struct {
	city         string
	country      string
	latitude     string
	longitude    string
	countryLabel string
	theme        string
	allThemes    bool
	distance     int
	width        float64
	height       float64
	listThemes   bool
	displayCity  string
	displayCtry  string
	fontFamily   string
	format       string
	gpx          string
	buffer       float64
	routeColor   string
	routeWidth   string
	noCoastline  bool
}

func main() {
	if len(os.Args) == 1 {
		printExamples()
		return
	}

	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Printf("Error: %v\n\n", err)
		printExamples()
		os.Exit(1)
	}

	if opts.listThemes {
		listThemes()
		return
	}

	// In GPX mode the trace drives the map area, so city/country are optional
	// (used only as labels). Otherwise both are required.
	if opts.gpx == "" && (opts.city == "" || opts.country == "") {
		fmt.Println("Error: --city and --country are required (or pass --gpx <file>).")
		fmt.Println()
		printExamples()
		os.Exit(1)
	}

	if opts.width > 20 {
		fmt.Printf("⚠ Width %v exceeds the maximum allowed limit of 20. Enforcing 20.\n", opts.width)
		opts.width = 20
	}
	if opts.height > 20 {
		fmt.Printf("⚠ Height %v exceeds the maximum allowed limit of 20. Enforcing 20.\n", opts.height)
		opts.height = 20
	}

	available, err := theme.List()
	if err != nil || len(available) == 0 {
		fmt.Println("No themes found.")
		os.Exit(1)
	}

	var themesToGen []string
	if opts.allThemes {
		themesToGen = available
	} else {
		if !contains(available, opts.theme) {
			fmt.Printf("Error: Theme '%s' not found.\n", opts.theme)
			fmt.Printf("Available themes: %s\n", strings.Join(available, ", "))
			os.Exit(1)
		}
		themesToGen = []string{opts.theme}
	}

	fmt.Println(strings.Repeat("=", 50))
	fmt.Println("City Map Poster Generator")
	fmt.Println(strings.Repeat("=", 50))

	if err := run(opts, themesToGen); err != nil {
		fmt.Printf("\n✗ Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n" + strings.Repeat("=", 50))
	fmt.Println("✓ Poster generation complete!")
	fmt.Println(strings.Repeat("=", 50))
}

func run(opts options, themesToGen []string) error {
	// Resolve fonts (Roboto or a Google Fonts family).
	faces, err := fonts.Load(opts.fontFamily)
	if err != nil {
		return fmt.Errorf("loading fonts: %w", err)
	}

	// Resolve the route trace thickness (preset name or number).
	routeWidthPt, err := render.ResolveRouteWidth(opts.routeWidth)
	if err != nil {
		return err
	}

	w, h := opts.width, opts.height

	// Resolve the map area (center + crop half-extents) and any route overlay.
	var (
		center       geo.Point
		halfX, halfY float64
		route        []orb.LineString
		gpxName      string
	)
	if opts.gpx != "" {
		trk, err := gpx.Parse(opts.gpx)
		if err != nil {
			return err
		}
		route = trk.Segments
		gpxName = trk.Name
		center = trk.Bounds.Center()
		rHalfX, rHalfY := trk.Bounds.HalfExtents()

		// Buffer: explicit meters via --buffer, else 12% of the larger extent
		// (floored at 150m) so the trace never touches the poster edge.
		buf := opts.buffer
		if buf <= 0 {
			buf = math.Max(0.12*math.Max(rHalfX, rHalfY), 150)
		}
		rHalfX += buf
		rHalfY += buf

		halfX, halfY = geo.FitContain(rHalfX, rHalfY, w, h)
		fmt.Printf("✓ GPX trace '%s': %d segment(s), center %.4f, %.4f, buffer %.0fm\n",
			gpxName, len(route), center.Lat, center.Lon, buf)
	} else {
		if opts.latitude != "" && opts.longitude != "" {
			lat, err := parseLatLon(opts.latitude)
			if err != nil {
				return fmt.Errorf("parsing latitude: %w", err)
			}
			lon, err := parseLatLon(opts.longitude)
			if err != nil {
				return fmt.Errorf("parsing longitude: %w", err)
			}
			center = geo.Point{Lat: lat, Lon: lon}
			fmt.Printf("✓ Coordinates: %v, %v\n", lat, lon)
		} else {
			center, err = geocode.GetCoordinates(opts.city, opts.country)
			if err != nil {
				return err
			}
		}
		// compensated_dist: fetch a wider area to survive the aspect crop
		// (create_map_poster.py:534).
		compensated := float64(opts.distance) * (math.Max(h, w) / math.Min(h, w)) / 4
		cropX, cropY := geo.CropLimits(compensated, w, h)
		halfX, halfY = cropX.Max, cropY.Max
	}

	// Fetch enough OSM data to cover the (possibly non-square) crop.
	fetchDist := math.Max(halfX, halfY)

	// Fetch OSM data once (independent of theme); cache makes reruns instant.
	fmt.Printf("\nGenerating map (center %.4f, %.4f)...\n", center.Lat, center.Lon)
	fmt.Println("Downloading street network...")
	roads, err := osm.FetchRoads(center, fetchDist)
	if err != nil {
		return fmt.Errorf("failed to retrieve street network: %w", err)
	}
	if len(roads) == 0 {
		return fmt.Errorf("no street network data returned")
	}
	fmt.Println("Downloading water features...")
	water, err := osm.FetchWater(center, fetchDist)
	if err != nil {
		fmt.Printf("⚠ water fetch failed: %v\n", err)
		water = nil
	}
	if !opts.noCoastline {
		fmt.Println("Downloading coastline data...")
		coastlines, err := osm.FetchCoastline(center, fetchDist)
		if err != nil {
			fmt.Printf("⚠ coastline fetch failed: %v\n", err)
			coastlines = nil
		}
		coastalWater := osm.CoastalWater(center, halfX, halfY, coastlines)
		if len(coastalWater) > 0 {
			// Coastline-derived regions provide the broad sea background; explicit
			// water polygons are appended so they render above it.
			water = append(coastalWater, water...)
		}
	}
	fmt.Println("Downloading parks/green spaces...")
	parks, err := osm.FetchParks(center, fetchDist)
	if err != nil {
		fmt.Printf("⚠ parks fetch failed: %v\n", err)
		parks = nil
	}
	fmt.Println("✓ All data retrieved successfully!")

	// Labels: explicit overrides win; in GPX mode fall back to the trace name.
	displayCity := firstNonEmpty(opts.displayCity, opts.city, gpxName)
	displayCtry := firstNonEmpty(opts.displayCtry, opts.countryLabel, opts.country)

	for _, name := range themesToGen {
		th, err := theme.Get(name)
		if err != nil {
			return err
		}
		fmt.Printf("✓ Loaded theme: %s\n", th.Name)

		out := outputFilename(firstNonEmpty(opts.city, displayCity), name, opts.format)
		fmt.Printf("Rendering %s...\n", out)

		params := render.Params{
			City:         opts.city,
			Country:      opts.country,
			DisplayCity:  displayCity,
			DisplayCtry:  displayCtry,
			Center:       center,
			CropHalfX:    halfX,
			CropHalfY:    halfY,
			WidthIn:      w,
			HeightIn:     h,
			Theme:        th,
			Faces:        faces,
			RouteColor:   opts.routeColor,
			RouteWidthPt: routeWidthPt,
			OutputFile:   out,
			Format:       opts.format,
		}
		if err := render.Poster(params, roads, water, parks, route); err != nil {
			return fmt.Errorf("rendering %s: %w", name, err)
		}
		fmt.Printf("✓ Done! Poster saved as %s\n", out)
	}
	return nil
}

func outputFilename(city, themeName, format string) string {
	_ = os.MkdirAll(postersDir, 0o755)
	timestamp := time.Now().Format("20060102_150405")
	slug := strings.ToLower(strings.ReplaceAll(city, " ", "_"))
	name := fmt.Sprintf("%s_%s_%s.%s", slug, themeName, timestamp, strings.ToLower(format))
	return filepath.Join(postersDir, name)
}

// --- argument parsing (exact parity with the Python argparse, incl. multi-char
// short flags like -lat/-long/-dc/-dC) ---

func parseArgs(args []string) (options, error) {
	opts := options{
		theme:    "terracotta",
		distance: 18000,
		width:    12,
		height:   16,
		format:   "png",
	}

	// Map every accepted flag token to a setter. needsValue marks value flags.
	strSetters := map[string]*string{
		"--city": &opts.city, "-c": &opts.city,
		"--country": &opts.country, "-C": &opts.country,
		"--latitude": &opts.latitude, "-lat": &opts.latitude,
		"--longitude": &opts.longitude, "-long": &opts.longitude,
		"--country-label": &opts.countryLabel,
		"--theme":         &opts.theme, "-t": &opts.theme,
		"--display-city": &opts.displayCity, "-dc": &opts.displayCity,
		"--display-country": &opts.displayCtry, "-dC": &opts.displayCtry,
		"--font-family": &opts.fontFamily,
		"--format":      &opts.format, "-f": &opts.format,
		"--gpx": &opts.gpx, "-g": &opts.gpx,
		"--route-color": &opts.routeColor,
		"--route-width": &opts.routeWidth,
	}
	boolFlags := map[string]*bool{
		"--all-themes": &opts.allThemes, "--All-themes": &opts.allThemes,
		"--list-themes":  &opts.listThemes,
		"--no-coastline": &opts.noCoastline,
		"--help":         nil, "-h": nil,
	}

	for i := 0; i < len(args); i++ {
		tok := args[i]
		key, inlineVal, hasInline := tok, "", false
		if eq := strings.IndexByte(tok, '='); eq >= 0 && strings.HasPrefix(tok, "-") {
			key, inlineVal, hasInline = tok[:eq], tok[eq+1:], true
		}

		// Help.
		if key == "--help" || key == "-h" {
			printExamples()
			os.Exit(0)
		}

		if p, ok := boolFlags[key]; ok {
			if p != nil {
				*p = true
			}
			continue
		}

		switch key {
		case "--distance", "-d":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return opts, fmt.Errorf("invalid distance %q", v)
			}
			opts.distance = n
			continue
		case "--width", "-W":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return opts, fmt.Errorf("invalid width %q", v)
			}
			opts.width = f
			continue
		case "--height", "-H":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return opts, fmt.Errorf("invalid height %q", v)
			}
			opts.height = f
			continue
		case "--buffer":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return opts, fmt.Errorf("invalid buffer %q", v)
			}
			opts.buffer = f
			continue
		}

		if p, ok := strSetters[key]; ok {
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, err
			}
			*p = v
			continue
		}

		return opts, fmt.Errorf("unknown argument: %s", tok)
	}

	if opts.format != "png" && opts.format != "svg" && opts.format != "pdf" {
		return opts, fmt.Errorf("invalid format %q (choose png, svg, or pdf)", opts.format)
	}
	return opts, nil
}

func nextValue(args []string, i *int, key, inline string, hasInline bool) (string, error) {
	if hasInline {
		return inline, nil
	}
	if *i+1 >= len(args) {
		return "", fmt.Errorf("flag %s requires a value", key)
	}
	*i++
	return args[*i], nil
}

// parseLatLon parses a coordinate as decimal degrees or simple DMS with an
// optional N/S/E/W suffix (a small replacement for lat_lon_parser).
func parseLatLon(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty coordinate")
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f, nil
	}

	sign := 1.0
	upper := strings.ToUpper(s)
	for _, d := range []string{"N", "S", "E", "W"} {
		if strings.Contains(upper, d) {
			if d == "S" || d == "W" {
				sign = -1
			}
			upper = strings.ReplaceAll(upper, d, " ")
		}
	}
	// Replace DMS symbols with spaces and split into numeric components.
	repl := strings.NewReplacer("°", " ", "'", " ", "\"", " ", "′", " ", "″", " ", ":", " ")
	fields := strings.Fields(repl.Replace(upper))
	if len(fields) == 0 {
		return 0, fmt.Errorf("could not parse coordinate %q", s)
	}
	var deg, min, sec float64
	var err error
	if deg, err = strconv.ParseFloat(fields[0], 64); err != nil {
		return 0, fmt.Errorf("could not parse coordinate %q", s)
	}
	if len(fields) > 1 {
		min, _ = strconv.ParseFloat(fields[1], 64)
	}
	if len(fields) > 2 {
		sec, _ = strconv.ParseFloat(fields[2], 64)
	}
	if deg < 0 {
		sign = -1
		deg = -deg
	}
	return sign * (deg + min/60 + sec/3600), nil
}

func listThemes() {
	names, err := theme.List()
	if err != nil || len(names) == 0 {
		fmt.Println("No themes found.")
		return
	}
	fmt.Println("\nAvailable Themes:")
	fmt.Println(strings.Repeat("-", 60))
	sort.Strings(names)
	for _, name := range names {
		th, _ := theme.Get(name)
		fmt.Printf("  %s\n", name)
		if th.Name != "" {
			fmt.Printf("    %s\n", th.Name)
		}
		if th.Description != "" {
			fmt.Printf("    %s\n", th.Description)
		}
		fmt.Println()
	}
}

func printExamples() {
	fmt.Print(`
City Map Poster Generator
=========================

Usage:
  gomaptoposter --city <city> --country <country> [options]

Examples:
  gomaptoposter -c "New York" -C "USA" -t noir -d 12000
  gomaptoposter -c "Venice" -C "Italy" -t blueprint -d 4000
  gomaptoposter -c "Tokyo" -C "Japan" -t japanese_ink -d 15000
  gomaptoposter -c "Paris" -C "France" -t pastel_dream -d 10000
  gomaptoposter --gpx ride.gpx -t noir
  gomaptoposter --gpx run.gpx --display-city "Morning Run" --route-color "#00E5FF"
  gomaptoposter --list-themes

Options:
  --city, -c            City name (required unless --gpx)
  --country, -C         Country name (required unless --gpx)
  --gpx, -g             GPX file: the trace defines the map area and is overlaid
  --buffer              Margin in meters between the trace and the poster edge
                        (default: 12% of the trace extent, min 150m)
  --route-color         Hex color for the GPS trace (default: theme or #E63946)
  --route-width         GPS trace thickness: thin, medium, thick, xthick, or a
                        positive number (default: medium)
  --latitude, -lat      Override latitude center point
  --longitude, -long    Override longitude center point
  --country-label       Override country text displayed on poster
  --theme, -t           Theme name (default: terracotta)
  --all-themes          Generate posters for all themes
  --distance, -d        Map radius in meters (default: 18000)
  --width, -W           Image width in inches (default: 12, max: 20)
  --height, -H          Image height in inches (default: 16, max: 20)
  --list-themes         List all available themes
  --display-city, -dc   Custom display name for city (i18n)
  --display-country, -dC Custom display name for country (i18n)
  --font-family         Google Fonts family name (e.g. "Noto Sans JP")
  --format, -f          Output format: png, svg, or pdf (default: png)

Distance guide:
  4000-6000m   Small/dense cities (Venice, Amsterdam old center)
  8000-12000m  Medium cities, focused downtown (Paris, Barcelona)
  15000-20000m Large metros, full city view (Tokyo, Mumbai)

Generated posters are saved to the 'posters/' directory.
`)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
