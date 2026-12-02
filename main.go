// Command gomaptoposter generates minimalist city map posters. It is a Go port
// of the Python maptoposter (create_map_poster.py): geocode a city, fetch OSM
// roads/water/parks, and render a themed poster to PNG/SVG/PDF.
package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/paulmach/orb"

	"gomaptoposter/internal/config"
	"gomaptoposter/internal/fonts"
	"gomaptoposter/internal/geo"
	"gomaptoposter/internal/geocode"
	"gomaptoposter/internal/gpx"
	"gomaptoposter/internal/mark"
	"gomaptoposter/internal/osm"
	"gomaptoposter/internal/render"
	"gomaptoposter/internal/theme"
)

const postersDir = "posters"

type options struct {
	city          string
	country       string
	latitude      string
	longitude     string
	countryLabel  string
	theme         string
	allThemes     bool
	distance      int
	width         float64
	height        float64
	listThemes    bool
	displayCity   string
	displayCtry   string
	fontFamily    string
	format        string
	gpx           string
	buffer        float64
	routeColor    string
	routeWidth    string
	noCoastline   bool
	noRails       bool
	outputDir     string
	configFile    string
	configDir     string
	cacheDir      string
	createPaths   bool
	saveSettings  bool
	themesDir     string
	themeLocation string
	quality       float64
	noRecents     bool
	favorites     []string
	marksFile     string
	marks         []mark.Mark
	mirror        string
}

type action struct {
	kind, subcommand string
	args             []string
}

type mapData struct {
	roads  []osm.Road
	water  []orb.Polygon
	rivers []orb.LineString
	parks  []orb.Polygon
	rails  []osm.Rail
}

type mapDataFetcher interface {
	FetchRoads(geo.Point, float64) ([]osm.Road, error)
	FetchWater(geo.Point, float64) ([]orb.Polygon, error)
	FetchCoastline(geo.Point, float64) ([]orb.LineString, error)
	FetchRivers(geo.Point, float64) ([]orb.LineString, error)
	FetchParks(geo.Point, float64) ([]orb.Polygon, error)
	FetchRails(geo.Point, float64) ([]osm.Rail, error)
}

type osmMapDataFetcher struct{}

func (osmMapDataFetcher) FetchRoads(c geo.Point, d float64) ([]osm.Road, error) {
	return osm.FetchRoads(c, d)
}

func (osmMapDataFetcher) FetchWater(c geo.Point, d float64) ([]orb.Polygon, error) {
	return osm.FetchWater(c, d)
}

func (osmMapDataFetcher) FetchCoastline(c geo.Point, d float64) ([]orb.LineString, error) {
	return osm.FetchCoastline(c, d)
}

func (osmMapDataFetcher) FetchRivers(c geo.Point, d float64) ([]orb.LineString, error) {
	return osm.FetchRivers(c, d)
}

func (osmMapDataFetcher) FetchParks(c geo.Point, d float64) ([]orb.Polygon, error) {
	return osm.FetchParks(c, d)
}

func (osmMapDataFetcher) FetchRails(c geo.Point, d float64) ([]osm.Rail, error) {
	return osm.FetchRails(c, d)
}

var qualityValues = map[string]float64{
	"low":      150,
	"standard": 300,
	"high":     600,
	"ultra":    900,
}

