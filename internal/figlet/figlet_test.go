package figlet

import (
	"strings"
	"testing"
	"unicode/utf8"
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

// spacedTexts are banner inputs that all contain at least one space, plus the
// same texts with the spaces removed so the two can be compared.
var spacedTexts = [][2]string{
	{"A B", "AB"},
	{"H I", "HI"},
	{"HI THERE", "HITHERE"},
	{"AB CD", "ABCD"},
	{" A", "A"},
	{"A ", "A"},
	{"L I K E  T H I S", "LIKE THIS"},
}

// TestRenderSpacesKeepRowsAligned is the regression test for spaces breaking a
// banner. Every character is laid down in a fixed-width cell, so the grid must
// be rectangular: every row exactly font.Width(text) columns. A row that comes
// out shorter means some glyph's rows drifted out of column, and the shape
// renderer then shears the banner by positioning the short rows differently.
func TestRenderSpacesKeepRowsAligned(t *testing.T) {
	for _, font := range AvailableFonts() {
		for _, tt := range spacedTexts {
			for _, text := range []string{tt[0], tt[1]} {
				rows := strings.Split(RenderGrid(text, font), "\n")
				if len(rows) != font.Rows() {
					t.Errorf("RenderGrid(%q, %s) = %d rows, want %d", text, font.Name, len(rows), font.Rows())
					continue
				}
				want := font.Width(text)
				for i, row := range rows {
					if w := utf8.RuneCountInString(row); w != want {
						t.Errorf("RenderGrid(%q, %s): row %d is %d wide, want %d — banner is not aligned:\n%s",
							text, font.Name, i, w, want, RenderGrid(text, font))
						break
					}
				}
			}
		}
	}
}

// TestRenderTrimsTheGridOnly checks that Render is the grid with the trailing
// blanks removed: trimming must not move any ink, so the left edge of every row
// survives.
func TestRenderTrimsTheGridOnly(t *testing.T) {
	for _, font := range AvailableFonts() {
		for _, tt := range spacedTexts {
			text := tt[0]
			grid := strings.Split(RenderGrid(text, font), "\n")
			out := strings.Split(Render(text, font), "\n")
			if len(out) != len(grid) {
				t.Fatalf("Render(%q, %s) = %d rows, grid has %d", text, font.Name, len(out), len(grid))
			}
			for i := range grid {
				if want := strings.TrimRight(grid[i], " "); out[i] != want {
					t.Errorf("Render(%q, %s) row %d = %q, want %q", text, font.Name, i, out[i], want)
				}
				if firstInkFrom(grid[i], 0) != firstInkFrom(out[i], 0) {
					t.Errorf("Render(%q, %s) row %d moved its ink: grid %q, rendered %q",
						text, font.Name, i, grid[i], out[i])
				}
			}
		}
	}
}

// fontMeasuresWordGap reports whether the "A B" rendering is something the
// space-gap tests below can measure: the space cell must be blank (a handful
// of real installed fonts — ticksslant, contrast, ... — draw their space as a
// diagonal or a rule, which legitimately narrows the gap), and at least one
// of the two letters must carry art (mshebrew210 and friends have no Latin
// glyphs at all, so their banner is blank and there is no ink to measure
// between). Such fonts are skipped, not treated as broken.
func fontMeasuresWordGap(f *Font) bool {
	for _, row := range f.Letters[' '] {
		if strings.TrimRight(row, " ") != "" {
			return false
		}
	}
	for _, ch := range []rune{'A', 'B'} {
		for _, row := range f.Letters[ch] {
			if strings.TrimRight(row, " ") != "" {
				return true
			}
		}
	}
	return false
}

// TestRenderSpaceOccupiesAWholeCell checks that a space reads as a word gap
// rather than a sliver: the blank run it leaves between two words is at least a
// whole character cell wide.
func TestRenderSpaceOccupiesAWholeCell(t *testing.T) {
	for _, font := range AvailableFonts() {
		if !fontMeasuresWordGap(font) {
			continue // see fontMeasuresWordGap
		}
		cell := font.CellWidth()
		rows := strings.Split(Render("A B", font), "\n")
		widest := 0
		for _, row := range rows {
			if gap := spaceRunBetweenInk(row); gap > widest {
				widest = gap
			}
		}
		if widest < cell {
			t.Errorf("Render(%q, %s): the space leaves a %d column gap, want at least %d (one cell):\n%s",
				"A B", font.Name, widest, cell, Render("A B", font))
		}
	}
}

// TestRenderSpaceColumnsAreStable checks the cell grid directly: the second
// word of "A B" starts exactly one whole cell (plus the letter spacing) later
// than the second word of "AB", on every row.
func TestRenderSpaceColumnsAreStable(t *testing.T) {
	for _, font := range AvailableFonts() {
		if !fontMeasuresWordGap(font) {
			continue // see fontMeasuresWordGap
		}
		step := font.CellWidth() + 1 // one cell plus the spacing between cells
		withSpace := strings.Split(Render("A B", font), "\n")
		without := strings.Split(Render("AB", font), "\n")
		for i := range withSpace {
			// Compare where the *second* word starts: one cell in, the other two.
			a, b := firstInkFrom(withSpace[i], step), firstInkFrom(without[i], step)
			if a < 0 && b < 0 {
				continue
			}
			if a-b != step {
				t.Errorf("Render(%q, %s) row %d: the second word starts %d columns later than in \"AB\", want %d:\n%s",
					"A B", font.Name, i, a-b, step, Render("A B", font))
			}
		}
	}
}

// TestFontWidthCountsSpaces covers the width arithmetic: a space has to be
// charged the same cell as any other character, and each extra character costs
// exactly one cell plus the spacing.
func TestFontWidthCountsSpaces(t *testing.T) {
	for _, font := range AvailableFonts() {
		cell := font.CellWidth()
		if got := font.Width(" "); got != cell {
			t.Errorf("%s.Width(\" \") = %d, want %d (one cell)", font.Name, got, cell)
		}
		if got := font.Width(""); got != 0 {
			t.Errorf("%s.Width(\"\") = %d, want 0", font.Name, got)
		}
		if got := font.Width("A"); got != cell {
			t.Errorf("%s.Width(\"A\") = %d, want %d", font.Name, got, cell)
		}
		if got, want := font.Width("A B")-font.Width("AB"), cell+1; got != want {
			t.Errorf("%s: adding a space widens the banner by %d, want %d", font.Name, got, want)
		}
		if got, want := font.Width("A  B")-font.Width("A B"), cell+1; got != want {
			t.Errorf("%s: another space widens the banner by %d, want %d (one cell plus spacing)", font.Name, got, want)
		}
		// Width must describe what Render actually lays out, spaces included.
		if got, want := font.Width("HI THERE"), font.Width("HITHERE")+cell+1; got != want {
			t.Errorf("%s.Width(\"HI THERE\") = %d, want %d", font.Name, got, want)
		}
	}
}

// TestFontHeightMatchesGlyphRows guards the row count: a font whose Height is
// out of step with its glyphs silently drops the bottom row of every letter, or
// emits a blank one.
func TestFontHeightMatchesGlyphRows(t *testing.T) {
	for _, font := range AvailableFonts() {
		for ch, glyph := range font.Letters {
			if len(glyph) != font.Height {
				t.Errorf("font %s: glyph %q has %d rows, font height is %d",
					font.Name, string(ch), len(glyph), font.Height)
			}
		}
	}
}

// spaceRunBetweenInk returns the longest run of blank columns that sits between
// the first and the last non-blank column of a rendered row.
func spaceRunBetweenInk(row string) int {
	runes := []rune(row)
	first, last := -1, -1
	for i, r := range runes {
		if r != ' ' {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return 0
	}
	best, run := 0, 0
	for i := first; i <= last; i++ {
		if runes[i] == ' ' {
			run++
			if run > best {
				best = run
			}
			continue
		}
		run = 0
	}
	return best
}

// firstInkFrom returns the column of the leftmost non-blank character at or
// after column from, or -1 when nothing follows.
func firstInkFrom(row string, from int) int {
	for i, r := range []rune(row) {
		if i >= from && r != ' ' {
			return i
		}
	}
	return -1
}
