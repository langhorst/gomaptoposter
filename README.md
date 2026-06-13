# gomaptoposter

A Go port of [maptoposter](../maptoposter): generate beautiful, minimalist city
map posters for any city in the world. It geocodes a city, downloads
OpenStreetMap roads/water/parks, applies a color theme, and renders a
poster-ready image to PNG, SVG, or PDF.

This is a faithful re-implementation of the Python `create_map_poster.py`
pipeline using a pure-Go stack (no cgo). Fonts and themes are embedded into the
binary, so a single compiled executable is fully self-contained.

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

# List themes
./gomaptoposter --list-themes
```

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
