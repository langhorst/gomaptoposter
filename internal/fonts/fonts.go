// Package fonts loads the embedded Roboto faces and optionally downloads a
// Google Fonts family at runtime, replacing font_management.py. Faces are
// returned as a canvas.FontFamily ready for use by the renderer.
package fonts

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tdewolff/canvas"
	tdfont "github.com/tdewolff/font"
	"github.com/unstablebuild/fontinfo"

	"gomaptoposter/assets"
)

// Faces bundles the three weights used by the poster typography.
type Faces struct {
	Bold    *canvas.FontFamily
	Regular *canvas.FontFamily
	Light   *canvas.FontFamily
	Symbols *canvas.FontFamily
}

// LocalFont describes a usable installed font file.
type LocalFont struct {
	Family string
	Path   string
}

const (
	defaultCacheDir    = "fonts"
	httpTimeout        = 10 * time.Second
	defaultGoogleFonts = "https://fonts.googleapis.com/css2"
)

var (
	fontCacheDir        = defaultCacheDir
	googleFontsEndpoint = defaultGoogleFonts
	fontHTTPClient      = &http.Client{Timeout: httpTimeout}
)

func SetDir(requestedDir string) string {
	if requestedDir != "" {
		fontCacheDir = requestedDir
	}
	return fontCacheDir
}

// Load returns font faces. With an empty family (or "roboto") it loads the
// embedded Roboto faces; otherwise it downloads the named Google Fonts family,
// falling back to Roboto on any failure (mirrors load_fonts).
func Load(family string) (*Faces, error) {
	if family != "" && !strings.EqualFold(family, "roboto") {
		matches, err := FindLocal(family)
		if err != nil {
			return nil, err
		}
		if len(matches) > 1 {
			var names []string
			for _, m := range matches {
				names = append(names, fmt.Sprintf("%s (%s)", m.Family, m.Path))
			}
			return nil, fmt.Errorf("font %q is ambiguous; matches:\n  %s", family, strings.Join(names, "\n  "))
		}
		if len(matches) == 1 {
			fmt.Printf("✓ Using local font: %s\n", matches[0].Path)
			return loadLocal(matches[0])
		}
		fmt.Printf("Loading Google Font: %s\n", family)
		if f, err := downloadGoogleFont(family); err == nil {
			fmt.Printf("✓ Font '%s' loaded successfully\n", family)
			return f, nil
		} else {
			fmt.Printf("⚠ Failed to load '%s' (%v), falling back to Roboto\n", family, err)
		}
	}
	return loadRoboto()
}

// LoadStrict resolves a requested font without silently falling back to
// Roboto. It is used for mark-specific fonts, where an unavailable request
// should fail generation rather than change the poster unexpectedly.
func LoadStrict(family string) (*Faces, error) {
	if family == "" || strings.EqualFold(family, "roboto") {
		return loadRoboto()
	}
	matches, err := FindLocal(family)
	if err != nil {
		return nil, err
	}
	if len(matches) > 1 {
		var names []string
		for _, m := range matches {
			names = append(names, fmt.Sprintf("%s (%s)", m.Family, m.Path))
		}
		return nil, fmt.Errorf("font %q is ambiguous; matches:\n  %s", family, strings.Join(names, "\n  "))
	}
	if len(matches) == 1 {
		return loadLocal(matches[0])
	}
	return downloadGoogleFont(family)
}

// ListLocal returns installed fonts whose files can be decoded by the renderer.
func ListLocal() ([]LocalFont, error) {
	fonts, err := fontinfo.List()
	if err != nil {
		return nil, err
	}
	result := make([]LocalFont, 0, len(fonts))
	seen := map[string]bool{}
	for _, f := range fonts {
		key := f.Family + "\x00" + f.Path
		if seen[key] {
			continue
		}
		b, err := os.ReadFile(f.Path)
		if err != nil {
			continue
		}
		if _, err := tdfont.ToSFNT(b); err != nil {
			continue
		}
		seen[key] = true
		result = append(result, LocalFont{Family: f.Family, Path: f.Path})
	}
	sort.Slice(result, func(i, j int) bool {
		if strings.EqualFold(result[i].Family, result[j].Family) {
			return result[i].Path < result[j].Path
		}
		return strings.ToLower(result[i].Family) < strings.ToLower(result[j].Family)
	})
	return result, nil
}

