// Package geocode resolves a city/country to coordinates via the OpenStreetMap
// Nominatim service, replacing geopy's Nominatim usage in get_coordinates.
package help

import (
	"fmt"
)

func Usage(command string) {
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
  %[1]s themes list
  %[1]s themes add --create custom-theme.json
  %[1]s themes export noir
  %[1]s fonts list --search "Roboto"
  %[1]s marks list --search arrow
  %[1]s marks favorite add star-circle asterisk-8
  %[1]s settings show
  %[1]s help themes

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
  --theme, -t           Theme filename stem; repeat for multiple themes (default: terracotta)
  --all-themes          Generate posters for all themes
  --distance, -d        Map radius in meters (default: 18000)
  --width, -W           Image width in inches (default: 12, max: 20)
  --height, -H          Image height in inches (default: 16, max: 20)
  --quality, -q         Image Quality for PNG (low: 150 dpi, standard: 300 dpi (default), high: 600 dpi, ultra: 900 dpi)
  --list-themes         List all available themes
  --display-city, -dc   Custom display name for city (i18n)
  --display-country, -dC Custom display name for country (i18n)
  --font-family         Google Fonts family name (e.g. "Noto Sans JP")
  --fonts-dir            Cached font directory
  --format, -f          Output format: png, svg, or pdf (default: png)
  --output-dir          Existing writable poster output directory (default: posters)
  --config-file         Settings JSON file
  --config-dir          Settings directory containing config.json
  --save-settings       Save effective settings
  --create              Create explicitly selected settings/theme paths
  --no-recents          Do not record symbols used by this generation
  --help, -h            Show command usage and options
  --themes-dir          Additional custom theme directory
  --themes-location     Theme source: cli, settings, current, os, default, or all

Actions:
  generate [poster options]

  themes list [--themes-dir DIR] [--themes-location SOURCE] [--config-file FILE|--config-dir DIR]
  themes add <file-or-directory> [--themes-dir DIR] [--ignore] [--keep|--overwrite] [--diff] [--quiet] [--create] [--keep-filename]
  themes export <name> [--output FILE] [--themes-location SOURCE]

  fonts list [--search TEXT] [--source app|cache|system]...
             [--format table|csv|markdown] [--sort source|name]

  marks list [--search TEXT] [--name TEXT] [--description TEXT]
             [--argument TEXT] [--group TEXT] [--favorites|--recents]
             [--sort SORT] [--extended|--no-extended]
             [--format table|csv|markdown] [--config-file FILE|--config-dir DIR]
  marks favorite add <symbol>... [--config-file FILE|--config-dir DIR] [--create]
  marks favorite remove <symbol>... [--config-file FILE|--config-dir DIR] [--create]

  settings save [poster options]
  settings show [--config-file FILE|--config-dir DIR]
  settings export [--output FILE] [--overwrite]
  settings delete <item>... [--config-file FILE|--config-dir DIR]

  help [generate|themes|fonts|marks|settings]

Notes:
  Favorite/recent lists enable extended columns automatically; use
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

  Themes Locations:
    cli:      — themes from the directory supplied by "--themes-dir".
    settings: — themes from "<config-file directory>/themes",
                when an explicit --config-dir" or
                "GOMAPTOPOSTER_CONFIG_DIR" is active.
    current:  — themes from "themes/" under the current working directory.
    os:       — themes from the OS's settings themes directory.
    default:  — themes the come with the application.
    all:      — CLI, settings, current, OS, and embedded default themes.

  Generated posters are saved to the 'posters/' directory unless told otherwise.
`, command)

}

func Command(kind, command string) error {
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
  --theme, -t            Theme filename stem; repeat for multiple themes (default: terracotta)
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
  --themes-location      Theme source: cli, settings, current, os, default, or all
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

  Themes Locations:
    cli:      — themes from the directory supplied by "--themes-dir".
    settings: — themes from "<config-file directory>/themes",
                when an explicit --config-dir" or
                "GOMAPTOPOSTER_CONFIG_DIR" is active.
    current:  — themes from "themes/" under the current working directory.
    os:       — themes from the OS's settings themes directory.
    default:  — themes the come with the application.
    all:      — CLI, settings, current, OS, and embedded default themes.

  Generated posters are saved to the 'posters/' directory unless told otherwise.

  The legacy flag-only form remains supported: %[1]s --city <city> --country <country>
  Use --gpx instead of --city and --country when generating from a route.
`, command)
	case "theme", "themes":
		fmt.Printf(`
Usage:
  %[1]s themes list [options]
  %[1]s themes add <file-or-directory>... [options]
  %[1]s themes export <name> [options]

Examples:
  %[1]s themes list
  %[1]s themes add --create custom-theme.json
  %[1]s themes export noir > noir.json

Options:
  --config-file FILE      Settings JSON file
  --config-dir DIR        Settings directory containing config.json
  --themes-dir DIR        Additional custom theme directory
  --theme-location SOURCE Restrict theme listing/lookup to cli, settings, current, os, or default
  --help, -h              Show this help
  themes add:
    --ignore                Report invalid source files and continue with valid themes
    --keep                  Keep an existing same-name theme and report the duplicate
    --overwrite             Replace an existing theme and retain a backup
    --diff                  Show differences for duplicate theme names
    --quiet                 Suppress successful existing-theme result lines
    --create                Create a missing destination directory
    --keep-filename         Keep each source filename unchanged; warn on suspect characters
  themes export:
    --output FILE           Write JSON to a new file instead of stdout
    --themes-location SOURCE Restrict lookup to cli, settings, current, os, default, or all
  themes list:
    --themes-location SOURCE Restrict listing to cli, settings, current, os, default, or all

Notes:
  Locations:
    cli: Themes added in location specified in CLI argument
    settings: Themes added in location specified in settings
    current: Themes in the current folder's themes folder
    os: Themes added to the "OS" application themes
    default: Themes included with the application

  themes export refuses to overwrite an existing output file.

  Themes Locations:
    cli:      — themes from the directory supplied by "--themes-dir".
    settings: — themes from "<config-file directory>/themes",
                when an explicit --config-dir" or
                "GOMAPTOPOSTER_CONFIG_DIR" is active.
    current:  — themes from "themes/" under the current working directory.
    os:       — themes from the OS's settings themes directory.
    default:  — themes the come with the application.
    all:      — CLI, settings, current, OS, and embedded default themes.

`, command)
	case "font", "fonts":
		fmt.Printf(`
Usage:
  %[1]s fonts list [options]

Examples:
  %[1]s fonts list
  %[1]s fonts list --search "Roboto"

Options:
  --search TEXT            Filter by font family or filename
  --source SOURCE          Include app, cache, or system fonts (repeatable)
  --format FORMAT          Output format: table, csv, or markdown
  --sort SORT              Sort by source or name (default: source)
  --fonts-dir DIR          Cached font directory
  --config-file FILE       Settings JSON file
  --config-dir DIR         Settings directory containing config.json
  --help, -h               Show this help

Notes:
  Font searches are case-insensitive and inspect both family names and filenames.
  By default, app, cached, and system fonts are included. Source sorting orders
  entries as app, cache, then system.
`, command)
	case "mark", "marks":
		fmt.Printf(`
Usage:
  %[1]s marks list [options]
  %[1]s marks favorite add <symbol>... [options]
  %[1]s marks favorite remove <symbol>... [options]

Examples:
  %[1]s marks list --search arrow
  %[1]s marks list --favorites --format markdown
  %[1]s marks favorite add star-circle asterisk-8 --create
  %[1]s marks favorite remove star-circle

Options:
  --config-file FILE      Settings JSON file
  --config-dir DIR        Settings directory containing config.json
  --help, -h              Show this help
  marks list:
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
  marks favorite add/remove:
    <symbol>...             One or more symbol names or aliases
    --create                Create a missing settings directory

Notes:
  Favorite and recent lists enable extended columns automatically.
  Use --no-extended to suppress those columns.
`, command)
	case "setting", "settings":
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
  Delete items by their CLI names, including themes-location, distance, font-family, all-themes,
  and favorite-symbols.
`, command)
	default:
		return fmt.Errorf("unknown help topic %q", kind)
	}
	return nil
}
