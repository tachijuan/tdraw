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

// canvasRows returns the rows of a frame that belong to the drawing canvas: the
// tool bar above it and the status line below are left out, so two frames can be
// compared on what they draw rather than on which tool is active.
func canvasRows(t *testing.T, m *appModel) []string {
	t.Helper()
	lines := strings.Split(stripANSI(m.View()), "\n")
	return lines[m.headerH : len(lines)-1]
}

// TestAppFigletClickAcceptsCompositionAndSelectsTarget checks that a click while
// a banner is being composed accepts it instead of discarding it: the banner is
// generated where it was anchored, the composer hands over to the select tool,
// and the click's own select action then runs on whatever was clicked.
func TestAppFigletClickAcceptsCompositionAndSelectsTarget(t *testing.T) {
	m := newApp(t)
	box := model.NewShape(model.ShapeRect, 60, 10, 10, 5)
	m.doc.AddShape(box)

	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "Hello")
	// Click the rectangle instead of pressing Enter.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 65, 12)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 65, 12)

	if m.figletPending {
		t.Error("the composer is still open after the click accepted it")
	}
	if len(m.doc.Shapes) != 2 {
		t.Fatalf("shapes = %d, want the composed banner plus the rectangle", len(m.doc.Shapes))
	}
	// The composed text became a banner at the anchor the placement click set.
	var banner *model.Shape
	for i := range m.doc.Shapes {
		if s := &m.doc.Shapes[i]; s.Source != "" {
			banner = s
		}
	}
	if banner == nil {
		t.Fatal("the composed text was lost: no banner in the document")
	}
	if banner.Source != "Hello" {
		t.Errorf("banner source = %q, want %q", banner.Source, "Hello")
	}
	// The placement click landed on screen (10,5), i.e. world (10,4) under the
	// tool bar: the banner has to be generated there, not where the click that
	// accepted it landed.
	if banner.X != 10 || banner.Y != 4 {
		t.Errorf("banner anchored at (%d,%d), want (10,4)", banner.X, banner.Y)
	}
	if want := m.figlet.Generate("Hello"); strings.Join(banner.Content, "\n") != want {
		t.Errorf("banner =\n%s\nwant:\n%s", strings.Join(banner.Content, "\n"), want)
	}
	// The click was not swallowed: it selected what it landed on, with the
	// select tool active as every other creation hand-off leaves it.
	if key := m.tm.Active().Key(); key != "v" {
		t.Errorf("active tool = %q, want the select tool", key)
	}
	if id := m.sel.SelectedID(); id != box.ID {
		t.Errorf("selected %q, want the clicked rectangle %q", id, box.ID)
	}
}

// TestAppFigletClickAcceptanceIsOneUndoStep checks the click's acceptance and
// its select press are not folded into one gesture that has to be undone twice:
// the banner is its own undo step, so a single ctrl+z takes it back out.
func TestAppFigletClickAcceptanceIsOneUndoStep(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "Hello")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 40, 12)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 40, 12)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want the composed banner", len(m.doc.Shapes))
	}

	m = sendKey(t, m, "ctrl+z")
	if len(m.doc.Shapes) != 0 {
		t.Fatalf("shapes after one undo = %d, want the generated banner removed", len(m.doc.Shapes))
	}
	if m.figletPending {
		t.Error("undo left the composer open")
	}
}