func main() {
	commandName := os.Args[0]
	if len(os.Args) == 1 {
		printExamples(commandName)
		return
	}
	if os.Args[1] == "help" {
		if len(os.Args) == 2 {
			printExamples(commandName)
			return
		}
		if len(os.Args) != 3 {
			fmt.Println("Error: help accepts at most one command")
			os.Exit(1)
		}
		if err := printCommandHelp(os.Args[2], commandName); err != nil {
			fmt.Printf("Error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if isActionCommand(os.Args[1]) {
		kind := os.Args[1]
		if kind == "generate" {
			if len(os.Args) >= 3 && (isHelpToken(os.Args[2]) || os.Args[2] == "help" || containsHelp(os.Args[3:])) {
				if err := printCommandHelp(kind, commandName); err != nil {
					fmt.Printf("Error: %v\n", err)
					os.Exit(1)
				}
				return
			}
			// The remaining arguments use the normal poster-generation parser.
			os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
		} else {
			if len(os.Args) < 3 || isHelpToken(os.Args[2]) || os.Args[2] == "help" || containsHelp(os.Args[3:]) {
				if err := printCommandHelp(kind, commandName); err != nil {
					fmt.Printf("Error: %v\n", err)
					os.Exit(1)
				}
				return
			}
			if err := runAction(action{kind: kind, subcommand: os.Args[2], args: os.Args[3:]}); err != nil {
				fmt.Printf("Error: %v\n", err)
				os.Exit(1)
			}
			return
		}
	}
	opts, explicit, err := parseArgsMeta(os.Args[1:])
	if err != nil {
		fmt.Printf("Error: %v\n\n", err)
		printExamples(commandName)
		os.Exit(1)
	}
	settingsPath, dataDir, settingsExplicit, err := config.Paths(opts.configFile, opts.configDir)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	if settingsExplicit {
		if _, statErr := os.Stat(settingsPath); os.IsNotExist(statErr) && !opts.createPaths {
			if _, parentErr := os.Stat(filepath.Dir(settingsPath)); os.IsNotExist(parentErr) || !opts.saveSettings {
				fmt.Printf("Error: settings path %s does not exist (use --create)\n", settingsPath)
				os.Exit(1)
			}
		}
	}
	loaded, found, err := config.Load(settingsPath, settingsExplicit)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	if found {
		applySettings(&opts, loaded, explicit)
	}
	if opts.saveSettings {
		if err := config.Save(settingsPath, settingsFromOptions(opts), opts.createPaths || !settingsExplicit); err != nil {
			fmt.Printf("Error saving settings: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Settings saved to %s\n", settingsPath)
		if opts.city == "" && opts.gpx == "" {
			return
		}
	}

	resolver := makeResolver(opts, settingsPath, dataDir)
	if opts.listThemes {
		listThemes(resolver)
		return
	}

	// In GPX mode the trace drives the map area, so city/country are optional
	// (used only as labels). Otherwise both are required.
	if opts.gpx == "" && (opts.city == "" || opts.country == "") {
		fmt.Println("Error: --city and --country are required (or pass --gpx <file>).")
		fmt.Println()
		printExamples(commandName)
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
	if err := validateOutputDir(opts.outputDir); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	var cacheDir string
	if opts.cacheDir != "" {
		cacheDir = opts.cacheDir
	} else if os.Getenv("GOMAPTOPOSTER_CACHE_DIR") != "" {
		cacheDir = os.Getenv("GOMAPTOPOSTER_CACHE_DIR")
	}
	if cacheDir, err = validateCacheDir(cacheDir, opts.createPaths); err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
	if cacheDir != "" {
		opts.cacheDir = cacheDir
	}
	available, err := resolver.List()
	if err != nil || len(available) == 0 {
		fmt.Println("No themes found.")
		os.Exit(1)
	}

	var themesToGen []theme.Ref
	if opts.allThemes {
		themesToGen, err = resolver.ListAll()
		if err != nil {
			fmt.Printf("Error listing themes: %v\n", err)
			os.Exit(1)
		}
	} else {
		requested, sourceErr := sourceFromString(opts.themeLocation)
		if sourceErr != nil {
			fmt.Printf("Error: %v\n", sourceErr)
			os.Exit(1)
		}
		ref, findErr := resolver.Find(opts.theme, requested)
		if findErr != nil {
			fmt.Printf("Error: Theme '%s' not found.\n", opts.theme)
			names := make([]string, len(available))
			for i := range available {
				names[i] = available[i].Name
			}
			fmt.Printf("Available themes: %s\n", strings.Join(names, ", "))
			os.Exit(1)
		}
		themesToGen = []theme.Ref{ref}
	}

	fmt.Println(strings.Repeat("=", 50))
	fmt.Println("City Map Poster Generator")
	fmt.Println(strings.Repeat("=", 50))

	if err := run(opts, themesToGen, settingsPath, opts.createPaths || !settingsExplicit); err != nil {
		fmt.Printf("\n✗ Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n" + strings.Repeat("=", 50))
	fmt.Println("✓ Poster generation complete!")
	fmt.Println(strings.Repeat("=", 50))
}

func fetchMapData(opts options, center geo.Point, fetchDist, halfX, halfY float64, fetcher mapDataFetcher) (mapData, error) {
	var data mapData
	fmt.Printf("\nGenerating map (center %.4f, %.4f)...\n", center.Lat, center.Lon)
	fmt.Println("Downloading street network...")
	var err error
	data.roads, err = fetcher.FetchRoads(center, fetchDist)
	if err != nil {
		return mapData{}, fmt.Errorf("failed to retrieve street network: %w", err)
	}
	if len(data.roads) == 0 {
		return mapData{}, fmt.Errorf("no street network data returned")
	}

	fmt.Println("Downloading water features...")
	data.water, err = fetcher.FetchWater(center, fetchDist)
	if err != nil {
		fmt.Printf("⚠ water fetch failed: %v\n", err)
		data.water = nil
	}
	if !opts.noCoastline {
		fmt.Println("Downloading coastline data...")
		coastlines, fetchErr := fetcher.FetchCoastline(center, fetchDist)
		if fetchErr != nil {
			fmt.Printf("⚠ coastline fetch failed: %v\n", fetchErr)
			coastlines = nil
		}
		coastalWater := osm.CoastalWater(center, halfX, halfY, coastlines)
		if len(coastalWater) > 0 {
			data.water = append(coastalWater, data.water...)
		}
	}

	fmt.Println("Downloading rivers...")
	data.rivers, err = fetcher.FetchRivers(center, fetchDist)
	if err != nil {
		fmt.Printf("⚠ river fetch failed: %v\n", err)
		data.rivers = nil
	}
	fmt.Println("Downloading parks/green spaces...")
	data.parks, err = fetcher.FetchParks(center, fetchDist)
	if err != nil {
		fmt.Printf("⚠ parks fetch failed: %v\n", err)
		data.parks = nil
	}
	if !opts.noRails {
		fmt.Println("Downloading rails...")
		data.rails, err = fetcher.FetchRails(center, fetchDist)
		if err != nil {
			fmt.Printf("⚠ rails fetch failed: %v\n", err)
			data.rails = nil
		}
		if len(data.rails) == 0 {
			fmt.Println(" no rails data returned")
		}
	}
	return data, nil
}

func run(opts options, themesToGen []theme.Ref, settingsPath string, createRecents bool) error {
	fileMarks := []mark.Mark(nil)
	var err error
	if opts.marksFile != "" {
		fileMarks, err = mark.LoadCSV(opts.marksFile)
		if err != nil {
			return err
		}
	}
	marks := mark.Combine(opts.marks, fileMarks)
	themes := make([]theme.Theme, len(themesToGen))
	for i, ref := range themesToGen {
		themes[i] = ref.Theme
	}
	if err := render.ValidateMarks(marks, themes); err != nil {
		return err
	}

	// Resolve fonts (Roboto or a Google Fonts family).
	faces, err := fonts.Load(opts.fontFamily)
	if err != nil {
		return fmt.Errorf("loading fonts: %w", err)
	}
	markFaces := map[string]*fonts.Faces{}
	for _, m := range marks {
		if m.NameFont == "" {
			continue
		}
		if _, ok := markFaces[m.NameFont]; ok {
			continue
		}
		loaded, err := fonts.LoadStrict(m.NameFont)
		if err != nil {
			return fmt.Errorf("loading mark font %q: %w", m.NameFont, err)
		}
		markFaces[m.NameFont] = loaded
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

	osm.SetCacheDir(opts.cacheDir)

	// Fetch OSM data once (independent of theme); cache makes reruns instant.
	data, err := fetchMapData(opts, center, fetchDist, halfX, halfY, osmMapDataFetcher{})
	if err != nil {
		return err
	}
	roads, water, rivers, parks, rails := data.roads, data.water, data.rivers, data.parks, data.rails

	fmt.Println("✓ All data retrieved successfully!")

	// Labels: explicit overrides win; in GPX mode fall back to the trace name.
	displayCity := firstNonEmpty(opts.displayCity, opts.city, gpxName)
	displayCtry := firstNonEmpty(opts.displayCtry, opts.countryLabel, opts.country)

	nameCounts := map[string]int{}
	for _, ref := range themesToGen {
		nameCounts[ref.Name]++
	}
	for _, ref := range themesToGen {
		name := ref.Name
		th := ref.Theme
		fmt.Printf("✓ Loaded theme: %s\n", th.Name)

		fileTheme := name
		if nameCounts[name] > 1 {
			fileTheme += "_" + string(ref.Source)
		}
		out := outputFilename(opts.outputDir, firstNonEmpty(opts.city, displayCity), fileTheme, opts.format)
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
			Quality:      opts.quality,
			Marks:        marks,
			MarkFaces:    markFaces,
			Theme:        th,
			Faces:        faces,
			RouteColor:   opts.routeColor,
			RouteWidthPt: routeWidthPt,
			OutputFile:   out,
			Format:       opts.format,
		}

		if err := render.Poster(params, roads, water, parks, rivers, rails, route); err != nil {
			return fmt.Errorf("rendering %s: %w", name, err)
		}
		fmt.Printf("✓ Done! Poster saved as %s\n", out)
	}
	if err := recordRecentUsage(marks, center, settingsPath, opts.noRecents, createRecents); err != nil {
		return err
	}
	return nil
}

func recordRecentUsage(marks []mark.Mark, center geo.Point, settingsPath string, noRecents, create bool) error {
	if noRecents || len(marks) == 0 {
		return nil
	}
	usages := make([]mark.Usage, 0, len(marks))
	seen := map[string]bool{}
	for _, m := range marks {
		lat, lon := m.Lat, m.Lon
		if m.Center {
			lat, lon = center.Lat, center.Lon
		}
		symbol, err := mark.Lookup(m.Symbol)
		if err != nil {
			return err
		}
		key := symbol.Argument + ":" + mark.CoordinateKey(lat, lon)
		if !seen[key] {
			usages = append(usages, mark.Usage{Symbol: symbol.Argument, Lat: lat, Lon: lon})
			seen[key] = true
		}
	}
	recentPath := filepath.Join(filepath.Dir(settingsPath), "recents.json")
	store, err := mark.LoadRecents(recentPath)
	if err != nil {
		return err
	}
	store.Record(usages, time.Now())
	return store.Save(recentPath, create)
}

func outputFilename(dir, city, themeName, format string) string {
	if dir == "" {
		dir = postersDir
	}
	timestamp := time.Now().Format("20060102_150405")
	slug := strings.ToLower(strings.ReplaceAll(city, " ", "_"))
	name := fmt.Sprintf("%s_%s_%s.%s", slug, themeName, timestamp, strings.ToLower(format))
	return filepath.Join(dir, name)
}

// --- argument parsing (exact parity with the Python argparse, incl. multi-char
// short flags like -lat/-long/-dc/-dC) ---

func parseArgs(args []string) (options, error) {
	opts, _, err := parseArgsMeta(args)
	return opts, err
}

func parseArgsMeta(args []string) (options, map[string]bool, error) {
	opts := options{
		theme:    "terracotta",
		distance: 18000,
		width:    12,
		height:   16,
		format:   "png",
		quality:  300,
		mirror:   "default",
	}
	explicit := map[string]bool{}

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
		"--route-color":    &opts.routeColor,
		"--route-width":    &opts.routeWidth,
		"--output-dir":     &opts.outputDir,
		"--cache-dir":      &opts.cacheDir,
		"--config-file":    &opts.configFile,
		"--config-dir":     &opts.configDir,
		"--themes-dir":     &opts.themesDir,
		"--theme-location": &opts.themeLocation,
		"--marks-file":     &opts.marksFile,
		"--mirror":         &opts.mirror,
	}
	boolFlags := map[string]*bool{
		"--all-themes": &opts.allThemes, "--All-themes": &opts.allThemes,
		"--list-themes":   &opts.listThemes,
		"--no-coastline":  &opts.noCoastline,
		"--no-rails":      &opts.noRails,
		"--create":        &opts.createPaths,
		"--save-settings": &opts.saveSettings,
		"--no-recents":    &opts.noRecents,
		"--help":          nil, "-h": nil,
	}

	for i := 0; i < len(args); i++ {
		tok := args[i]
		key, inlineVal, hasInline := tok, "", false
		if eq := strings.IndexByte(tok, '='); eq >= 0 && strings.HasPrefix(tok, "-") {
			key, inlineVal, hasInline = tok[:eq], tok[eq+1:], true
		}
		if strings.HasPrefix(key, "-") {
			explicit[key] = true
		}

		// Help.
		if key == "--help" || key == "-h" {
			printExamples(executableName())
			os.Exit(0)
		}

		if p, ok := boolFlags[key]; ok {
			if p != nil {
				*p = true
			}
			continue
		}

		switch key {
		case "--mark":
			start := i + 1
			for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
			}
			if i < start {
				return opts, explicit, fmt.Errorf("flag --mark requires coordinates or center")
			}
			m, err := mark.ParseCLI(args[start : i+1])
			if err != nil {
				return opts, explicit, err
			}
			opts.marks = append(opts.marks, m)
			continue
		case "--distance", "-d":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, explicit, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return opts, explicit, fmt.Errorf("invalid distance %q", v)
			}
			opts.distance = n
			continue
		case "--width", "-W":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, explicit, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return opts, explicit, fmt.Errorf("invalid width %q", v)
			}
			opts.width = f
			continue
		case "--height", "-H":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, explicit, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return opts, explicit, fmt.Errorf("invalid height %q", v)
			}
			opts.height = f
			continue
		case "--quality", "-q":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, explicit, err
			}
			if qual, ok := qualityValues[v]; ok {
				opts.quality = qual
			} else {
				return opts, explicit, fmt.Errorf("invalid quality %s", v)
			}
			continue
		case "--buffer":
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, explicit, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return opts, explicit, fmt.Errorf("invalid buffer %q", v)
			}
			opts.buffer = f
			continue
		}

		if p, ok := strSetters[key]; ok {
			v, err := nextValue(args, &i, key, inlineVal, hasInline)
			if err != nil {
				return opts, explicit, err
			}
			*p = v
			continue
		}

		return opts, explicit, fmt.Errorf("unknown argument: %s", tok)
	}

	if opts.format != "png" && opts.format != "svg" && opts.format != "pdf" {
		return opts, explicit, fmt.Errorf("invalid format %q (choose png, svg, or pdf)", opts.format)
	}

	if opts.mirror != "" {
		err := osm.SetMirror(opts.mirror)
		if err != nil {
			return opts, explicit, err
		}
	}

	return opts, explicit, nil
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

