package render

import "unicode"

// isLatinScript reports whether text is primarily Latin script, used to decide
// whether to apply uppercase + letter spacing to the city name. Reproduces
// is_latin_script (create_map_poster.py:114-144): true if >80% of alphabetic
// characters fall within the Latin Unicode ranges (< U+0250).
func isLatinScript(text string) bool {
	if text == "" {
		return true
	}
	var latin, totalAlpha int
	for _, r := range text {
		if unicode.IsLetter(r) {
			totalAlpha++
			if r < 0x250 {
				latin++
			}
		}
	}
	if totalAlpha == 0 {
		return true
	}
	return float64(latin)/float64(totalAlpha) > 0.8
}