// TestAppFigletEmptyBufferClickReAnchors pins the other half of the click
// behaviour: with nothing composed there is nothing to accept, so the click
// moves the anchor and the composer stays open.
func TestAppFigletEmptyBufferClickReAnchors(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "abc")
	for range "abc" {
		m = sendSpecial(t, m, tea.KeyBackspace)
	}
	if m.figletBuf != "" {
		t.Fatalf("buffer = %q, want it cut back to empty", m.figletBuf)
	}

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 30, 8)
	if !m.figletPending {
		t.Fatal("the click closed the composer instead of re-anchoring it")
	}
	if m.figletX != 30 || m.figletY != 7 {
		t.Errorf("anchor = (%d,%d), want the clicked cell (30,7)", m.figletX, m.figletY)
	}
	if m.figletBuf != "" || m.figletCursor != 0 {
		t.Errorf("composer state = (%q,%d), want an empty buffer at the caret's start", m.figletBuf, m.figletCursor)
	}
	if len(m.doc.Shapes) != 0 {
		t.Fatalf("shapes = %d, want nothing generated for an empty buffer", len(m.doc.Shapes))
	}
	if key := m.tm.Active().Key(); key != "g" {
		t.Errorf("active tool = %q, want the figlet tool still composing", key)
	}
}

// TestAppFigletReeditCutShrinksLivePreview checks cutting text while re-editing
// an existing banner behaves exactly like cutting during a first-time
// composition: every backspace shows up on screen, the banner being composed
// shrinks with the text, and the frame ends up identical to composing that
// shorter text from scratch at the same anchor. The old banner used to stay
// drawn underneath, so the glyphs cut away only disappeared on Enter.
func TestAppFigletReeditCutShrinksLivePreview(t *testing.T) {
	m := newApp(t)
	m = composeBanner(t, m, "Hi There")
	m = doubleClickBanner(t, m)

	prev := m.View()
	for i, want := range []string{"Hi Ther", "Hi The", "Hi Th", "Hi T"} {
		m = sendSpecial(t, m, tea.KeyBackspace)
		if m.figletBuf != want {
			t.Fatalf("buffer after %d backspaces = %q, want %q", i+1, m.figletBuf, want)
		}
		if v := m.View(); v == prev {
			t.Fatalf("backspace %d cut the text but left the frame unchanged", i+1)
		} else {
			prev = v
		}
	}

	// The frame has to match a first-time composition of the same text: the
	// banner being re-edited is not drawn underneath the preview any more.
	ref := newApp(t)
	ref = sendKey(t, ref, "g")
	ref = sendMouse(t, ref, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	ref = typeRunes(t, ref, m.figletBuf)
	got, want := canvasRows(t, m), canvasRows(t, ref)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("re-edit preview after cutting does not match a first-time composition:\n got:\n%s\nwant:\n%s",
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	// Enter commits the shortened banner in place of the original.
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes after committing the cut banner = %d, want 1", len(m.doc.Shapes))
	}
	s := m.doc.Shapes[0]
	if s.Source != "Hi T" {
		t.Errorf("committed source = %q, want %q", s.Source, "Hi T")
	}
	if want := m.figlet.Generate("Hi T"); strings.Join(s.Content, "\n") != want {
		t.Errorf("committed banner =\n%s\nwant:\n%s", strings.Join(s.Content, "\n"), want)
	}
}

// TestAppFigletDoubleClickWhileComposingEditsShape checks the second half of a
// double-click still reaches the shape under the cursor while a banner is being
// composed: the first click accepts the composition and selects, the second one
// opens the clicked shape's editor rather than re-anchoring the banner.
func TestAppFigletDoubleClickWhileComposingEditsShape(t *testing.T) {
	m := newApp(t)
	box := model.NewShape(model.ShapeRect, 60, 10, 10, 5)
	m.doc.AddShape(box)

	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "Hello")
	// Two presses on the rectangle inside the double-click window.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 65, 12)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 65, 12)

	if m.figletPending {
		t.Error("the composer is still open after the first click accepted it")
	}
	if len(m.doc.Shapes) != 2 {
		t.Fatalf("shapes = %d, want the composed banner plus the rectangle", len(m.doc.Shapes))
	}
	if !m.text.Editing() {
		t.Fatalf("the double-click did not open the shape's text editor (tool %q)", m.tm.Active().Key())
	}
	if s := m.text.Shape(m.doc); s == nil || s.ID != box.ID {
		t.Errorf("editing %v, want the clicked rectangle", s)
	}
}