func flagSet(explicit map[string]bool, keys ...string) bool {
	for _, key := range keys {
		if explicit[key] {
			return true
		}
	}
	return false
}

func applySettings(o *options, s config.Settings, explicit map[string]bool) {
	if !flagSet(explicit, "--city", "-c") {
		o.city = s.City
	}
	if !flagSet(explicit, "--country", "-C") {
		o.country = s.Country
	}
	if !flagSet(explicit, "--latitude", "-lat") {
		o.latitude = s.Latitude
	}
	if !flagSet(explicit, "--longitude", "-long") {
		o.longitude = s.Longitude
	}
	if !flagSet(explicit, "--country-label") {
		o.countryLabel = s.CountryLabel
	}
	if !flagSet(explicit, "--theme", "-t") && s.Theme != "" {
		o.theme = s.Theme
	}
	if !flagSet(explicit, "--all-themes") {
		o.allThemes = s.AllThemes
	}
	if !flagSet(explicit, "--distance", "-d") && s.Distance != 0 {
		o.distance = s.Distance
	}
	if !flagSet(explicit, "--width", "-W") && s.Width != 0 {
		o.width = s.Width
	}
	if !flagSet(explicit, "--height", "-H") && s.Height != 0 {
		o.height = s.Height
	}
	if !flagSet(explicit, "--quality", "-q") && s.Quality != 0 {
		o.quality = s.Quality
	}

	if !flagSet(explicit, "--display-city", "-dc") {
		o.displayCity = s.DisplayCity
	}
	if !flagSet(explicit, "--display-country", "-dC") {
		o.displayCtry = s.DisplayCtry
	}
	if !flagSet(explicit, "--font-family") {
		o.fontFamily = s.FontFamily
	}
	if !flagSet(explicit, "--format", "-f") && s.Format != "" {
		o.format = s.Format
	}
	if !flagSet(explicit, "--gpx", "-g") {
		o.gpx = s.GPX
	}
	if !flagSet(explicit, "--buffer") && s.Buffer != 0 {
		o.buffer = s.Buffer
	}
	if !flagSet(explicit, "--route-color") {
		o.routeColor = s.RouteColor
	}
	if !flagSet(explicit, "--route-width") {
		o.routeWidth = s.RouteWidth
	}
	if !flagSet(explicit, "--output-dir") {
		o.outputDir = s.OutputDir
	}
	if !flagSet(explicit, "--cache-dir") {
		o.cacheDir = s.CacheDir
	}
	if !flagSet(explicit, "--mirror") {
		o.mirror = s.Mirror
	}

	o.favorites = append([]string(nil), s.FavoriteSymbols...)
}

func settingsFromOptions(o options) config.Settings {
	return config.Settings{
		City:            o.city,
		Country:         o.country,
		Latitude:        o.latitude,
		Longitude:       o.longitude,
		CountryLabel:    o.countryLabel,
		Theme:           o.theme,
		AllThemes:       o.allThemes,
		Distance:        o.distance,
		Width:           o.width,
		Height:          o.height,
		Quality:         o.quality,
		DisplayCity:     o.displayCity,
		DisplayCtry:     o.displayCtry,
		FontFamily:      o.fontFamily,
		Format:          o.format,
		GPX:             o.gpx,
		Buffer:          o.buffer,
		RouteColor:      o.routeColor,
		RouteWidth:      o.routeWidth,
		OutputDir:       o.outputDir,
		CacheDir:        o.cacheDir,
		Mirror:          o.mirror,
		FavoriteSymbols: append([]string(nil), o.favorites...),
	}
}

func makeResolver(o options, settingsPath, dataDir string) theme.Resolver {
	settingsThemes := ""
	if o.configDir != "" || os.Getenv("GOMAPTOPOSTER_CONFIG_DIR") != "" {
		settingsThemes = filepath.Join(filepath.Dir(settingsPath), "themes")
	}
	return theme.Resolver{CLI: o.themesDir, Settings: settingsThemes, Current: "themes", OS: filepath.Join(dataDir, "themes")}
}

func validateOutputDir(dir string) error {
	if dir == "" {
		return os.MkdirAll(postersDir, 0o755)
	}
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("output directory %s: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("output path %s is not a directory", dir)
	}
	test, err := os.CreateTemp(dir, ".gomaptoposter-write-test-*")
	if err != nil {
		return fmt.Errorf("output directory %s is not writable: %w", dir, err)
	}
	name := test.Name()
	test.Close()
	_ = os.Remove(name)
	return nil
}

