# gomaptoposter

A Go port of [maptoposter](https://github.com/originalankur/maptoposter): generate beautiful, minimalist city
map posters for any city in the world. It geocodes a city, downloads
OpenStreetMap roads/rails/water/parks, applies a color theme, and renders a
poster-ready image to PNG, SVG, or PDF.t 

This is a faithful re-implementation of the Python `create_map_poster.py`
pipeline using a pure-Go stack (no cgo). Fonts and themes are embedded into the
binary, so a single compiled executable is fully self-contained.

## Examples 

| Theme | Example |
|-------|---------|
| autumn | [<img src="images/posters/venice-autumn-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-autumn-5000d-8w-8h-300q-examples.png) |
| blueprint | [<img src="images/posters/venice-blueprint-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-blueprint-5000d-8w-8h-300q-examples.png) |
| contrast_zones | [<img src="images/posters/venice-contrast_zones-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-contrast_zones-5000d-8w-8h-300q-examples.png) |
| copper_patina | [<img src="images/posters/venice-copper_patina-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-copper_patina-5000d-8w-8h-300q-examples.png) |
| emerald | [<img src="images/posters/venice-emerald-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-emerald-5000d-8w-8h-300q-examples.png) |
| forest | [<img src="images/posters/venice-forest-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-forest-5000d-8w-8h-300q-examples.png) |
| gradient_roads | [<img src="images/posters/venice-gradient_roads-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-gradient_roads-5000d-8w-8h-300q-examples.png) |
| japanese_ink | [<img src="images/posters/venice-japanese_ink-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-japanese_ink-5000d-8w-8h-300q-examples.png) |
| midnight_blue | [<img src="images/posters/venice-midnight_blue-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-midnight_blue-5000d-8w-8h-300q-examples.png) |
| monochrome_blue | [<img src="images/posters/venice-monochrome_blue-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-monochrome_blue-5000d-8w-8h-300q-examples.png) |
| neon_cyberpunk | [<img src="images/posters/venice-neon_cyberpunk-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-neon_cyberpunk-5000d-8w-8h-300q-examples.png) |
| noir | [<img src="images/posters/venice-noir-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-noir-5000d-8w-8h-300q-examples.png) |
| ocean | [<img src="images/posters/venice-ocean-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-ocean-5000d-8w-8h-300q-examples.png) |
| pastel_dream | [<img src="images/posters/venice-pastel_dream-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-pastel_dream-5000d-8w-8h-300q-examples.png) |
| sunset | [<img src="images/posters/venice-sunset-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-sunset-5000d-8w-8h-300q-examples.png) |
| terracotta | [<img src="images/posters/venice-terracotta-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-terracotta-5000d-8w-8h-300q-examples.png) |
| warm_beige | [<img src="images/posters/venice-warm_beige-5000d-8w-8h-300q-examples.png" width=300>](images/posters/venice-warm_beige-5000d-8w-8h-300q-examples.png) |

Examples and table were created with:

* Create Examples: `./gomaptoposter --city Venice --country Italy -d 5000 --mirror europe -H 8 -W 8 --themes-location default --all-themes`
* Rename files to replace the datetime with "examples"
* Create Table Rows: `ls images/posters/*.png | awk -F"-" '{ print "| " $2 " | [<img src=\"" $0 "\" width="300">](" $0 ") |"; }'`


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
./gomaptoposter themes list

# Explicit poster generation and command help
./gomaptoposter generate -c "New York" -C "USA"
./gomaptoposter help themes
./gomaptoposter themes --help

# Search mark symbols
./gomaptoposter marks list --search arrow

# Manage custom themes and installed fonts
./gomaptoposter themes add --create my-theme.json
./gomaptoposter themes export noir > noir.json
./gomaptoposter fonts list --search "Roboto"

# Save and inspect generation settings
./gomaptoposter settings save --city "Paris" --country "France" --create
./gomaptoposter settings show
./gomaptoposter settings export --output settings.json
./gomaptoposter settings delete distance
```

Settings are loaded from the platform application-data directory by default.
Use `--config-file` or `--config-dir` (or `GOMAPTOPOSTER_CONFIG_FILE`/
`GOMAPTOPOSTER_CONFIG_DIR`) to select another location. Explicit CLI values
override settings. See [THEMES.md](THEMES.md) for custom theme validation and
the available theme fields; `config-sample.json` documents settings syntax.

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

## Map marks

Add one or more GPS marks with repeatable `--mark` arguments. The first argument
is `lat,long` (or `center`); optional comma-bearing groups configure the symbol
and label:

```text
--mark lat,long
--mark lat,long "Name"
--mark lat,long symbol,color,size "Name"
--mark lat,long "Name" position,color,font,size
```

For example:

```sh
./gomaptoposter -c Paris -C France \
  --mark 48.8584,2.2945 star,,14 "Eiffel Tower" topright,,Roboto,12
./gomaptoposter -c Paris -C France --mark center dot, "Paris center"
```

Optional groups are identified by their commas; empty fields use defaults. A
coordinate-only mark draws only its symbol. The default symbol is `dot`, the
default label position is `bottom`, symbol size is `10`, and label size is `12`.
Use `none` as the position, or omit the name, to suppress label text. Supported
positions are `left`, `right`, `top`, `bottom`, `topleft`, `topright`,
`bottomleft`, `bottomright`, and `none`.

Colors can be hexadecimal values or theme field names such as
`road_motorway`. Mark-specific fonts use the same sources as poster fonts and
are rendered bold. A symbol that falls off the page is ignored. Labels are
measured and moved to the opposite or cross-side placement when their requested
position would be clipped.

Marks can also be loaded from a CSV file:

```sh
./gomaptoposter -c Paris -C France --marks-file marks.csv
```

The file must use this exact header:

```text
latitude,longitude,symbol,symbol_color,symbol_size,name,position,name_color,name_font,name_size
```

Latitude and longitude are required except for one optional row named `center`
with blank coordinates. Inline marks and CSV marks can be combined. Marks are
transient command inputs and are not saved in `config.json`.

The complete symbol catalog can be searched with `marks list`:

```sh
./gomaptoposter marks list
./gomaptoposter marks list --search transportation
./gomaptoposter marks list --group warning --format markdown
./gomaptoposter marks list --argument heart --format csv
./gomaptoposter marks favorite add heart star
./gomaptoposter marks list --favorites
./gomaptoposter marks list --recents --sort recent-desc
./gomaptoposter marks favorite remove star
```

Favorites are stored in the active settings file. Successful generations record
unique symbol/coordinate uses in `recents.json` beside that file; pass
`--no-recents` for a draft generation.

Favorite and recent lists automatically include extended usage columns. Pass
`--no-extended` to suppress them.

Mark-list filters can be combined with `--search`, `--name`, `--description`,
`--argument`, and `--group`. Use `--favorites` or `--recents` to select a
persistent subset, `--sort` with a recent list, and `--format table|csv|markdown`
to select the output format. `--config-file` and `--config-dir` select the
settings location for favorites and recents. Favorite mutations accept one or
more symbols and support `--create` when the selected settings directory does
not yet exist.

Available action arguments are:

```text
generate [poster options]
themes list [--themes-dir DIR] [--themes-location SOURCE] [--config-file FILE|--config-dir DIR]
themes add <file-or-directory> [--themes-dir DIR] [--ignore] [--keep|--overwrite] [--diff] [--quiet] [--create] [--keep-filename]
themes export <name> [--output FILE] [--themes-location SOURCE]
fonts list [--search TEXT] [--source app|cache|system]...
           [--format table|csv|markdown] [--sort source|name]
marks list [--search TEXT] [--name TEXT] [--description TEXT]
          [--argument TEXT] [--group TEXT] [--favorites|--recents]
          [--sort SORT] [--extended|--no-extended]
          [--format table|csv|markdown]
          [--config-file FILE|--config-dir DIR]
marks favorite add <symbol>... [--config-file FILE|--config-dir DIR] [--create]
marks favorite remove <symbol>... [--config-file FILE|--config-dir DIR] [--create]
settings save [poster options]
settings show [--config-file FILE|--config-dir DIR]
settings export [--output FILE] [--overwrite]
settings delete <item>... [--config-file FILE|--config-dir DIR]
help [generate|themes|fonts|marks|settings]
```

The flag-only poster syntax remains supported. `help <command>`, `<command>
help`, and `<command> -h`/`--help` show command-specific usage.

Recent sort values are `count-desc`, `count-asc`, `recent-desc`, `recent-asc`,
`used-desc`, and `used-asc`; `--sort` is only valid with `--recents`.

Searches are case-insensitive substring matches. `--search` checks the name,
description, argument, alternate argument, and groups. `--name`,
`--description`, `--argument`, and `--group` can be combined; `--argument`
checks both argument fields.

### Options

| Flag | Short | Default | Description |
|---|---|---|---|
| `--city` | `-c` | — | City name (required) |
| `--country` | `-C` | — | Country name (required) |
| `--latitude` | `-lat` | — | Override latitude center point |
| `--longitude` | `-long` | — | Override longitude center point |
| `--country-label` | | — | Override the country text on the poster |
| `--theme` | `-t` | `terracotta` | Theme filename stem; repeat to generate multiple themes |
| `--all-themes` | | | Generate posters for all themes |
| `--distance` | `-d` | `18000` | Map radius in meters |
| `--width` | `-W` | `12` | Image width in inches (max 20) |
| `--height` | `-H` | `16` | Image height in inches (max 20) |
| `--quality` | `-q` | `standard` | Image Quality for PNG (low: 150 dpi, standard: 300 dpi (default), high: 600 dpi, ultra: 900 dpi) |
| `--list-themes` | | | List all available themes |
| `--display-city` | `-dc` | — | Custom city display name (i18n) |
| `--display-country` | `-dC` | — | Custom country display name (i18n) |
| `--font-family` | | Roboto | Google Fonts family (e.g. `"Noto Sans JP"`) |
| `--format` | `-f` | `png` | Output format: `png`, `svg`, or `pdf` |
| `--output-dir` | | `posters` | Existing writable directory for generated files |
| `--gpx` | `-g` | — | GPX file; the trace defines the map area and is overlaid |
| `--mark` | | — | Add a repeatable GPS mark |
| `--marks-file` | | — | Load marks from a CSV file |
| `--buffer` | | auto | Margin in meters between the trace and the poster edge |
| `--route-color` | | theme/`#E63946` | Hex color for the GPS trace |
| `--route-width` | | `medium` | Trace thickness: `thin`/`medium`/`thick`/`xthick` or a number |
| `--config-file` | | — | Settings JSON file; CLI values override loaded settings |
| `--config-dir` | | — | Settings directory containing `config.json` |
| `--save-settings` | | | Save effective settings as two-space JSON |
| `--create` | | | Allow creation of explicitly selected settings/theme paths |
| `--themes-dir` | | — | Additional custom theme directory |
| `--themes-location` | | — | Restrict lookup to `cli`, `settings`, `current`, `os`, `default`, or `all`; omitted means all |
| `--no-recents` | | | Do not record symbols used by this generation |
| `--help` | `-h` | | Show command usage and options |

Distance guide: 4000–6000m for small/dense centers (Venice), 8000–12000m for
focused downtowns (Paris, Barcelona), 15000–20000m for full metros (Tokyo).

Posters are written to `posters/` by default; use `--output-dir` to select an
existing writable directory. Downloaded OSM data is cached under `cache/`
(override with `$CACHE_DIR`), and downloaded Google Fonts under `fonts/cache/`.

Quality doesn't actually set the DPI to that value.  It's still 72 dpi but the 
number of pixels are increased appropriately.

Themes Locations:

| Flag | Description |
|------|-------------|
| cli      | themes from the directory supplied by "--themes-dir". |
| settings | themes from "<config-file directory>/themes", when an explicit --config-dir" or "GOMAPTOPOSTER_CONFIG_DIR" is active. |
| current  | themes from "themes/" under the current working directory. |
| os       | themes from the OS's settings themes directory. |
| default  | themes the come with the application. |
| all      | CLI, settings, current, OS, and embedded default themes. |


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

### Symbols for Marks

* Stored in [./assets/marks/symbols.csv](./assets/marks/symbols.csv)
  * Table view of [symbols](./SYMBOLS.md)
* List can be modified (symbols added, removed) and will be available after next build
* Existing Columns:
  * name: Mostly from `glyphname` from **Noto Fonts Symbols**
  * Symbol: The symbol
  * Description: One person's standardized description for symbol 
  * Argument: Typically based on Description column
  * Alt Argument: Alternative argument, typically shorter, sometimes references original name
  * Group: Category to group symbols together for more easily locating the correct symbol
  * spaced_name: Add spaces between parts of the `glyphname` (not used)
  * Decimal: Unicode decimal (from **Noto Sans Unicode Characters**)
  * unicode_number: Unicode number (From **Noto Fonts Symbols**)
* Original sources of info:
  * [Noto Fonts Symbols](https://github.com/notofonts/symbols.git)
  * [Noto Sans Unicode Characters](http://zuga.net/articles/unicode-all-characters-supported-by-the-font-noto-sans/)
* Symbols do not look the same in the lists as they do when they are added to the poster
  * The poster uses the Noto Sans Symbols2 font, while the display will depend on how it's viewed.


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