var listLocalFonts = ListLocal

// FindLocal finds usable local fonts, preferring exact family matches and then
// matching the query against family names and filenames.
func FindLocal(query string) ([]LocalFont, error) {
	all, err := listLocalFonts()
	if err != nil {
		return nil, err
	}
	var exact, partial []LocalFont
	for _, f := range all {
		if strings.EqualFold(f.Family, query) {
			exact = append(exact, f)
			continue
		}
		if strings.Contains(strings.ToLower(f.Family), strings.ToLower(query)) || strings.Contains(strings.ToLower(filepath.Base(f.Path)), strings.ToLower(query)) {
			partial = append(partial, f)
		}
	}
	if len(exact) > 0 {
		return exact, nil
	}
	return partial, nil
}

func loadLocal(font LocalFont) (*Faces, error) {
	b, err := os.ReadFile(font.Path)
	if err != nil {
		return nil, err
	}
	f, err := familyFromBytes(font.Family, b)
	if err != nil {
		return nil, err
	}
	symbols, err := loadSymbols()
	if err != nil {
		return nil, err
	}
	return &Faces{Bold: f, Regular: f, Light: f, Symbols: symbols}, nil
}

func loadRoboto() (*Faces, error) {
	bold, err := familyFromEmbedded("Roboto-Bold", "fonts/Roboto-Bold.ttf")
	if err != nil {
		return nil, err
	}
	regular, err := familyFromEmbedded("Roboto-Regular", "fonts/Roboto-Regular.ttf")
	if err != nil {
		return nil, err
	}
	light, err := familyFromEmbedded("Roboto-Light", "fonts/Roboto-Light.ttf")
	if err != nil {
		return nil, err
	}
	symbols, err := loadSymbols()
	if err != nil {
		return nil, err
	}
	return &Faces{Bold: bold, Regular: regular, Light: light, Symbols: symbols}, nil
}

func loadSymbols() (*canvas.FontFamily, error) {
	return familyFromEmbedded("Noto Sans Symbols 2", "fonts/NotoSansSymbols2-Regular.ttf")
}

func familyFromEmbedded(name, path string) (*canvas.FontFamily, error) {
	b, err := assets.FS.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading embedded font %s: %w", path, err)
	}
	return familyFromBytes(name, b)
}

func familyFromBytes(name string, b []byte) (*canvas.FontFamily, error) {
	// ToSFNT transparently converts WOFF/WOFF2/EOT to SFNT; passes SFNT through.
	sfnt, err := tdfont.ToSFNT(b)
	if err != nil {
		return nil, fmt.Errorf("decoding font %s: %w", name, err)
	}
	fam := canvas.NewFontFamily(name)
	if err := fam.LoadFont(sfnt, 0, canvas.FontRegular); err != nil {
		return nil, fmt.Errorf("loading font %s: %w", name, err)
	}
	return fam, nil
}

var (
	fontFaceRe = regexp.MustCompile(`(?s)@font-face\s*\{(.*?)\}`)
	weightRe   = regexp.MustCompile(`font-weight:\s*(\d+)`)
	urlRe      = regexp.MustCompile(`url\((https://[^)]+\.(?:woff2|ttf))\)`)
)

