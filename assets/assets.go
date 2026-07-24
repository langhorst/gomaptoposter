// Package assets embeds the bundled theme JSON files and Roboto font faces so
// the compiled binary is self-contained (no external themes/ or fonts/ dirs).
package assets

import "embed"

// FS holds the embedded theme JSONs (themes/*.json) and Roboto TTFs
// (fonts/Roboto-*.ttf).
//
//go:embed themes/*.json fonts/*.ttf
var FS embed.FS
