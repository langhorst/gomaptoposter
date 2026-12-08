# gomaptoposter

A Go port of [maptoposter](https://github.com/originalankur/maptoposter): generate beautiful, minimalist city
map posters for any city in the world. It geocodes a city, downloads
OpenStreetMap roads/water/parks, applies a color theme, and renders a
poster-ready image to PNG, SVG, or PDF.t 

This is a faithful re-implementation of the Python `create_map_poster.py`
pipeline using a pure-Go stack (no cgo). Fonts and themes are embedded into the
binary, so a single compiled executable is fully self-contained.

## Examples

| Theme | Example |
|-------|---------|
| autumn | [<img src="images/posters/venice_autumn_examples.png" width=300>](images/posters/venice_autumn_examples.png) |
| blueprint | [<img src="images/posters/venice_blueprint_examples.png" width=300>](images/posters/venice_blueprint_examples.png) |
| contrast_zones | [<img src="images/posters/venice_contrast_zones_examples.png" width=300>](images/posters/venice_contrast_zones_examples.png) |
| copper_patina | [<img src="images/posters/venice_copper_patina_examples.png" width=300>](images/posters/venice_copper_patina_examples.png) |
| emerald | [<img src="images/posters/venice_emerald_examples.png" width=300>](images/posters/venice_emerald_examples.png) |
| forest | [<img src="images/posters/venice_forest_examples.png" width=300>](images/posters/venice_forest_examples.png) |
| gradient_roads | [<img src="images/posters/venice_gradient_roads_examples.png" width=300>](images/posters/venice_gradient_roads_examples.png) |
| japanese_ink | [<img src="images/posters/venice_japanese_ink_examples.png" width=300>](images/posters/venice_japanese_ink_examples.png) |
| midnight_blue | [<img src="images/posters/venice_midnight_blue_examples.png" width=300>](images/posters/venice_midnight_blue_examples.png) |
| monochrome_blue | [<img src="images/posters/venice_monochrome_blue_examples.png" width=300>](images/posters/venice_monochrome_blue_examples.png) |
| neon_cyberpunk | [<img src="images/posters/venice_neon_cyberpunk_examples.png" width=300>](images/posters/venice_neon_cyberpunk_examples.png) |
| noir | [<img src="images/posters/venice_noir_examples.png" width=300>](images/posters/venice_noir_examples.png) |
| ocean | [<img src="images/posters/venice_ocean_examples.png" width=300>](images/posters/venice_ocean_examples.png) |
| pastel_dream | [<img src="images/posters/venice_pastel_dream_examples.png" width=300>](images/posters/venice_pastel_dream_examples.png) |
| sunset | [<img src="images/posters/venice_sunset_examples.png" width=300>](images/posters/venice_sunset_examples.png) |
| terracotta | [<img src="images/posters/venice_terracotta_examples.png" width=300>](images/posters/venice_terracotta_examples.png) |
| warm_beige | [<img src="images/posters/venice_warm_beige_examples.png" width=300>](images/posters/venice_warm_beige_examples.png) |

Examples created with: `go run . --city Venice --country Italy -d 5000  -H 8 -W 8 --all-themes`

## Custom Themes

Additional themes are available from [maptoposter-themes](https://github.com/weisnobody/maptoposter-themes) which has been collected by another user.

* The themes from there can be added to the `assets/themes/` directory to be available
* Note that some of the themes in that repo have extended versions (custom fields) from a couple of the default themes.

## Build

```sh
go build -o gomaptoposter .
```

## Usage

```sh
# Basic
./gomaptoposter --city "New York" --country "USA"

# Short flags, theme, and radius
./gomaptoposter -c "Venice" -C "Italy" -t blueprint -d 6000
./gomaptoposter -c "Paris"  -C "France" -t noir -d 10000

# Non-Latin display names with a Google Font
./gomaptoposter -c "Tokyo" -C "Japan" -t japanese_ink \
  --font-family "Noto Sans JP" --display-city "東京" --display-country "日本"

# SVG / PDF output
./gomaptoposter -c "London" -C "UK" -t noir -f svg

# Generate every theme for one city
./gomaptoposter -c "Barcelona" -C "Spain" --all-themes

# Overlay a GPS route from a GPX file (the trace defines the map area)
./gomaptoposter --gpx ride.gpx -t noir
./gomaptoposter --gpx run.gpx --display-city "Morning Run" \
  --display-country "France" --route-color "#00E5FF" --route-width thick --buffer 500

# List themes
./gomaptoposter --list-themes
```

## GPX route overlay

Pass `--gpx <file>` to use a GPS trace as the primary input instead of a
city/country. The map area is computed automatically from the bounding box of
all track points, expanded by a buffer and fit to the poster's aspect ratio so
the whole route is contained with a margin on every side. The trace is then
overlaid as an accent line on top of the road network.

- `--buffer <meters>` sets the margin between the trace and the poster edge
  (default: 12% of the trace's larger extent, minimum 150m).
- `--route-color <hex>` sets the trace color (default: the theme's `route`
  color if present, otherwise `#E63946`).
- `--route-width <preset>` sets the trace thickness: `thin`, `medium`, `thick`,
  `xthick`, or a positive number in points (default: `medium`).
- The poster title defaults to the GPX `<name>` (or the filename); override with
  `--display-city` / `--display-country`. Coordinates show the route center.

Supports `<trk>/<trkseg>/<trkpt>` track segments and `<rte>/<rtept>` routes.

### Options

| Flag | Short | Default | Description |
|---|---|---|---|
| `--city` | `-c` | — | City name (required) |
| `--country` | `-C` | — | Country name (required) |
| `--latitude` | `-lat` | — | Override latitude center point |
| `--longitude` | `-long` | — | Override longitude center point |
| `--country-label` | | — | Override the country text on the poster |
| `--theme` | `-t` | `terracotta` | Theme name |
| `--all-themes` | | | Generate posters for all themes |
| `--distance` | `-d` | `18000` | Map radius in meters |
| `--width` | `-W` | `12` | Image width in inches (max 20) |
| `--height` | `-H` | `16` | Image height in inches (max 20) |
| `--list-themes` | | | List all available themes |
| `--display-city` | `-dc` | — | Custom city display name (i18n) |
| `--display-country` | `-dC` | — | Custom country display name (i18n) |
| `--font-family` | | Roboto | Google Fonts family (e.g. `"Noto Sans JP"`) |
| `--format` | `-f` | `png` | Output format: `png`, `svg`, or `pdf` |
| `--gpx` | `-g` | — | GPX file; the trace defines the map area and is overlaid |
| `--buffer` | | auto | Margin in meters between the trace and the poster edge |
| `--route-color` | | theme/`#E63946` | Hex color for the GPS trace |
| `--route-width` | | `medium` | Trace thickness: `thin`/`medium`/`thick`/`xthick` or a number |

Distance guide: 4000–6000m for small/dense centers (Venice), 8000–12000m for
focused downtowns (Paris, Barcelona), 15000–20000m for full metros (Tokyo).

Posters are written to `posters/`; downloaded OSM data is cached under `cache/`
(override with `$CACHE_DIR`), and downloaded Google Fonts under `fonts/cache/`.

## Architecture

| Concern | Implementation |
|---|---|
| Vector rendering → PNG/SVG/PDF | `github.com/tdewolff/canvas` |
| Geometry types | `github.com/paulmach/orb` |
| Geocoding | OpenStreetMap Nominatim (`internal/geocode`) |
| Map data | Overpass API (`internal/osm`) |
| GPS routes | GPX parsing + bounds (`internal/gpx`) |
| Projection | Local equirectangular meters (`internal/geo`) |
| Fonts | Embedded Roboto + Google Fonts/WOFF2 (`internal/fonts`) |
| Themes | Embedded JSON (`internal/theme`) |
| Rendering | Layers, gradients, typography (`internal/render`) |

## Notes on fidelity

The renderer works in physical units (mm/points), matching matplotlib's model,
so road widths and font sizes map near-identically (`points × 0.3528 = mm`).
Road colors and widths follow the same OSM `highway` hierarchy as the Python
version. The geocoder prefers populated-place (`city`/`town`/`village`) results
over administrative-boundary centroids for better-centered posters.

## Tests

```sh
go test ./...
```

Unit tests cover the road hierarchy, theme/hex parsing, crop aspect math,
projection, script detection, coordinate formatting, argument parsing, and the
Overpass polygon/multipolygon assembly (using JSON fixtures — no network).