func validateCacheDir(dir string, createDir bool) (string, error) {
	if dir == "" {
		// not set. Use "Application Dir"
		baseDir, err := config.DataDir()
		if err != nil {
			return "", err
		}
		cacheDir := filepath.Join(baseDir, "cache")
		return cacheDir, os.MkdirAll(cacheDir, 0o755)
	}
	if info, err := os.Stat(dir); os.IsNotExist(err) {
		if !createDir {
			return "", fmt.Errorf("output directory %s: %w", dir, err)
		} else {
			return dir, os.Mkdir(dir, 0o755)
		}
	} else {
		if err != nil {
			return "", fmt.Errorf("output directory %s: %w", dir, err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("output path %s is not a directory", dir)
		}
		test, err := os.CreateTemp(dir, ".gomaptoposter-write-test-*")
		if err != nil {
			return "", fmt.Errorf("output directory %s is not writable: %w", dir, err)
		}
		name := test.Name()
		test.Close()
		_ = os.Remove(name)
	}
	return dir, nil
}

func executableName() string {
	if len(os.Args) == 0 || os.Args[0] == "" {
		return "gomaptoposter"
	}
	return os.Args[0]
}

func isActionCommand(s string) bool {
	switch s {
	case "generate", "theme", "font", "mark", "settings":
		return true
	default:
		return false
	}
}

func isHelpToken(s string) bool {
	return s == "-h" || s == "--help"
}

func containsHelp(args []string) bool {
	for _, arg := range args {
		if isHelpToken(arg) {
			return true
		}
	}
	return false
}

func printCommandHelp(kind, command string) error {
	switch kind {
	case "generate":
		fmt.Printf(`
Usage:
  %[1]s generate --city <city> --country <country> [options]
  %[1]s generate --gpx <file> [options]

Examples:
  %[1]s generate -c "New York" -C "USA" -t noir -d 12000
  %[1]s generate --gpx ride.gpx -t noir
  %[1]s generate --gpx run.gpx --route-color "#00E5FF" --route-width thick

Options:
  --city, -c             City name (required unless --gpx)
  --country, -C          Country name (required unless --gpx)
  --gpx, -g              GPX file; the trace defines the map area
  --mark                 Add a repeatable map mark
  --marks-file           CSV file of map marks
  --buffer               Route margin in meters (default: automatic)
  --route-color          GPS trace color (default: theme or #E63946)
  --route-width          Trace thickness: thin, medium, thick, xthick, or a number
  --no-coastline         Do not process coastline data to fill in large bodies of water
  --no-rails             Do not include rail(way) information
  --mirror               Specify OSM Overpass Mirror to use
  --latitude, -lat       Override latitude center point
  --longitude, -long     Override longitude center point
  --country-label        Override country text displayed on the poster
  --theme, -t            Theme filename stem (default: terracotta)
  --all-themes           Generate posters for all themes
  --distance, -d         Map radius in meters (default: 18000)
  --width, -W            Image width in inches (default: 12, maximum: 20)
  --height, -H           Image height in inches (default: 16, maximum: 20)
  --quality, -q          PNG quality: low, standard, high, or ultra
  --display-city, -dc    Custom display name for the city
  --display-country, -dC Custom display name for the country
  --font-family          Google Fonts family name
  --format, -f           Output format: png, svg, or pdf (default: png)
  --output-dir           Existing writable poster output directory
  --config-file          Settings JSON file
  --config-dir           Settings directory containing config.json
  --themes-dir           Additional custom theme directory
  --theme-location       Theme source: cli, settings, current, os, or default
  --save-settings        Save effective settings before generation
  --create               Create explicitly selected settings/theme paths
  --no-recents           Do not record symbols used by this generation
  --help, -h             Show this help

Notes:
  Distance guide:
    4000-6000m   Small/dense cities (Venice, Amsterdam old center)
    8000-12000m  Medium cities, focused downtown (Paris, Barcelona)
    15000-20000m Large metros, full city view (Tokyo, Mumbai)

  Mirrors:
    default:         Main Instance (FOSSGIS)
    fossgis:         Main Instance (FOSSGIS)
    coffee:          Private.Coffee,
    mail_ru:         VK Maps (mail.ru)
    vk_maps:         VK Maps (mail.ru)
    europe:          Dresel Europe Data
    north_america:   Dresel North America Data,
    central_america: Dresel Central America Data,
    south_america:   Dresel South America Data,
    asia:            Dresel Asia Data,
    africa:          Dresel Africa Data,
    oceania:         Dresel Oceania Data,

  Generated posters are saved to the 'posters/' directory unless told otherwise.

  The legacy flag-only form remains supported: %[1]s --city <city> --country <country>
  Use --gpx instead of --city and --country when generating from a route.
`, command)
	case "theme":
		fmt.Printf(`
Usage:
  %[1]s theme list [options]
  %[1]s theme add <file-or-directory>... [options]
  %[1]s theme export <name> [options]

Examples:
  %[1]s theme list
  %[1]s theme add --create custom-theme.json
  %[1]s theme export noir > noir.json

Options:
  --config-file FILE      Settings JSON file
  --config-dir DIR        Settings directory containing config.json
  --themes-dir DIR        Additional custom theme directory
  --help, -h              Show this help
  theme add:
    --overwrite             Replace an existing theme and retain a backup
    --create                Create a missing destination directory
    --keep-filename         Keep each source filename unchanged; warn on suspect characters
  theme export:
    --output FILE           Write JSON to a new file instead of stdout
    --theme-location SOURCE Restrict lookup to cli, settings, current, os, or default

Notes:
  theme export refuses to overwrite an existing output file.
`, command)
	case "font":
		fmt.Printf(`
Usage:
  %[1]s font list [options]

Examples:
  %[1]s font list
  %[1]s font list --search "Roboto"

Options:
  --search TEXT            Filter by font family or filename
  --help, -h               Show this help

Notes:
  Font searches are case-insensitive and inspect both family names and filenames.
`, command)
	case "mark":
		fmt.Printf(`
Usage:
  %[1]s mark list [options]
  %[1]s mark favorite add <symbol>... [options]
  %[1]s mark favorite remove <symbol>... [options]

Examples:
  %[1]s mark list --search arrow
  %[1]s mark list --favorites --format markdown
  %[1]s mark favorite add star-circle asterisk-8 --create
  %[1]s mark favorite remove star-circle

Options:
  --config-file FILE      Settings JSON file
  --config-dir DIR        Settings directory containing config.json
  --help, -h              Show this help
  mark list:
    --search TEXT           Search name, description, argument, or groups
    --name TEXT             Filter by symbol name
    --description TEXT      Filter by description
    --argument TEXT         Filter by argument or alternate argument
    --group TEXT            Filter by group
    --favorites             Show only favorite symbols
    --recents               Show only recently used symbols
    --sort SORT             Sort recents: count-desc, count-asc, recent-desc,
                            recent-asc, used-desc, or used-asc
    --extended              Include favorite and recent usage columns
    --no-extended           Suppress extended columns
    --format FORMAT         Output format: table, csv, or markdown
  mark favorite add/remove:
    <symbol>...             One or more symbol names or aliases
    --create                Create a missing settings directory

Notes:
  Favorite and recent lists enable extended columns automatically.
  Use --no-extended to suppress those columns.
`, command)
	case "settings":
		fmt.Printf(`
Usage:
  %[1]s settings save [generation options]
  %[1]s settings show [options]
  %[1]s settings export [options]
  %[1]s settings delete <item>... [options]

Examples:
  %[1]s settings save --city "Paris" --country "France" --create
  %[1]s settings show
  %[1]s settings export --output settings.json
  %[1]s settings delete distance width

Options:
  --config-file FILE       Settings JSON file
  --config-dir DIR         Settings directory containing config.json
  --help, -h               Show this help
  settings save:
    Generation options       Accepts the same options as %[1]s generate
    --create                 Create a missing settings directory
  settings show:
  settings export:
    --output FILE            Write JSON to a new file instead of stdout
    --overwrite              Permit replacing an existing output file
  settings delete:
    <item>...                Saved setting names, such as distance or font-family

Notes:
  show, export, and delete require an existing settings file.
  Delete items by their CLI names, including distance, font-family, all-themes,
  and favorite-symbols.
`, command)
	default:
		return fmt.Errorf("unknown help topic %q", kind)
	}
	return nil
}

func runAction(a action) error {
	switch a.kind {
	case "font":
		if a.subcommand != "list" {
			return fmt.Errorf("unknown font command %q", a.subcommand)
		}
		search := ""
		for i := 0; i < len(a.args); i++ {
			if a.args[i] == "--search" && i+1 < len(a.args) {
				search = a.args[i+1]
				i++
				continue
			}
			return fmt.Errorf("unknown font list argument %q", a.args[i])
		}
		fontsFound, err := fonts.ListLocal()
		if err != nil {
			return err
		}
		search = strings.ToLower(search)
		for _, f := range fontsFound {
			if search != "" && !strings.Contains(strings.ToLower(f.Family), search) && !strings.Contains(strings.ToLower(filepath.Base(f.Path)), search) {
				continue
			}
			fmt.Printf("%s\t%s\n", f.Family, f.Path)
		}
		return nil
	case "mark":
		switch a.subcommand {
		case "list":
			return listMarks(a.args)
		case "favorite":
			return favoriteMarks(a.args)
		default:
			return fmt.Errorf("unknown mark command %q", a.subcommand)
		}
	case "theme":
		switch a.subcommand {
		case "list":
			return listThemesAction(a.args)
		case "add":
			return addThemes(a.args)
		case "export":
			return exportTheme(a.args)
		default:
			return fmt.Errorf("unknown theme command %q", a.subcommand)
		}
	case "settings":
		switch a.subcommand {
		case "save":
			return saveSettingsAction(a.args)
		case "show":
			return showSettingsAction(a.args)
		case "export":
			return exportSettingsAction(a.args)
		case "delete":
			return deleteSettingsAction(a.args)
		default:
			return fmt.Errorf("unknown settings command %q", a.subcommand)
		}
	default:
		return fmt.Errorf("unknown command %q", a.kind)
	}
}

func listThemesAction(args []string) error {
	o, err := parseThemeAction(args)
	if err != nil {
		return err
	}
	if len(o.inputs) != 0 {
		return fmt.Errorf("theme list does not accept positional arguments")
	}
	path, dataDir, _, err := config.Paths(o.configFile, o.configDir)
	if err != nil {
		return err
	}
	r := theme.Resolver{CLI: o.dir, Current: "themes", OS: filepath.Join(dataDir, "themes")}
	if o.configDir != "" || os.Getenv("GOMAPTOPOSTER_CONFIG_DIR") != "" {
		r.Settings = filepath.Join(filepath.Dir(path), "themes")
	}
	listThemes(r)
	return nil
}

type settingsActionOptions struct {
	configFile, configDir, output string
	overwrite                     bool
	inputs                        []string
}

func parseSettingsActionArgs(args []string, allowOutput, allowInputs bool) (settingsActionOptions, error) {
	o := settingsActionOptions{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			if !allowInputs {
				return o, fmt.Errorf("unexpected settings argument %q", arg)
			}
			o.inputs = append(o.inputs, arg)
			continue
		}
		key, inline, hasInline := arg, "", false
		if eq := strings.IndexByte(arg, '='); eq >= 0 {
			key, inline, hasInline = arg[:eq], arg[eq+1:], true
		}
		switch key {
		case "--config-file", "--config-dir":
			value := inline
			if !hasInline {
				if i+1 >= len(args) {
					return o, fmt.Errorf("flag %s requires a value", key)
				}
				i++
				value = args[i]
			}
			if key == "--config-file" {
				o.configFile = value
			} else {
				o.configDir = value
			}
		case "--output":
			if !allowOutput {
				return o, fmt.Errorf("unknown settings argument %q", arg)
			}
			value := inline
			if !hasInline {
				if i+1 >= len(args) {
					return o, fmt.Errorf("flag %s requires a value", key)
				}
				i++
				value = args[i]
			}
			o.output = value
		case "--overwrite":
			if !allowOutput {
				return o, fmt.Errorf("unknown settings argument %q", arg)
			}
			o.overwrite = true
		default:
			return o, fmt.Errorf("unknown settings argument %q", arg)
		}
	}
	return o, nil
}

