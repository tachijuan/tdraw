package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/figlet"
	"github.com/juan/tdraw/internal/model"
)

// writeEditFixtureFont writes a directory holding one external figlet font and
// points FIGLET_FONTDIR at it, so the composer tests have a known external
// font regardless of what the machine has installed. The font is two rows
// tall and every glyph is two columns wide ("%c1"/"%c2" style artwork), which
// states the banner widths exactly. Its header declares Old_Layout -1 — no
// smushing at all — so the banner is the glyphs concatenated and the layout is
// predictable. The external font cache is reset before and after.
func writeEditFixtureFont(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	var codes []int
	for c := 32; c <= 126; c++ {
		codes = append(codes, c)
	}
	codes = append(codes, 196, 214, 220, 228, 246, 252, 223)
	var body strings.Builder
	for _, code := range codes {
		if code == 32 {
			// space: two hardblanks, printed as two spaces
			fmt.Fprintf(&body, "$$@\n$@@\n")
			continue
		}
		fmt.Fprintf(&body, "%c1@\n%c2@@\n", code, code)
	}
	content := "flf2a$ 2 2 12 -1 1\n# edit fixture\n" + body.String()
	if err := os.WriteFile(filepath.Join(dir, "editfixture.flf"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FIGLET_FONTDIR", dir)
	figlet.ResetExternalFonts()
	t.Cleanup(figlet.ResetExternalFonts)
}

// composeBanner types text into a figlet composer anchored at (10,5) and
// commits it with Enter, leaving the banner shape in the document.
func composeBanner(t *testing.T, m *appModel, text string) *appModel {
	t.Helper()
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	if !m.figletPending {
		t.Fatal("click did not start the figlet composer")
	}
	m = typeRunes(t, m, text)
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1", len(m.doc.Shapes))
	}
	return m
}

// doubleClickBanner double-clicks the banner at (10,5) in select mode and
// returns the model with the composer re-opened on it.
func doubleClickBanner(t *testing.T, m *appModel) *appModel {
	t.Helper()
	m = sendKey(t, m, "v")
	m.lastClickTime = time.Now()
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	if !m.figletPending {
		t.Fatal("double-click did not re-open the banner for editing")
	}
	return m
}

// TestAppFigletDoubleClickEditRoundTrip verifies the double-click re-edit path
// round-trips a built-in-font banner: the composer re-opens with the banner's
// original text, and Enter regenerates an equivalent banner in place — the old
// shape is replaced rather than duplicated, the source text survives, and the
// content matches what the current font renders for that text.
func TestAppFigletDoubleClickEditRoundTrip(t *testing.T) {
	const text = "Hi There"
	m := newApp(t)
	m = composeBanner(t, m, text)

	m = doubleClickBanner(t, m)
	if m.figletBuf != text {
		t.Errorf("edit buffer = %q, want %q", m.figletBuf, text)
	}
	if m.figletEditID == "" {
		t.Error("re-edit did not record the shape it replaces")
	}

	// Enter without changing anything regenerates an equivalent banner.
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes after re-edit = %d, want 1 (the old banner replaced, not duplicated)", len(m.doc.Shapes))
	}
	s := m.doc.Shapes[0]
	if s.Source != text {
		t.Errorf("re-generated source = %q, want %q", s.Source, text)
	}
	if want := m.figlet.Generate(text); strings.Join(s.Content, "\n") != want {
		t.Errorf("re-generated banner =\n%s\nwant:\n%s", strings.Join(s.Content, "\n"), want)
	}

	// And editing the text to something else regenerates that instead.
	m = doubleClickBanner(t, m)
	m = typeRunes(t, m, "X")
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 || m.doc.Shapes[0].Source != text+"X" {
		t.Fatalf("edited banner source = %q, want %q", m.doc.Shapes[0].Source, text+"X")
	}
	if want := m.figlet.Generate(text + "X"); strings.Join(m.doc.Shapes[0].Content, "\n") != want {
		t.Errorf("edited banner =\n%s\nwant:\n%s", strings.Join(m.doc.Shapes[0].Content, "\n"), want)
	}
}

// TestAppFigletDoubleClickEditExternalFont runs the same round trip on an
// external font discovered through FIGLET_FONTDIR: the composer re-opens with
// the original text and regenerates it in the external font.
func TestAppFigletDoubleClickEditExternalFont(t *testing.T) {
	writeEditFixtureFont(t)
	const text = "Ab9" // mixed case: 'b' falls back to the font's 'B' art
	m := newApp(t)
	m.figlet.SetFont("editfixture")
	m = composeBanner(t, m, text)

	font := figlet.GetFont("editfixture")
	if font.Name != "editfixture" {
		t.Fatalf("GetFont(editfixture) = %q", font.Name)
	}

	m = doubleClickBanner(t, m)
	if m.figletBuf != text {
		t.Errorf("edit buffer = %q, want %q", m.figletBuf, text)
	}
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes after re-edit = %d, want 1", len(m.doc.Shapes))
	}
	s := m.doc.Shapes[0]
	if s.Source != text {
		t.Errorf("re-generated source = %q, want %q", s.Source, text)
	}
	if want := figlet.Render(text, font); strings.Join(s.Content, "\n") != want {
		t.Errorf("re-generated banner =\n%s\nwant:\n%s", strings.Join(s.Content, "\n"), want)
	}
}

