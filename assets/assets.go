// Package assets embeds the bundled theme JSON files, Roboto font faces, and
// the Noto Sans Symbols 2 mark font so
// the compiled binary is self-contained (no external themes/ or fonts/ dirs).
package assets

import "embed"

// FS holds embedded themes, fonts, and the mark symbol catalog.
//
//go:embed themes/*.json fonts/*.ttf marks/*.csv
var FS embed.FS