func saveSettingsAction(args []string) error {
	opts, explicit, err := parseArgsMeta(args)
	if err != nil {
		return err
	}
	path, _, settingsExplicit, err := config.Paths(opts.configFile, opts.configDir)
	if err != nil {
		return err
	}
	loaded, found, err := config.Load(path, settingsExplicit)
	if err != nil {
		return err
	}
	if found {
		applySettings(&opts, loaded, explicit)
	}
	if err := config.Save(path, settingsFromOptions(opts), opts.createPaths || !settingsExplicit); err != nil {
		return err
	}
	fmt.Printf("Settings saved to %s\n", path)
	return nil
}

func loadSavedSettings(configFile, configDir string) (config.Settings, string, error) {
	path, _, explicit, err := config.Paths(configFile, configDir)
	if err != nil {
		return config.Settings{}, "", err
	}
	settings, found, err := config.Load(path, explicit)
	if err != nil {
		return config.Settings{}, "", err
	}
	if !found {
		return config.Settings{}, "", fmt.Errorf("settings file %s does not exist", path)
	}
	return settings, path, nil
}

type settingsField struct {
	name    string
	flag    string
	boolean bool
	value   func(config.Settings) string
}

func settingsFields() []settingsField {
	return []settingsField{
		{name: "city", flag: "--city", value: func(s config.Settings) string { return s.City }},
		{name: "country", flag: "--country", value: func(s config.Settings) string { return s.Country }},
		{name: "latitude", flag: "--latitude", value: func(s config.Settings) string { return s.Latitude }},
		{name: "longitude", flag: "--longitude", value: func(s config.Settings) string { return s.Longitude }},
		{name: "country-label", flag: "--country-label", value: func(s config.Settings) string { return s.CountryLabel }},
		{name: "theme", flag: "--theme", value: func(s config.Settings) string { return s.Theme }},
		{name: "all-themes", flag: "--all-themes", boolean: true, value: func(s config.Settings) string {
			if s.AllThemes {
				return "true"
			}
			return ""
		}},
		{name: "distance", flag: "--distance", value: func(s config.Settings) string {
			if s.Distance == 0 {
				return ""
			}
			return strconv.Itoa(s.Distance)
		}},
		{name: "width", flag: "--width", value: func(s config.Settings) string {
			if s.Width == 0 {
				return ""
			}
			return strconv.FormatFloat(s.Width, 'g', -1, 64)
		}},
		{name: "height", flag: "--height", value: func(s config.Settings) string {
			if s.Height == 0 {
				return ""
			}
			return strconv.FormatFloat(s.Height, 'g', -1, 64)
		}},
		{name: "quality", flag: "--quality", value: func(s config.Settings) string {
			if s.Quality == 0 {
				return ""
			}
			for name, value := range qualityValues {
				if s.Quality == value {
					return name
				}
			}
			return strconv.FormatFloat(s.Quality, 'g', -1, 64)
		}},
		{name: "display-city", flag: "--display-city", value: func(s config.Settings) string { return s.DisplayCity }},
		{name: "display-country", flag: "--display-country", value: func(s config.Settings) string { return s.DisplayCtry }},
		{name: "font-family", flag: "--font-family", value: func(s config.Settings) string { return s.FontFamily }},
		{name: "format", flag: "--format", value: func(s config.Settings) string { return s.Format }},
		{name: "gpx", flag: "--gpx", value: func(s config.Settings) string { return s.GPX }},
		{name: "buffer", flag: "--buffer", value: func(s config.Settings) string {
			if s.Buffer == 0 {
				return ""
			}
			return strconv.FormatFloat(s.Buffer, 'g', -1, 64)
		}},
		{name: "route-color", flag: "--route-color", value: func(s config.Settings) string { return s.RouteColor }},
		{name: "route-width", flag: "--route-width", value: func(s config.Settings) string { return s.RouteWidth }},
		{name: "cache-dir", flag: "--cache-dir", value: func(s config.Settings) string { return s.CacheDir }},
		{name: "mirror", flag: "--mirror", value: func(s config.Settings) string { return s.Mirror }},
		{name: "output-dir", flag: "--output-dir", value: func(s config.Settings) string { return s.OutputDir }},
		{name: "favorite-symbols", value: func(s config.Settings) string { return strings.Join(s.FavoriteSymbols, ", ") }},
	}
}

func showSettingsAction(args []string) error {
	o, err := parseSettingsActionArgs(args, false, false)
	if err != nil {
		return err
	}
	settings, _, err := loadSavedSettings(o.configFile, o.configDir)
	if err != nil {
		return err
	}
	fmt.Println("Saved settings:")
	printed := false
	for _, field := range settingsFields() {
		if value := field.value(settings); value != "" {
			fmt.Printf("  %-18s %s\n", field.name, value)
			printed = true
		}
	}
	if !printed {
		fmt.Println("  (none)")
	}
	fmt.Println()
	fmt.Printf("Command:\n  %s\n", settingsCommand(settings, executableName()))
	return nil
}

func settingsCommand(settings config.Settings, command string) string {
	parts := []string{command}
	for _, field := range settingsFields() {
		value := field.value(settings)
		if value == "" || field.flag == "" {
			continue
		}
		parts = append(parts, field.flag)
		if !field.boolean {
			parts = append(parts, shellQuote(value))
		}
	}
	return strings.Join(parts, " ")
}

