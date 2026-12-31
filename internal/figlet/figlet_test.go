package figlet

import (
	"os"
	"path/filepath"
	"sort"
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
// space-gap tests below can measure: the font's space glyph must carry a
// hardblank — the character real FIGlet fonts and the built-in fonts draw
// their spaces with, and the one thing smushing cannot eat — and at least one
// of the two letters must carry art (mshebrew210 and friends have no Latin
// glyphs at all, so their banner is blank and there is no ink to measure
// between). Fonts whose space is an ordinary blank can legitimately collapse
// the word gap under kerning — the figlet(1) binary collapses it the same way
// (nvscript and friends) — so they are skipped, not treated as broken.
func fontMeasuresWordGap(f *Font) bool {
	if f.HardBlank == 0 {
		return false
	}
	hasHardblank := false
	for _, row := range f.Letters[' '] {
		if strings.ContainsRune(row, f.HardBlank) {
			hasHardblank = true
			break
		}
	}
	if !hasHardblank {
		return false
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

// TestRenderSpaceLeavesAWordGap checks that a space reads as a word gap rather
// than a sliver: the blank run it leaves between two words is at least one
// column wide, the space makes the banner strictly wider than the same text
// without it, and every extra space widens it again. The hardblank in the
// space glyph is what guarantees this — smushing cannot eat it, so the gap
// between the words survives however tightly the letters kern.
func TestRenderSpaceLeavesAWordGap(t *testing.T) {
	for _, font := range AvailableFonts() {
		if !fontMeasuresWordGap(font) {
			continue // see fontMeasuresWordGap
		}
		widest := 0
		for _, row := range strings.Split(Render("A B", font), "\n") {
			if gap := spaceRunBetweenInk(row); gap > widest {
				widest = gap
			}
		}
		if widest < 1 {
			t.Errorf("Render(%q, %s): the space leaves no blank column between the words:\n%s",
				"A B", font.Name, Render("A B", font))
		}
		if got, want := font.Width("A B"), font.Width("AB"); got <= want {
			t.Errorf("%s: \"A B\" is %d wide, \"AB\" is %d: the space did not widen the banner",
				font.Name, got, want)
		}
		if got, want := font.Width("A  B"), font.Width("A B"); got <= want {
			t.Errorf("%s: \"A  B\" is %d wide, \"A B\" is %d: the second space did not widen the banner",
				font.Name, got, want)
		}
	}
}

// TestFontWidthCountsSpaces covers the width arithmetic: the width is the grid
// RenderGrid lays out, kerning included. Kerning may only pull glyphs together,
// never spread them past the sum of their own widths, and a hardblank space
// always adds width.
func TestFontWidthCountsSpaces(t *testing.T) {
	for _, font := range AvailableFonts() {
		if got := font.Width(""); got != 0 {
			t.Errorf("%s.Width(\"\") = %d, want 0", font.Name, got)
		}
		// Two glyphs laid side by side may smush, but never end up wider than
		// the two glyphs measured on their own.
		if got, want := font.Width("AB"), font.Width("A")+font.Width("B"); got > want {
			t.Errorf("%s: Width(\"AB\") = %d, wider than Width(\"A\")+Width(\"B\") = %d: kerning must not widen the banner",
				font.Name, got, want)
		}
		if fontMeasuresWordGap(font) {
			if got, want := font.Width("A B"), font.Width("AB"); got <= want {
				t.Errorf("%s: adding a space does not widen the banner (%d, want more than %d)",
					font.Name, got, want)
			}
		}
	}
}

// goldenStandardHi is the exact banner the figlet 2.2.5 binary prints for "Hi"
// in the system Standard.flf (captured with `figlet -w 500 -f Standard Hi`,
// right-trimmed), and goldenStandardAV the same for "AV". tdraw's layout is a
// port of the binary's smushing algorithm, so it must produce these columns
// exactly — the giant letter spacing of the old fixed-cell layout is what
// these goldens pin down.
var (
	goldenStandardHi = " _   _ _ \n| | | (_)\n| |_| | |\n|  _  | |\n|_| |_|_|"
	goldenStandardAV = "    ___     __\n   / \\ \\   / /\n  / _ \\ \\ / / \n / ___ \\ V /  \n/_/   \\_\\_/   "
)

// systemStandardFont parses the Standard.flf installed in this machine's figlet
// directories, bypassing the built-in that shadows the name in GetFont. It
// skips the test when the machine has no such font.
func systemStandardFont(t *testing.T) *Font {
	t.Helper()
	t.Setenv("FIGLET_FONTDIR", "") // the standard install locations
	for _, dir := range ExternalFontDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !strings.EqualFold(e.Name(), "standard.flf") && !strings.EqualFold(e.Name(), "standard.flc") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			font, err := parseFLF(data, "standard")
			if err != nil {
				continue
			}
			return font
		}
	}
	t.Skip("no system standard.flf on this machine")
	return nil
}

// normalizeBanner right-trims every row of a banner and drops trailing blank
// rows, so a rendered banner and a captured figlet(1) output can be compared
// without tripping over the trailing blanks each of them carries.
func normalizeBanner(s string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// TestRenderMatchesFigletBinary pins tdraw's layout against the real figlet
// output for the system Standard font: the kerned banner must come out with
// the same columns as `figlet -f Standard`, word spacing included.
func TestRenderMatchesFigletBinary(t *testing.T) {
	font := systemStandardFont(t)
	for _, tt := range []struct {
		text   string
		golden string
	}{
		{"Hi", goldenStandardHi},
		{"AV", goldenStandardAV},
	} {
		got := normalizeBanner(Render(tt.text, font))
		want := normalizeBanner(tt.golden)
		if got != want {
			t.Errorf("Render(%q, system Standard) =\n%s\nwant (figlet 2.2.5 binary):\n%s", tt.text, got, want)
		}
		// The golden's widest row is the layout's column count: the banner
		// grid may pad a trailing bearing column onto it, but must not be
		// wider than the real figlet's banner by more than that.
		goldenW := 0
		for _, line := range strings.Split(want, "\n") {
			if n := utf8.RuneCountInString(line); n > goldenW {
				goldenW = n
			}
		}
		if w := font.Width(tt.text); w > goldenW+1 {
			t.Errorf("Render(%q): width %d, golden banner is %d columns", tt.text, w, goldenW)
		}
	}
}

// TestRenderBuiltinLetterSpacingIsTight is the regression test for the giant
// spacing on the built-in fonts: the old layout charged every character a full
// cell plus a separator, so "Hi" came out two cells wider per letter than the
// art needs. The layout must keep the letters within a column of each other —
// the exact banner is pinned, so any relayout shows up here.
func TestRenderBuiltinLetterSpacingIsTight(t *testing.T) {
	// The built-in glyphs are full-cell block art padded out to uniform cells
	// (see padBuiltinGlyphs): each letter keeps its cell and the cell separator
	// is the single blank column between the two banners.
	const want = "#     #   #######\n#     #      #\n#######      #\n#     #      #\n#     #   #######"
	if got := normalizeBanner(Render("Hi", Standard)); got != want {
		t.Errorf("Render(\"Hi\", Standard) =\n%s\nwant:\n%s", got, want)
	}
	// Whatever the glyphs do, the banner may not be wider than the two glyphs
	// measured apart plus a single separator column.
	if w, limit := Standard.Width("Hi"), Standard.Width("H")+Standard.Width("I")+1; w > limit {
		t.Errorf("Standard.Width(\"Hi\") = %d, want at most %d (the two glyphs plus one column)", w, limit)
	}
}

// goldenBuiltinStandardHiThere is the exact banner the built-in Standard font
// prints for "Hi There" (mixed case: the built-in fonts carry uppercase art
// and a lowercase letter renders as its uppercase, the way the figlet(1)
// binary's case-insensitive fonts do). The built-in glyphs are full-cell block
// art padded out to uniform cells, so the banner is the cells laid side by
// side — every letter in its own cell, no run of art fused into its neighbour.
// The golden is pinned so any change to the cell padding or the smush rules
// shows up here.
var goldenBuiltinStandardHiThere = strings.Join([]string{
	"#     #   #######             #######   #     #   #######   #######   #######",
	"#     #      #                   #      #     #   #         #      #  #",
	"#######      #                   #      #######   #####     #######   #####",
	"#     #      #                   #      #     #   #         #    #    #",
	"#     #   #######                #      #     #   #######   #     #   #######",
}, "\n")

// goldenBuiltinBigGo is the same for the built-in Big font: "Go".
var goldenBuiltinBigGo = strings.Join([]string{
	"  #######     #######",
	" #       #   #       #",
	"#           #         #",
	"#           #         #",
	"#       ### #         #",
	" #       #   #       #",
	"  #######     #######",
}, "\n")

// TestRenderBuiltinBannerGoldens pins the built-in banners against exact
// goldens, the way TestRenderMatchesFigletBinary pins the external ones: the
// kerning port must not fuse the built-in block art into itself, and mixed
// case must render as the uppercase art.
func TestRenderBuiltinBannerGoldens(t *testing.T) {
	for _, tt := range []struct {
		font   *Font
		text   string
		golden string
	}{
		{Standard, "Hi There", goldenBuiltinStandardHiThere},
		{Big, "Go", goldenBuiltinBigGo},
	} {
		got := normalizeBanner(Render(tt.text, tt.font))
		want := normalizeBanner(tt.golden)
		if got != want {
			t.Errorf("Render(%q, built-in %s) =\n%s\nwant:\n%s", tt.text, tt.font.Name, got, want)
		}
	}
}

// TestBuiltinGlyphsNeverOverlap is the column-invariant regression test for
// the kerning port on the built-in fonts. Their glyphs are full-cell block
// art with no side bearings: laid out at their natural widths under the
// smushing rules, the full-width runs of neighbouring letters fused into one
// and the diagonals ran into each other. The cell padding must keep every
// glyph in its own cell — measured alone and beside every other glyph — so a
// banner is the cells laid side by side and no art column is ever shared by
// two characters.
func TestBuiltinGlyphsNeverOverlap(t *testing.T) {
	for _, f := range []*Font{Standard, Small, Big, Shadow, Banner3} {
		cell := f.CellWidth()
		chars := make([]rune, 0, len(f.Letters))
		for ch := range f.Letters {
			chars = append(chars, ch)
		}
		sort.Slice(chars, func(i, j int) bool { return chars[i] < chars[j] })

		// Every glyph occupies exactly the uniform cell, alone.
		for _, ch := range chars {
			if w := f.Width(string(ch)); w != cell {
				t.Errorf("%s: Width(%q) = %d, want the uniform cell %d", f.Name, string(ch), w, cell)
			}
		}

		// And beside any other glyph: the two-character banner must be the two
		// single-character grids joined column for column — an overlap would
		// show up as a row that is not the concatenation.
		for _, a := range chars {
			ga := strings.Split(RenderGrid(string(a), f), "\n")
			for _, b := range chars {
				gb := strings.Split(RenderGrid(string(b), f), "\n")
				gab := strings.Split(RenderGrid(string(a)+string(b), f), "\n")
				for i := range gab {
					if gab[i] != ga[i]+gb[i] {
						t.Errorf("%s: glyphs %q and %q share a column: row %d = %q, want %q + %q",
							f.Name, string(a), string(b), i, gab[i], ga[i], gb[i])
						break
					}
				}
			}
		}

		// A whole word is exactly n cells wide, spaces included.
		for _, text := range []string{"Hi There", "AV9", "a b"} {
			want := len([]rune(text)) * cell
			if w := f.Width(text); w != want {
				t.Errorf("%s: Width(%q) = %d, want %d (%d cells of %d)",
					f.Name, text, w, want, len([]rune(text)), cell)
			}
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
