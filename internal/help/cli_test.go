package help

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestHelpUsesRequestedCommandName(t *testing.T) {
	output, err := captureOutput(t, func() error {
		return Command("theme", "poster-tool")
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "poster-tool themes list") || strings.Contains(output, "poster-tool theme list") || strings.Contains(output, "gomaptoposter themes list") {
		t.Fatalf("unexpected command-specific help: %s", output)
	}

	output, err = captureOutput(t, func() error {
		Usage("poster-tool")
		return nil
	})
	if !strings.Contains(output, "poster-tool --city") || strings.Contains(output, "gomaptoposter --city") {
		t.Fatalf("unexpected general help: %s", output)
	}
}

func TestCommandHasConsistentSections(t *testing.T) {
	for _, kind := range []string{"generate", "themes", "fonts", "marks", "settings"} {
		t.Run(kind, func(t *testing.T) {
			output, err := captureOutput(t, func() error {
				return Command(kind, "poster-tool")
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, section := range []string{"Usage:", "Examples:", "Options:", "Notes:"} {
				if !strings.Contains(output, section) {
					t.Errorf("help output missing %q: %s", section, output)
				}
			}
			if strings.Contains(output, "gomaptoposter") || !strings.Contains(output, "poster-tool") {
				t.Errorf("help output did not use supplied command name: %s", output)
			}
		})
	}
}

func TestSingularHelpTopicsRemainAccepted(t *testing.T) {
	for _, kind := range []string{"theme", "font", "mark", "setting"} {
		t.Run(kind, func(t *testing.T) {
			if _, err := captureOutput(t, func() error { return Command(kind, "poster-tool") }); err != nil {
				t.Fatalf("Command(%q): %v", kind, err)
			}
		})
	}
}

func captureOutput(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	callErr := fn()
	_ = w.Close()
	os.Stdout = old
	b, readErr := io.ReadAll(r)
	_ = r.Close()
	if callErr == nil {
		callErr = readErr
	}
	return string(b), callErr
}