func shellQuote(value string) string {
	if value != "" && strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && strings.ContainsRune("._/-:", r)
	}) == -1 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func exportSettingsAction(args []string) error {
	o, err := parseSettingsActionArgs(args, true, false)
	if err != nil {
		return err
	}
	settings, _, err := loadSavedSettings(o.configFile, o.configDir)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if o.output == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	if _, err := os.Stat(o.output); err == nil && !o.overwrite {
		return fmt.Errorf("refusing to overwrite %s (use --overwrite)", o.output)
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(o.output, data, 0o644)
}

func deleteSettingsAction(args []string) error {
	o, err := parseSettingsActionArgs(args, false, true)
	if err != nil {
		return err
	}
	if len(o.inputs) == 0 {
		return fmt.Errorf("settings delete requires at least one item")
	}
	settings, path, err := loadSavedSettings(o.configFile, o.configDir)
	if err != nil {
		return err
	}
	for _, item := range o.inputs {
		if !clearSetting(&settings, item) {
			return fmt.Errorf("unknown settings item %q", item)
		}
	}
	if err := config.Save(path, settings, false); err != nil {
		return err
	}
	fmt.Printf("Settings updated at %s\n", path)
	return nil
}

func clearSetting(settings *config.Settings, item string) bool {
	name := strings.TrimLeft(item, "-")
	name = strings.ReplaceAll(name, "_", "-")
	switch name {
	case "city":
		settings.City = ""
	case "country":
		settings.Country = ""
	case "latitude":
		settings.Latitude = ""
	case "longitude":
		settings.Longitude = ""
	case "country-label":
		settings.CountryLabel = ""
	case "theme":
		settings.Theme = ""
	case "all-themes":
		settings.AllThemes = false
	case "distance", "d":
		settings.Distance = 0
	case "width":
		settings.Width = 0
	case "height":
		settings.Height = 0
	case "quality":
		settings.Quality = 0
	case "display-city":
		settings.DisplayCity = ""
	case "display-country":
		settings.DisplayCtry = ""
	case "font-family":
		settings.FontFamily = ""
	case "format":
		settings.Format = ""
	case "gpx":
		settings.GPX = ""
	case "buffer":
		settings.Buffer = 0
	case "route-color":
		settings.RouteColor = ""
	case "route-width":
		settings.RouteWidth = ""
	case "output-dir":
		settings.OutputDir = ""
	case "cache-dir":
		settings.CacheDir = ""
	case "mirror":
		settings.Mirror = ""
	case "favorite-symbols":
		settings.FavoriteSymbols = nil
	default:
		return false
	}
	return true
}

func listMarks(args []string) error {
	filters := mark.SearchFilters{}
	format := "table"
	favorites, recents, extended, noExtended := false, false, false, false
	sortMode, configFile, configDir := "", "", ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--favorites":
			favorites = true
			continue
		case "--recents":
			recents = true
			continue
		case "--extended":
			extended = true
			continue
		case "--no-extended":
			noExtended = true
			continue
		}
		if i+1 >= len(args) {
			return fmt.Errorf("mark list option %s requires a value", args[i])
		}
		value := args[i+1]
		switch args[i] {
		case "--search":
			filters.Search = value
		case "--name":
			filters.Name = value
		case "--description":
			filters.Description = value
		case "--argument":
			filters.Argument = value
		case "--group":
			filters.Group = value
		case "--format":
			format = strings.ToLower(value)
			if format != "table" && format != "csv" && format != "markdown" {
				return fmt.Errorf("invalid mark list format %q (choose table, csv, or markdown)", value)
			}
		case "--sort":
			sortMode = value
		case "--config-file":
			configFile = value
		case "--config-dir":
			configDir = value
		default:
			return fmt.Errorf("unknown mark list argument %q", args[i])
		}
		i++
	}
	if favorites && recents {
		return fmt.Errorf("--favorites and --recents cannot be combined")
	}
	if !noExtended && (favorites || recents) {
		extended = true
	}
	if noExtended {
		extended = false
	}
	validSort := map[string]bool{"count-desc": true, "count-asc": true, "recent-desc": true, "recent-asc": true, "used-desc": true, "used-asc": true}
	if sortMode != "" && (!recents || !validSort[sortMode]) {
		if !recents {
			return fmt.Errorf("--sort is only valid with --recents")
		}
		return fmt.Errorf("invalid recent sort %q", sortMode)
	}
	items, err := mark.Search(filters)
	if err != nil {
		return err
	}
	settingsPath, _, _, err := config.Paths(configFile, configDir)
	if err != nil {
		return err
	}
	settings, _, err := config.Load(settingsPath, configFile != "" || configDir != "")
	if err != nil {
		return err
	}
	favoriteSet := map[string]bool{}
	for _, value := range settings.FavoriteSymbols {
		favoriteSet[value] = true
	}
	recentStore, err := mark.LoadRecents(filepath.Join(filepath.Dir(settingsPath), "recents.json"))
	if err != nil {
		return err
	}
	rows := make([]markListRow, 0, len(items))
	for _, item := range items {
		info := recentStore.Info(item.Argument)
		if favorites && !favoriteSet[item.Argument] {
			continue
		}
		if recents && info.Used == 0 {
			continue
		}
		rows = append(rows, markListRow{Symbol: item, Favorite: favoriteSet[item.Argument], Info: info})
	}
	if recents && sortMode != "" {
		arguments := make([]string, len(rows))
		for i := range rows {
			arguments[i] = rows[i].Symbol.Argument
		}
		mark.SortUsagesStable(arguments, recentStore, sortMode)
		ordered := make([]markListRow, 0, len(rows))
		for _, argument := range arguments {
			for _, row := range rows {
				if row.Symbol.Argument == argument {
					ordered = append(ordered, row)
					break
				}
			}
		}
		rows = ordered
	}
	return writeMarkList(rows, format, extended)
}

type markListRow struct {
	Symbol   mark.Symbol
	Favorite bool
	Info     mark.RecentInfo
}

func writeMarkList(rows []markListRow, format string, extended bool) error {
	rowFormat := []string{"%-4s "}
	fields := []string{"mark"}
	if extended {
		fields = append(fields, "fav", "recent", "first", "used")
		rowFormat = append(rowFormat, "%-3s ", "%-10s ", "%-10s ", "%-4s ")
	}
	fields = append(fields, "argument(s)", "groups", "name", "description")
	rowFormat = append(rowFormat, "%-40s ", "%-55s ", "%-45s ", "%s\n")
	values := func(row markListRow) []string {
		value := []string{row.Symbol.Glyph}
		if extended {
			favorite := ""
			if row.Favorite {
				favorite = "Y"
			}
			date := func(t time.Time) string {
				if t.IsZero() {
					return ""
				}
				return t.Format("2006-01-02")
			}
			value = append(value, favorite, date(row.Info.Recent), date(row.Info.First), strconv.Itoa(row.Info.Used))
		}
		arguments := row.Symbol.Argument
		if len(row.Symbol.AltArgument) > 0 {
			arguments += ", " + row.Symbol.AltArgument
		}
		return append(value, arguments, strings.Join(row.Symbol.Groups, ","), row.Symbol.Name, row.Symbol.Description)
	}
	switch format {
	case "csv":
		w := csv.NewWriter(os.Stdout)
		if err := w.Write(fields); err != nil {
			return err
		}
		for _, row := range rows {
			if err := w.Write(values(row)); err != nil {
				return err
			}
		}
		w.Flush()
		return w.Error()
	case "markdown":
		fmt.Println("| " + strings.Join(fields, " | ") + " |")
		separator := make([]string, len(fields))
		for i := range separator {
			separator[i] = strings.Repeat("-", len(fields[i]))
		}
		fmt.Println("| " + strings.Join(separator, " | ") + " |")
		for _, item := range rows {
			row := values(item)
			for i := range row {
				row[i] = strings.ReplaceAll(row[i], "|", "\\|")
			}
			fmt.Println("| " + strings.Join(row, " | ") + " |")
		}
		return nil
	default:
		for i, field := range fields {
			fmt.Printf(rowFormat[i], field)
		}
		fmt.Println()
		for _, row := range rows {
			for i, value := range values(row) {
				fmt.Printf(rowFormat[i], value)
			}
			fmt.Println()
		}

		return nil
	}
}

func favoriteMarks(args []string) error {
	if len(args) < 2 || (args[0] != "add" && args[0] != "remove") {
		return fmt.Errorf("usage: mark favorite add|remove <symbol>...")
	}
	action, symbols := args[0], args[1:]
	configFile, configDir, create := "", "", false
	values := []string{}
	for i := 0; i < len(symbols); i++ {
		switch symbols[i] {
		case "--create":
			create = true
		case "--config-file", "--config-dir":
			if i+1 >= len(symbols) {
				return fmt.Errorf("flag %s requires a value", symbols[i])
			}
			if symbols[i] == "--config-file" {
				configFile = symbols[i+1]
			} else {
				configDir = symbols[i+1]
			}
			i++
		default:
			values = append(values, symbols[i])
		}
	}
	if len(values) == 0 {
		return fmt.Errorf("favorite %s requires at least one symbol", action)
	}
	path, _, explicit, err := config.Paths(configFile, configDir)
	if err != nil {
		return err
	}
	settings, _, err := config.Load(path, explicit)
	if err != nil {
		return err
	}
	set := map[string]bool{}
	for _, value := range settings.FavoriteSymbols {
		set[value] = true
	}
	for _, value := range values {
		symbol, err := mark.Lookup(value)
		if err != nil {
			return err
		}
		if action == "add" {
			set[symbol.Argument] = true
		} else {
			delete(set, symbol.Argument)
		}
	}
	settings.FavoriteSymbols = settings.FavoriteSymbols[:0]
	for _, symbol := range mustCatalogOrder(set) {
		settings.FavoriteSymbols = append(settings.FavoriteSymbols, symbol)
	}
	return config.Save(path, settings, create || !explicit)
}

func mustCatalogOrder(set map[string]bool) []string {
	catalog, _ := mark.Registry()
	result := []string{}
	if catalog == nil {
		return result
	}
	for _, symbol := range catalog.All() {
		if set[symbol.Argument] {
			result = append(result, symbol.Argument)
		}
	}
	return result
}

type themeActionOptions struct {
	dir, output, location, configFile, configDir, search string
	overwrite, create, keepFilename                      bool
	inputs                                               []string
}