// figletPreviewBox reports the screen columns of the composer preview box's
// borders: it scans the view rows the box occupies for the dash glyph and
// returns the leftmost and rightmost dash columns found there.
func figletPreviewBox(t *testing.T, m *appModel) (left, right int) {
	t.Helper()
	dash := '·'
	if model.ASCIIOnly() {
		dash = '.'
	}
	previewText := m.figletBuf
	if previewText == "" {
		previewText = "text"
	}
	h := len(strings.Split(m.figlet.Generate(previewText), "\n")) + 2
	plain := strings.Split(stripANSI(m.View()), "\n")
	y0 := m.figletY - m.cv.ViewportY - 1 + m.headerH
	found := false
	for y := y0; y < y0+h && y < len(plain); y++ {
		for x, r := range []rune(plain[y]) {
			if r != dash {
				continue
			}
			if !found || x < left {
				left = x
			}
			found = true
			if x > right {
				right = x
			}
		}
	}
	if !found {
		t.Fatal("no preview box border found in the view")
	}
	return left, right
}

// assertFigletPreviewFitsBanner checks the live composer preview carries no
// phantom padding to the right of the text: the caret sits at the banner's
// real width (where the next character lands), and the preview box is the
// banner's real width plus at most the caret's own cell.
func assertFigletPreviewFitsBanner(t *testing.T, m *appModel, what string) {
	t.Helper()
	banner := m.figlet.Generate(m.figletBuf)
	bannerW := 0
	for _, l := range strings.Split(banner, "\n") {
		if w := lipglossWidth(l); w > bannerW {
			bannerW = w
		}
	}
	carets := findCarets(t, m.View())
	if len(carets) != 1 {
		t.Fatalf("%s: caret cells = %d, want exactly 1:\n%q", what, len(carets), stripANSI(m.View()))
	}
	x0 := m.figletX - m.cv.ViewportX - 1
	caretCol := carets[0].col - x0 - 1
	// The caret sits at the width the typed text already occupies, clamped to
	// the banner's rendered right edge.
	wantCol := m.figlet.Font().CaretColumn(m.figletBuf, len([]rune(m.figletBuf)))
	if wantCol > bannerW {
		wantCol = bannerW
	}
	if caretCol != wantCol {
		t.Errorf("%s: caret column = %d, want %d (the banner's real width)", what, caretCol, wantCol)
	}
	left, right := figletPreviewBox(t, m)
	inner := right - left - 1
	if inner > bannerW+1 {
		t.Errorf("%s: preview box is %d columns inside, banner is %d: %d blank columns padded to the right of the text",
			what, inner, bannerW, inner-bannerW)
	}
	if inner < bannerW {
		t.Errorf("%s: preview box is %d columns inside, smaller than the banner's %d", what, inner, bannerW)
	}
}

// TestAppFigletPreviewFitsBanner checks the composer preview keeps the box on
// the banner for a built-in font and for an external one, before and after
// cycling fonts with Tab. The old caret estimate charged every character one
// cell plus the letter spacing, so the box grew far past the kerned banner and
// padded the preview with blank columns to the right of the text.
func TestAppFigletPreviewFitsBanner(t *testing.T) {
	writeEditFixtureFont(t)

	// Built-in font.
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "Hi There")
	assertFigletPreviewFitsBanner(t, m, "built-in Standard")

	// Cycle fonts with Tab into the external fixture (the font after the last
	// built-in) and re-check: the buffer is unchanged, the preview must still
	// hug the banner under a different font's advance widths.
	for i := 0; i < 5; i++ {
		m = sendKey(t, m, "tab")
	}
	if m.figlet.FontName() != "editfixture" {
		t.Fatalf("font after cycling = %q, want editfixture", m.figlet.FontName())
	}
	assertFigletPreviewFitsBanner(t, m, "external editfixture")

	// And cycling back into the built-ins keeps the box tight too: one more
	// Tab wraps from the last external font to the first built-in.
	m = sendKey(t, m, "tab")
	if m.figlet.FontName() != "Standard" {
		t.Fatalf("font after cycling back = %q, want Standard", m.figlet.FontName())
	}
	assertFigletPreviewFitsBanner(t, m, "built-in Standard again")
}

// TestAppFigletPreviewCaretTracksCaretIndex checks the caret follows the text
// at the real layout column when it sits mid-text: moving the caret left must
// pull it back to the width of the prefix before it.
func TestAppFigletPreviewCaretTracksCaretIndex(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "Hi There")

	font := m.figlet.Font()
	endCol := font.CaretColumn(m.figletBuf, len([]rune(m.figletBuf)))

	m = sendSpecial(t, m, tea.KeyHome)
	if got := font.CaretColumn(m.figletBuf, 0); got != 0 {
		t.Fatalf("caret column at the start = %d, want 0", got)
	}
	// The preview caret sits at column 0 with the text still in front of it.
	carets := findCarets(t, m.View())
	if len(carets) != 1 {
		t.Fatalf("caret cells = %d, want 1", len(carets))
	}
	x0 := m.figletX - m.cv.ViewportX - 1
	if col := carets[0].col - x0 - 1; col != 0 {
		t.Errorf("preview caret column = %d, want 0", col)
	}

	// One step right of the start lands at the width of the first character.
	m = sendSpecial(t, m, tea.KeyRight)
	want := font.CaretColumn(m.figletBuf, 1)
	carets = findCarets(t, m.View())
	if len(carets) != 1 {
		t.Fatalf("caret cells = %d, want 1", len(carets))
	}
	if col := carets[0].col - x0 - 1; col != want {
		t.Errorf("preview caret column after one step right = %d, want %d", col, want)
	}
	if endCol <= want {
		t.Errorf("end column %d does not advance past the first character's column %d", endCol, want)
	}
}
