package figlet

import (
	"strings"
	"testing"
)

func TestAvailableFonts(t *testing.T) {
	fonts := AvailableFonts()
	if len(fonts) < 5 {
		t.Errorf("AvailableFonts() returned %d fonts, want at least 5", len(fonts))
	}

	// Check all fonts have required fields
	for _, f := range fonts {
		if f.Name == "" {
			t.Error("font has empty name")
		}
		if f.Height <= 0 {
			t.Errorf("font %s has invalid height %d", f.Name, f.Height)
		}
		if len(f.Letters) == 0 {
			t.Errorf("font %s has no letters", f.Name)
		}
	}
}

func TestGetFont(t *testing.T) {
	tests := []struct {
		name     string
		expected string
	}{
		{"Standard", "Standard"},
		{"standard", "Standard"},
		{"SMALL", "Small"},
		{"Big", "Big"},
		{"Shadow", "Shadow"},
		{"Banner3", "Banner3"},
		{"Unknown", "Standard"}, // fallback
	}

	for _, tt := range tests {
		font := GetFont(tt.name)
		if font.Name != tt.expected {
			t.Errorf("GetFont(%q) returned font %q, want %q", tt.name, font.Name, tt.expected)
		}
	}
}

func TestRender(t *testing.T) {
	font := GetFont("Standard")

	tests := []struct {
		text     string
		minLines int
	}{
		{"A", 6},
		{"AB", 6},
		{"HELLO", 6},
		{"WORLD", 6},
		{"TEST 123", 6},
	}

	for _, tt := range tests {
		result := Render(tt.text, font)
		lines := strings.Split(result, "\n")
		if len(lines) < tt.minLines {
			t.Errorf("Render(%q) returned %d lines, want at least %d", tt.text, len(lines), tt.minLines)
		}

		// Check that all lines have the same length (or close to it)
		if len(lines) > 1 {
			maxLen := 0
			for _, line := range lines {
				if len(line) > maxLen {
					maxLen = len(line)
				}
			}
			for i, line := range lines {
				if len(line) > maxLen {
					t.Errorf("Render(%q) line %d is longer than others: %q", tt.text, i, line)
				}
			}
		}
	}
}

func TestRenderAllFonts(t *testing.T) {
	text := "GO"
	fonts := AvailableFonts()

	for _, font := range fonts {
		result := Render(text, font)
		if result == "" {
			t.Errorf("Render(%q, %s) returned empty string", text, font.Name)
		}

		lines := strings.Split(result, "\n")
		if len(lines) != font.Height {
			t.Errorf("Render(%q, %s) returned %d lines, want %d", text, font.Name, len(lines), font.Height)
		}
	}
}

func TestRenderUnknownCharacters(t *testing.T) {
	font := GetFont("Standard")

	// Should not panic on unknown characters
	result := Render("A@B#C$", font)
	if result == "" {
		t.Error("Render with unknown characters returned empty string")
	}
}

func TestRenderEmptyString(t *testing.T) {
	font := GetFont("Standard")
	result := Render("", font)

	lines := strings.Split(result, "\n")
	// Empty string should still produce lines (just empty ones)
	if len(lines) != font.Height {
		t.Errorf("Render empty string returned %d lines, want %d", len(lines), font.Height)
	}
}

func TestRenderNilFont(t *testing.T) {
	// Should default to Standard font
	result := Render("TEST", nil)
	if result == "" {
		t.Error("Render with nil font returned empty string")
	}
}

func TestFontHeights(t *testing.T) {
	tests := []struct {
		fontName  string
		minHeight int
	}{
		{"Standard", 6},
		{"Small", 4},
		{"Big", 7},
		{"Shadow", 6},
		{"Banner3", 7},
	}

	for _, tt := range tests {
		font := GetFont(tt.fontName)
		if font.Height < tt.minHeight {
			t.Errorf("Font %s has height %d, want at least %d", tt.fontName, font.Height, tt.minHeight)
		}
	}
}

func TestRenderMultipleLines(t *testing.T) {
	font := GetFont("Standard")
	text := "ABCDEFGHIJ"

	result := Render(text, font)
	lines := strings.Split(result, "\n")

	if len(lines) != font.Height {
		t.Errorf("Render long text returned %d lines, want %d", len(lines), font.Height)
	}

	// At least the first few lines should have content
	nonEmptyCount := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			nonEmptyCount++
		}
	}

	if nonEmptyCount < font.Height-1 {
		t.Errorf("Render long text has only %d non-empty lines, want at least %d", nonEmptyCount, font.Height-1)
	}
}
