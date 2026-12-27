package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// TestAppFigletBannerWithSpacesStaysAligned is the end-to-end regression test
// for a space corrupting the whole figlet object. Typing a space used to shear
// the banner: Render let the rows of a glyph drift out of column, and the
// committed shape then centred each row against the others by a different
// amount. Both the live preview and the committed shape must keep every row on
// the same column pitch.
func TestAppFigletBannerWithSpacesStaysAligned(t *testing.T) {
	const text = "H I"

	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, text)

	// The live preview must show every banner row, and the rows must be
	// aligned: the same number of leading blanks on each.
	banner := m.figlet.Generate(text)
	assertBannerOnCanvas(t, "live preview", m.View(), banner)

	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1", len(m.doc.Shapes))
	}
	shape := m.doc.Shapes[0]

	if shape.Source != text {
		t.Errorf("banner source = %q, want %q", shape.Source, text)
	}
	if shape.TextAlign.String() != "left" {
		t.Errorf("banner text align = %q, want left: centring shears multi-row art", shape.TextAlign)
	}

	// Every row of the banner must fit inside the shape, or the renderer
	// truncates it.
	widest := 0
	for _, line := range shape.Content {
		if w := len([]rune(line)); w > widest {
			widest = w
		}
	}
	if shape.Width < widest {
		t.Errorf("shape width = %d, want at least %d (widest banner row)", shape.Width, widest)
	}

	// The banner must survive the round trip onto the canvas: every non-blank
	// row appears verbatim, which only holds if the rows are not sheared.
	assertBannerOnCanvas(t, "committed banner", m.View(), banner)

	// Re-opening the banner for editing must restore the source text.
	m = sendKey(t, m, "v")
	m.lastClickTime = time.Now()
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	if !m.figletPending {
		t.Fatal("double-click did not re-open the banner for editing")
	}
	if m.figletBuf != text {
		t.Errorf("edit buffer = %q, want %q", m.figletBuf, text)
	}
}

// TestAppFigletSpacesOnlyBanner checks that committing a banner of nothing but
// spaces still produces a real, sized shape rather than an invisible object.
func TestAppFigletSpacesOnlyBanner(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "  ")

	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1", len(m.doc.Shapes))
	}
	s := m.doc.Shapes[0]
	if s.Width < 1 || s.Height < 1 {
		t.Errorf("spaces-only banner is %dx%d, want a real extent", s.Width, s.Height)
	}
	if s.Source != "  " {
		t.Errorf("banner source = %q, want two spaces", s.Source)
	}
}

// TestAppFigletBackspaceRemovesSpace checks that a typed space is an ordinary
// character in the composer: backspace deletes exactly it.
func TestAppFigletBackspaceRemovesSpace(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "A B")
	if m.figletBuf != "A B" {
		t.Fatalf("buffer = %q, want \"A B\"", m.figletBuf)
	}
	m = sendSpecial(t, m, tea.KeyBackspace)
	if m.figletBuf != "A " {
		t.Errorf("buffer = %q, want \"A \"", m.figletBuf)
	}
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 || m.doc.Shapes[0].Source != "A " {
		t.Fatalf("committed %d shapes", len(m.doc.Shapes))
	}
	if got := strings.Count(m.doc.Shapes[0].Source, " "); got != 1 {
		t.Errorf("committed source %q has %d spaces, want 1", m.doc.Shapes[0].Source, got)
	}
}

// startFigletComposer puts the app in the figlet composer at a known anchor, so
// the composer tests below start from the same state.
func startFigletComposer(t *testing.T) *appModel {
	t.Helper()
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	if !m.figletPending {
		t.Fatal("click did not start the figlet composer")
	}
	return m
}

