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
