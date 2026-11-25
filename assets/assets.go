// Package assets embeds the bundled theme JSON files, Roboto font faces, and
// the Noto Sans Symbols 2 mark font so
// the compiled binary is self-contained (no external themes/ or fonts/ dirs).
package assets

import "embed"

// FS holds the embedded theme JSONs (themes/*.json) and Roboto TTFs
// (fonts/*.ttf).
//
//go:embed themes/*.json fonts/*.ttf
var FS embed.FS