func parseThemeAction(args []string) (themeActionOptions, error) {
	o := themeActionOptions{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			o.inputs = append(o.inputs, a)
			continue
		}
		if a == "--overwrite" {
			o.overwrite = true
			continue
		}
		if a == "--create" {
			o.create = true
			continue
		}
		if a == "--keep-filename" {
			o.keepFilename = true
			continue
		}
		if i+1 >= len(args) {
			return o, fmt.Errorf("flag %s requires a value", a)
		}
		v := args[i+1]
		i++
		switch a {
		case "--themes-dir":
			o.dir = v
		case "--output":
			o.output = v
		case "--theme-location":
			o.location = v
		case "--config-file":
			o.configFile = v
		case "--config-dir":
			o.configDir = v
		default:
			return o, fmt.Errorf("unknown theme argument %q", a)
		}
	}
	return o, nil
}

func sourceFromString(s string) (theme.Source, error) {
	if s == "" {
		return "", nil
	}
	switch theme.Source(s) {
	case theme.SourceCLI, theme.SourceSettings, theme.SourceCurrent, theme.SourceOS, theme.SourceDefault:
		return theme.Source(s), nil
	}
	return "", fmt.Errorf("invalid theme location %q (use cli, settings, current, os, or default)", s)
}

func themeSourceFilename(path string) (string, error) {
	base := filepath.Base(path)
	filename := strings.TrimSuffix(base, filepath.Ext(base))
	if filename == "" {
		return "", fmt.Errorf("source filename %q has an empty stem", base)
	}
	return filename, nil
}

func themeFilenameHasSuspectCharacters(filename string) bool {
	return strings.IndexFunc(filename, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.'
	}) >= 0
}

func themeNameFromBytes(data []byte) string {
	var raw struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &raw); err == nil && strings.TrimSpace(raw.Name) != "" {
		return raw.Name
	}
	return "unknown"
}

func addThemes(args []string) error {
	o, err := parseThemeAction(args)
	if err != nil {
		return err
	}
	if len(o.inputs) == 0 {
		return fmt.Errorf("theme add requires one or more files or directories")
	}
	errorCount := 0
	warningCount := 0
	totalCount := 0
	reportError := func(err error) {
		fmt.Printf("Error: %v\n", err)
		errorCount++
	}
	reportThemeError := func(path, name string, err error) {
		if name == "" {
			name = "unknown"
		}
		fmt.Printf("Error: theme %s (%s): %v\n", path, name, err)
		errorCount++
	}
	reportThemeWarning := func(path, name, message string) {
		if name == "" {
			name = "unknown"
		}
		fmt.Printf("Warning: theme %s (%s): %s\n", path, name, message)
		warningCount++
	}
	printSummary := func(ok, added, exists int) {
		if errorCount > 0 {
			fmt.Printf("Summary: ok=%d, warnings=%d, errors=%d, total=%d\n", ok, warningCount, errorCount, totalCount)
			return
		}
		fmt.Printf("Summary: added=%d, exists=%d, warnings=%d, total=%d\n", added, exists, warningCount, totalCount)
	}
	var files []string
	for _, input := range o.inputs {
		info, err := os.Stat(input)
		if err != nil {
			totalCount++
			reportThemeError(input, "", fmt.Errorf("reading theme input: %w", err))
			continue
		}
		if info.IsDir() {
			entries, err := os.ReadDir(input)
			if err != nil {
				totalCount++
				reportThemeError(input, "", fmt.Errorf("reading theme directory: %w", err))
				continue
			}
			for _, e := range entries {
				if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".json") {
					files = append(files, filepath.Join(input, e.Name()))
				}
			}
		} else {
			files = append(files, input)
		}
	}
	type candidate struct {
		name     string
		source   string
		filename string
		data     []byte
		result   string
	}
	candidates := make([]candidate, 0, len(files))
	names, filenames := map[string]bool{}, map[string]bool{}
	for _, file := range files {
		totalCount++
		data, err := os.ReadFile(file)
		if err != nil {
			reportThemeError(file, "", fmt.Errorf("reading theme file: %w", err))
			continue
		}
		th, filename, err := theme.ValidateBytes(data)
		if err != nil {
			reportThemeError(file, themeNameFromBytes(data), fmt.Errorf("invalid theme: %w", err))
			continue
		}
		if o.keepFilename {
			filename, err = themeSourceFilename(file)
			if err != nil {
				reportThemeError(file, th.Name, err)
				continue
			}
			if themeFilenameHasSuspectCharacters(filename) {
				reportThemeWarning(file, th.Name, "source filename contains suspect characters; keeping it unchanged")
			}
		}
		if names[th.Name] {
			reportThemeError(file, th.Name, fmt.Errorf("multiple submitted files have theme name %q", th.Name))
			continue
		}
		if filenames[filename] {
			reportThemeError(file, th.Name, fmt.Errorf("multiple submitted files resolve to filename %q.json", filename))
			continue
		}
		names[th.Name], filenames[filename] = true, true
		candidates = append(candidates, candidate{name: th.Name, source: file, filename: filename, data: data, result: "added"})
	}
	if errorCount > 0 {
		printSummary(len(candidates), 0, 0)
		return fmt.Errorf("theme add found %d error(s)", errorCount)
	}
	dest := o.dir
	if dest == "" {
		dataDir, err := config.DataDir()
		if err != nil {
			reportError(fmt.Errorf("locating theme directory: %w", err))
			printSummary(len(candidates), 0, 0)
			return fmt.Errorf("theme add found %d error(s)", errorCount)
		}
		dest = filepath.Join(dataDir, "themes")
	}
	if _, err := os.Stat(dest); os.IsNotExist(err) {
		if o.dir != "" && !o.create {
			reportThemeError(dest, "unknown", fmt.Errorf("theme directory does not exist (use --create)"))
			printSummary(len(candidates), 0, 0)
			return fmt.Errorf("theme add found %d error(s)", errorCount)
		}
		if err := os.MkdirAll(dest, 0o755); err != nil {
			reportThemeError(dest, "unknown", fmt.Errorf("creating theme directory: %w", err))
			printSummary(len(candidates), 0, 0)
			return fmt.Errorf("theme add found %d error(s)", errorCount)
		}
	} else if err != nil {
		reportThemeError(dest, "unknown", fmt.Errorf("checking theme directory: %w", err))
		printSummary(len(candidates), 0, 0)
		return fmt.Errorf("theme add found %d error(s)", errorCount)
	}
	// Check the complete destination identity set before changing any files.
	entries, err := os.ReadDir(dest)
	if err != nil {
		reportThemeError(dest, "unknown", fmt.Errorf("reading theme directory: %w", err))
		printSummary(len(candidates), 0, 0)
		return fmt.Errorf("theme add found %d error(s)", errorCount)
	}
	existingNames, existingFiles := map[string]string{}, map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
			continue
		}
		stem := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if strings.Contains(stem, ".") { // timestamped overwrite backup
			continue
		}
		data, err := os.ReadFile(filepath.Join(dest, entry.Name()))
		if err != nil {
			reportThemeError(filepath.Join(dest, entry.Name()), "", fmt.Errorf("reading existing theme: %w", err))
			continue
		}
		th, _, err := theme.ValidateBytes(data)
		if err != nil {
			reportThemeError(filepath.Join(dest, entry.Name()), themeNameFromBytes(data), fmt.Errorf("invalid existing theme: %w", err))
			continue
		}
		existingNames[th.Name] = stem
		existingFiles[stem] = th.Name
	}
	for _, c := range candidates {
		if stem, ok := existingNames[c.name]; ok && stem != c.filename {
			reportThemeError(c.source, c.name, fmt.Errorf("theme name %q already exists in %s", c.name, stem+".json"))
		}
		if other, ok := existingFiles[c.filename]; ok && other != c.name && !o.overwrite {
			reportThemeError(c.source, c.name, fmt.Errorf("theme filename %q.json already belongs to theme %q (use --overwrite)", c.filename, other))
		}
	}
	type backupPlan struct {
		target, backup, source, name string
	}
	backups := []backupPlan{}
	for i := range candidates {
		c := &candidates[i]
		target := filepath.Join(dest, c.filename+".json")
		old, err := os.ReadFile(target)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			reportThemeError(c.source, c.name, fmt.Errorf("reading destination theme: %w", err))
			continue
		}
		if bytes.Equal(old, c.data) {
			c.result = "exists"
			continue
		}
		if !o.overwrite {
			reportThemeError(c.source, c.name, fmt.Errorf("theme filename %q.json already exists (use --overwrite)", c.filename))
			continue
		}
		stat, err := os.Stat(target)
		if err != nil {
			reportThemeError(c.source, c.name, fmt.Errorf("stat destination theme: %w", err))
			continue
		}
		stamp := stat.ModTime().Format("20060102_150405.000000000")
		backup := filepath.Join(dest, c.filename+"."+stamp+".json")
		if _, err := os.Stat(backup); err == nil {
			reportThemeError(c.source, c.name, fmt.Errorf("backup filename collision for theme %q", c.filename))
			continue
		} else if !os.IsNotExist(err) {
			reportThemeError(c.source, c.name, fmt.Errorf("checking backup filename: %w", err))
			continue
		}
		backups = append(backups, backupPlan{target: target, backup: backup, source: c.source, name: c.name})
	}
	if errorCount > 0 {
		printSummary(len(candidates), 0, 0)
		return fmt.Errorf("theme add found %d error(s)", errorCount)
	}
	for _, plan := range backups {
		if err := os.Rename(plan.target, plan.backup); err != nil {
			reportThemeError(plan.source, plan.name, fmt.Errorf("backing up existing theme: %w", err))
		}
	}
	if errorCount > 0 {
		printSummary(len(candidates), 0, 0)
		return fmt.Errorf("theme add found %d error(s)", errorCount)
	}
	for _, c := range candidates {
		if err := os.WriteFile(filepath.Join(dest, c.filename+".json"), c.data, 0o644); err != nil {
			reportThemeError(c.source, c.name, fmt.Errorf("writing theme: %w", err))
		}
	}
	if errorCount > 0 {
		printSummary(len(candidates), 0, 0)
		return fmt.Errorf("theme add found %d error(s)", errorCount)
	}
	addedCount, existsCount := 0, 0
	for _, c := range candidates {
		fmt.Printf("%s: %s\n", c.name, c.result)
		if c.result == "exists" {
			existsCount++
		} else {
			addedCount++
		}
	}
	printSummary(len(candidates), addedCount, existsCount)
	return nil
}