// TestAppFigletTypingASpaceInsertsExactlyOne is the regression test for a space
// multiplying in the composer. A space arrives from the terminal as its own key
// message (bubbletea reports it as KeySpace, not KeyRunes), and it must land in
// the buffer exactly once — and deleting it and typing it again must not leave
// the space behind as well.
func TestAppFigletTypingASpaceInsertsExactlyOne(t *testing.T) {
	m := startFigletComposer(t)

	// The key message a real terminal sends for the space bar lands once, and
	// backspace takes it straight back out.
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	if m.figletBuf != " " {
		t.Fatalf("buffer = %q, want one space", m.figletBuf)
	}
	m = sendSpecial(t, m, tea.KeyBackspace)
	if m.figletBuf != "" {
		t.Fatalf("buffer = %q, want empty once the space is backspaced", m.figletBuf)
	}

	m = typeRunes(t, m, "A")
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	m = typeRunes(t, m, "B")
	if m.figletBuf != "A B" {
		t.Fatalf("buffer = %q, want \"A B\"", m.figletBuf)
	}

	// Backspace over the space (the caret moves onto it first) and type it
	// again: the banner must come back out with one space, not two or three.
	m = sendSpecial(t, m, tea.KeyLeft)
	m = sendSpecial(t, m, tea.KeyBackspace)
	if m.figletBuf != "AB" {
		t.Fatalf("buffer after backspacing the space = %q, want \"AB\"", m.figletBuf)
	}
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	if m.figletBuf != "A B" {
		t.Errorf("buffer after retyping the space = %q, want \"A B\"", m.figletBuf)
	}

	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("committed %d shapes, want 1", len(m.doc.Shapes))
	}
	if got := m.doc.Shapes[0].Source; got != "A B" {
		t.Errorf("committed source = %q, want \"A B\"", got)
	}
	if got := strings.Count(m.doc.Shapes[0].Source, " "); got != 1 {
		t.Errorf("committed source %q carries %d spaces, want 1", m.doc.Shapes[0].Source, got)
	}
}

// TestAppFigletCtrlHBackspaces covers the terminals whose Backspace key sends
// ^H rather than DEL: bubbletea reports that as "ctrl+h", and the composer must
// treat it as backspace instead of swallowing it. Swallowing it is what makes a
// space look as if it multiplies — the delete does nothing, so the next space
// types on top of the one still there.
func TestAppFigletCtrlHBackspaces(t *testing.T) {
	m := startFigletComposer(t)
	m = typeRunes(t, m, "A B")

	m = sendSpecial(t, m, tea.KeyCtrlH)
	if m.figletBuf != "A " {
		t.Errorf("buffer after ctrl+h = %q, want \"A \"", m.figletBuf)
	}
	// And typing the space again lands it once, not twice.
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	if m.figletBuf != "A  " {
		t.Errorf("buffer = %q, want \"A  \" (the space retyped once)", m.figletBuf)
	}
}

// TestAppFigletMultiRuneMessageTypesInFull checks that a key message carrying
// more than one rune types all of it. A fast burst of typing, an IME commit, or
// a paste all reach the app as one message; the composer used to keep only
// single-rune messages, so those keys vanished.
func TestAppFigletMultiRuneMessageTypesInFull(t *testing.T) {
	m := startFigletComposer(t)

	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("AB")})
	if m.figletBuf != "AB" {
		t.Errorf("buffer after a two-rune message = %q, want \"AB\"", m.figletBuf)
	}

	// A paste arrives as one message too, wrapped in brackets by
	// KeyMsg.String(); the brackets are not part of the text.
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("A B"), Paste: true})
	if m.figletBuf != "ABA B" {
		t.Errorf("buffer after a paste = %q, want \"ABA B\"", m.figletBuf)
	}

	// A chord carries no text: it must not type the words of its own name.
	m = sendSpecial(t, m, tea.KeyCtrlG)
	if m.figletBuf != "ABA B" {
		t.Errorf("buffer after ctrl+g = %q, want \"ABA B\"", m.figletBuf)
	}
}

// TestAppFigletCaretEditsAtTheCaret checks the composer is an ordinary text
// field: the arrow keys move the caret, and typing and cutting happen where it
// sits rather than only at the end of the text.
func TestAppFigletCaretEditsAtTheCaret(t *testing.T) {
	m := startFigletComposer(t)
	m = typeRunes(t, m, "AC")

	// Caret to the front and type there.
	m = sendSpecial(t, m, tea.KeyHome)
	m = typeRunes(t, m, "A")
	if m.figletBuf != "AAC" {
		t.Fatalf("buffer = %q, want \"AAC\"", m.figletBuf)
	}

	// Backspace cuts the character in front of the caret, wherever it is.
	m = sendSpecial(t, m, tea.KeyRight) // caret now sits in front of 'C'
	m = sendSpecial(t, m, tea.KeyBackspace)
	if m.figletBuf != "AC" {
		t.Errorf("buffer after backspacing at the caret = %q, want \"AC\"", m.figletBuf)
	}

	// End puts the caret after the last character, so typing lands there.
	m = sendSpecial(t, m, tea.KeyEnd)
	m = typeRunes(t, m, "B")
	if m.figletBuf != "ACB" {
		t.Errorf("buffer = %q, want \"ACB\"", m.figletBuf)
	}

	// Delete cuts the character under the caret.
	m = sendSpecial(t, m, tea.KeyLeft) // caret now sits in front of 'B'
	m = sendSpecial(t, m, tea.KeyDelete)
	if m.figletBuf != "AC" {
		t.Errorf("buffer after delete at the caret = %q, want \"AC\"", m.figletBuf)
	}
}
