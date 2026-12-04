# Custom Themes

Custom themes are JSON files stored as `<normalized-name>.json`. The `name`
value is the human-readable theme name and may contain uppercase letters and
spaces. When installed, it is lowercased and spaces are replaced with
underscores to create the filename stem. Letters, numbers, spaces, dashes, and
underscores are accepted (`[A-Za-z0-9_ -]+`). Theme lookup still uses the
filename stem, so `--theme night_run` selects a theme named `Night Run`. JSON
line (`//`) and block (`/* ... */`) comments are accepted.

By default, the filename stem is derived from `name` by lowercasing it,
replacing spaces with underscores, removing dashes and ampersands, and
collapsing repeated underscores. Pass `--keep-filename` to `themes add` to keep
the source filename stem unchanged instead; a warning is shown when it
contains suspect characters.

## Fields

The following fields are required and must contain `#RGB` or `#RRGGBB` colors:

| Field | Usage |
| --- | --- |
| `name` | Human-readable name; its sanitized normalized form is the default filename stem. |
| `description` | Text shown by `--list-themes`. |
| `bg` | Poster background. |
| `text` | Main title and label color. |
| `gradient_color` | Fade/gradient overlay color. |
| `water` | Water features. |
| `parks` | Parks and green spaces. |
| `road_motorway` | Motorways and motorway links. |
| `road_primary` | Trunks and primary roads. |
| `road_secondary` | Secondary roads. |
| `road_tertiary` | Tertiary roads. |
| `road_residential` | Residential, living-street, and unclassified roads. |
| `road_default` | Other road types. |

`route` is optional and controls the GPS trace accent color. If omitted, the
renderer uses the route flag or `#E63946`.

## Example

```json
{
  "name": "terracotta",
  "description": "Mediterranean warmth - burnt orange and clay tones on cream",
  "bg": "#F5EDE4",
  "text": "#8B4513",
  "gradient_color": "#F5EDE4",
  "water": "#A8C4C4",
  "parks": "#E8E0D0",
  "road_motorway": "#A0522D",
  "road_primary": "#B8653A",
  "road_secondary": "#C9846A",
  "road_tertiary": "#D9A08A",
  "road_residential": "#E5C4B0",
  "road_default": "#D9A08A"
}
```

Use `gomaptoposter themes add FILE.json` to install a theme or
`gomaptoposter themes export NAME` to export the selected theme. Use
`--ignore` to skip invalid source files, `--keep` to retain an existing
same-name theme, or `--overwrite` to replace it. Add `--diff` to show the
semantic JSON differences for duplicate names, or `--quiet` to suppress
successful existing-theme result lines.

Both the `name` value and normalized filename must be unique within a theme
directory. For example, `Night Run` and `Night_Run` cannot both be installed
because they normalize to the same filename.