func exportTheme(args []string) error {
	o, err := parseThemeAction(args)
	if err != nil {
		return err
	}
	if len(o.inputs) != 1 {
		return fmt.Errorf("theme export requires exactly one theme name")
	}
	dataDir, err := config.DataDir()
	if err != nil {
		return err
	}
	path, _, _, err := config.Paths(o.configFile, o.configDir)
	if err != nil {
		return err
	}
	requested, err := sourceFromString(o.location)
	if err != nil {
		return err
	}
	r := theme.Resolver{CLI: o.dir, Current: "themes", OS: filepath.Join(dataDir, "themes")}
	if o.configDir != "" || os.Getenv("GOMAPTOPOSTER_CONFIG_DIR") != "" {
		r.Settings = filepath.Join(filepath.Dir(path), "themes")
	}
	ref, err := r.Find(o.inputs[0], requested)
	if err != nil {
		return err
	}
	data := ref.Raw
	if ref.Source == theme.SourceDefault {
		data, err = json.MarshalIndent(ref.Theme, "", "  ")
		if err != nil {
			return err
		}
		data = append(data, '\n')
	}
	if o.output == "" {
		_, err = os.Stdout.Write(data)
		return err
	}
	if _, err := os.Stat(o.output); err == nil {
		return fmt.Errorf("refusing to overwrite %s", o.output)
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(o.output, data, 0o644)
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

func listThemes(resolver theme.Resolver) {
	refs, err := resolver.List()
	if err != nil || len(refs) == 0 {
		fmt.Println("No themes found.")
		return
	}
	fmt.Println("\nAvailable Themes:")
	fmt.Println(strings.Repeat("-", 60))
	for _, ref := range refs {
		fmt.Printf("  %s [%s]\n", ref.Name, ref.Source)
		if ref.Theme.Name != "" {
			fmt.Printf("    %s\n", ref.Theme.Name)
		}
		if ref.Theme.Description != "" {
			fmt.Printf("    %s\n", ref.Theme.Description)
		}
		fmt.Println()
	}
}

func printExamples(command string) {
	fmt.Printf(`
City Map Poster Generator
=========================

Usage:
  %[1]s --city <city> --country <country> [options]

Examples:
  %[1]s -c "New York" -C "USA" -t noir -d 12000
  %[1]s -c "Venice" -C "Italy" -t blueprint -d 4000
  %[1]s -c "Tokyo" -C "Japan" -t japanese_ink -d 15000
  %[1]s -c "Paris" -C "France" -t pastel_dream -d 10000
  %[1]s --gpx ride.gpx -t noir
  %[1]s --gpx run.gpx --display-city "Morning Run" --route-color "#00E5FF"
  %[1]s --list-themes
  %[1]s generate -c "New York" -C "USA"
  %[1]s theme list
  %[1]s theme add --create custom-theme.json
  %[1]s theme export noir
  %[1]s font list --search "Roboto"
  %[1]s mark list --search arrow
  %[1]s mark favorite add star-circle asterisk-8
  %[1]s settings show
  %[1]s help theme

Options:
  --city, -c            City name (required unless --gpx)
  --country, -C         Country name (required unless --gpx)
  --gpx, -g             GPX file: the trace defines the map area and is overlaid
  --mark                Add a map mark (repeatable)
  --marks-file          CSV file of map marks
  --buffer              Margin in meters between the trace and the poster edge
                        (default: 12%% of the trace extent, min 150m)
  --route-color         Hex color for the GPS trace (default: theme or #E63946)
  --route-width         GPS trace thickness: thin, medium, thick, xthick, or a
                        positive number (default: medium)
  --no-coastline        Do not process coastline data to fill in large bodies of water
  --no-rails            Do not include rail(way) information
  --mirror              Specify OSM Overpass Mirror to use
  --latitude, -lat      Override latitude center point
  --longitude, -long    Override longitude center point
  --country-label       Override country text displayed on poster
  --theme, -t           Theme filename stem (default: terracotta)
  --all-themes          Generate posters for all themes
  --distance, -d        Map radius in meters (default: 18000)
  --width, -W           Image width in inches (default: 12, max: 20)
  --height, -H          Image height in inches (default: 16, max: 20)
  --quality, -q         Image Quality for PNG (low: 150 dpi, standard: 300 dpi (default), high: 600 dpi, ultra: 900 dpi)
  --list-themes         List all available themes
  --display-city, -dc   Custom display name for city (i18n)
  --display-country, -dC Custom display name for country (i18n)
  --font-family         Google Fonts family name (e.g. "Noto Sans JP")
  --format, -f          Output format: png, svg, or pdf (default: png)
  --output-dir          Existing writable poster output directory (default: posters)
  --config-file         Settings JSON file
  --config-dir          Settings directory containing config.json
  --save-settings       Save effective settings
  --create              Create explicitly selected settings/theme paths
  --no-recents          Do not record symbols used by this generation
  --help, -h            Show command usage and options
  --themes-dir          Additional custom theme directory
  --theme-location      Theme source: cli, settings, current, os, or default

Actions:
  generate [poster options]

  theme list [--themes-dir DIR] [--config-file FILE|--config-dir DIR]
  theme add <file-or-directory> [--themes-dir DIR] [--overwrite] [--create] [--keep-filename]
  theme export <name> [--output FILE] [--theme-location SOURCE]

  font list [--search TEXT]

  mark list [--search TEXT] [--name TEXT] [--description TEXT]
             [--argument TEXT] [--group TEXT] [--favorites|--recents]
             [--sort SORT] [--extended|--no-extended]
             [--format table|csv|markdown] [--config-file FILE|--config-dir DIR]
  mark favorite add <symbol>... [--config-file FILE|--config-dir DIR] [--create]
  mark favorite remove <symbol>... [--config-file FILE|--config-dir DIR] [--create]

  settings save [poster options]
  settings show [--config-file FILE|--config-dir DIR]
  settings export [--output FILE] [--overwrite]
  settings delete <item>... [--config-file FILE|--config-dir DIR]

  help [generate|theme|font|mark|settings]

Notes:
  Favorite/recent mark lists enable extended columns automatically; use
  --no-extended to suppress them.

  Distance guide:
    4000-6000m   Small/dense cities (Venice, Amsterdam old center)
    8000-12000m  Medium cities, focused downtown (Paris, Barcelona)
    15000-20000m Large metros, full city view (Tokyo, Mumbai)

  Mirrors:
    default:         Main Instance (FOSSGIS)
    fossgis:         Main Instance (FOSSGIS)
    coffee:          Private.Coffee,
    mail_ru:         VK Maps (mail.ru)
    vk_maps:         VK Maps (mail.ru)
    europe:          Dresel Europe Data
    north_america:   Dresel North America Data,
    central_america: Dresel Central America Data,
    south_america:   Dresel South America Data,
    asia:            Dresel Asia Data,
    africa:          Dresel Africa Data,
    oceania:         Dresel Oceania Data,

  Generated posters are saved to the 'posters/' directory unless told otherwise.
`, command)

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