// downloadGoogleFont fetches the css2 stylesheet for the family, extracts the
// per-weight font URLs, downloads/caches them, and returns the three faces.
// Reproduces download_google_font including closest-weight and duplication
// fallbacks.
func downloadGoogleFont(family string) (*Faces, error) {
	weights := []int{300, 400, 700}
	weightKey := map[int]string{300: "light", 400: "regular", 700: "bold"}

	safe := strings.ToLower(strings.ReplaceAll(family, " ", "_"))
	// If all three weights are already cached on disk, load them without any
	// network access (survives transient Google Fonts outages).
	if f, ok := loadCachedFamily(safe); ok {
		fmt.Println("  Using cached font files")
		return f, nil
	}

	css, err := fetchGoogleCSS(family, weights)
	if err != nil {
		return nil, err
	}

	weightURL := map[int]string{}
	for _, block := range fontFaceRe.FindAllStringSubmatch(css, -1) {
		wm := weightRe.FindStringSubmatch(block[1])
		um := urlRe.FindStringSubmatch(block[1])
		if wm == nil || um == nil {
			continue
		}
		if w, err := strconv.Atoi(wm[1]); err == nil {
			if _, seen := weightURL[w]; !seen {
				weightURL[w] = um[1]
			}
		}
	}
	if len(weightURL) == 0 {
		return nil, fmt.Errorf("no font URLs found in stylesheet")
	}

	if err := os.MkdirAll(fontCacheDir, 0o755); err != nil {
		return nil, err
	}

	families := map[string]*canvas.FontFamily{}
	for _, w := range weights {
		u, ok := weightURL[w]
		if !ok {
			u = closestWeightURL(weightURL, w)
		}
		if u == "" {
			continue
		}
		fam, err := loadOrDownload(safe, weightKey[w], u)
		if err != nil {
			fmt.Printf("  ⚠ Failed to download %s: %v\n", weightKey[w], err)
			continue
		}
		families[weightKey[w]] = fam
	}

	// Fill missing weights from whatever is available (regular preferred).
	if families["regular"] == nil {
		for _, v := range families {
			families["regular"] = v
			break
		}
	}
	if families["regular"] == nil {
		return nil, fmt.Errorf("no usable weights downloaded")
	}
	if families["bold"] == nil {
		families["bold"] = families["regular"]
	}
	if families["light"] == nil {
		families["light"] = families["regular"]
	}
	symbols, err := loadSymbols()
	if err != nil {
		return nil, err
	}
	return &Faces{Bold: families["bold"], Regular: families["regular"], Light: families["light"], Symbols: symbols}, nil
}

// loadCachedFamily loads previously downloaded weights from the fonts cache,
// trying both .ttf and .woff2 extensions. Returns ok only if at least the
// regular weight is present; missing bold/light are filled from regular.
func loadCachedFamily(safe string) (*Faces, bool) {
	load := func(weightKey string) *canvas.FontFamily {
		for _, ext := range []string{"woff2", "ttf"} {
			path := filepath.Join(fontCacheDir, fmt.Sprintf("%s_%s.%s", safe, weightKey, ext))
			if b, err := os.ReadFile(path); err == nil {
				if fam, err := familyFromBytes(safe+"_"+weightKey, b); err == nil {
					return fam
				}
			}
		}
		return nil
	}
	regular := load("regular")
	if regular == nil {
		return nil, false
	}
	bold := load("bold")
	if bold == nil {
		bold = regular
	}
	light := load("light")
	if light == nil {
		light = regular
	}
	symbols, err := loadSymbols()
	if err != nil {
		return nil, false
	}
	return &Faces{Bold: bold, Regular: regular, Light: light, Symbols: symbols}, true
}

func fetchGoogleCSS(family string, weights []int) (string, error) {
	ws := make([]string, len(weights))
	for i, w := range weights {
		ws[i] = strconv.Itoa(w)
	}
	q := url.Values{}
	q.Set("family", fmt.Sprintf("%s:wght@%s", family, strings.Join(ws, ";")))

	req, err := http.NewRequest(http.MethodGet, googleFontsEndpoint+"?"+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	// Mozilla UA yields woff2 (best compression); ToSFNT decodes it.
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := fontHTTPClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("google fonts HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

func closestWeightURL(m map[int]string, want int) string {
	best, bestDist, found := 0, 1<<30, false
	for w := range m {
		d := w - want
		if d < 0 {
			d = -d
		}
		if d < bestDist {
			best, bestDist, found = w, d, true
		}
	}
	if !found {
		return ""
	}
	return m[best]
}

func loadOrDownload(safe, weightKey, fontURL string) (*canvas.FontFamily, error) {
	ext := "ttf"
	if strings.HasSuffix(fontURL, ".woff2") {
		ext = "woff2"
	}
	path := filepath.Join(fontCacheDir, fmt.Sprintf("%s_%s.%s", safe, weightKey, ext))

	b, err := os.ReadFile(path)
	if err != nil {
		resp, derr := fontHTTPClient.Get(fontURL)
		if derr != nil {
			return nil, derr
		}
		defer resp.Body.Close()
		b, err = io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		_ = os.WriteFile(path, b, 0o644)
	}
	return familyFromBytes(safe+"_"+weightKey, b)
}
