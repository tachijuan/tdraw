package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestAppToolBarWrapsOnNarrowTerminal verifies that every tool stays visible
// when the terminal is too narrow for a single-row tool bar: the bar wraps and
// the header height grows with it.
func TestAppToolBarWrapsOnNarrowTerminal(t *testing.T) {
	m := newApp(t)

	// At test width the bar fits one row.
	if lines := m.toolBarLines(); len(lines) != 1 {
		t.Fatalf("wide terminal: %d rows, want 1", len(lines))
	}

	// A narrow terminal must wrap, and no label may be lost.
	m.winW = 40
	lines := m.toolBarLines()
	if len(lines) < 2 {
		t.Fatalf("narrow terminal: %d rows, want more than 1", len(lines))
	}
	joined := strings.Join(lines, "\n")
	for _, key := range []string{"v", "r", "t", "p", "e", "f", "c", "w", "o", "l", "g"} {
		if !strings.Contains(joined, key+":") {
			t.Errorf("tool %q missing from wrapped tool bar:\n%s", key, joined)
		}
	}

	// View() must record the wrapped height so mouse coordinates line up.
	m.winH = 30
	m.View()
	if m.headerH != len(lines) {
		t.Errorf("headerH = %d, want %d", m.headerH, len(lines))
	}
}

// TestAppTextBackspaceOverNewlineShrinksBox verifies that backspacing over a
// line break removes the row the newline added: the bounding box shrinks.
func TestAppTextBackspaceOverNewlineShrinksBox(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "t")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)

	m = typeRunes(t, m, "abc")
	m = sendSpecial(t, m, tea.KeyEnter)
	m = typeRunes(t, m, "de")

	s := m.text.Shape(m.doc)
	if s == nil {
		t.Fatal("no shape being edited")
	}
	heightAfterGrow := s.Height
	if len(s.Content) != 2 {
		t.Fatalf("content = %q, want two lines", s.Content)
	}

	// Backspace over "e", "d", then the newline itself.
	m = sendSpecial(t, m, tea.KeyBackspace)
	m = sendSpecial(t, m, tea.KeyBackspace)
	m = sendSpecial(t, m, tea.KeyBackspace)

	s = m.text.Shape(m.doc)
	if s == nil {
		t.Fatal("shape disappeared")
	}
	if len(s.Content) != 1 || s.Content[0] != "abc" {
		t.Errorf("content = %q, want [abc]", s.Content)
	}
	if s.Height >= heightAfterGrow {
		t.Errorf("height = %d after joining lines, want less than %d", s.Height, heightAfterGrow)
	}
}

// TestAppSelectResizeByCornerHandle verifies that dragging the resize handle
// (bottom-right corner) of a selected shape resizes it.
func TestAppSelectResizeByCornerHandle(t *testing.T) {
	m := newApp(t)

	// Draw a 10x7 rectangle: press (5,3) release (14,9) -> world (5,2) 10x7.
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 14, 9)

	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1", len(m.doc.Shapes))
	}
	shape := &m.doc.Shapes[0]
	if shape.Width != 10 || shape.Height != 7 {
		t.Fatalf("shape = %dx%d, want 10x7", shape.Width, shape.Height)
	}
	// The rectangle tool hands the new shape to the select tool.
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool = %q, want select", m.tm.Active().Key())
	}

	// Drag the bottom-right corner handle: world corner is (14,8), i.e.
	// screen (14,9). Dragging to screen (20,13) grows it by (6,4).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 14, 9)
	if !m.sel.IsResizing() {
		t.Fatal("press on the corner handle did not start a resize")
	}
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 20, 13)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 13)

	shape = &m.doc.Shapes[0]
	if shape.Width != 16 || shape.Height != 11 {
		t.Errorf("shape = %dx%d after resize, want 16x11", shape.Width, shape.Height)
	}
	// Position must not have moved.
	if shape.X != 5 || shape.Y != 2 {
		t.Errorf("shape moved to (%d,%d), want (5,2)", shape.X, shape.Y)
	}
}

// TestAppFigletComposeFlow verifies the figlet tool's text-entry flow:
// click places the anchor, keys type the text, Enter generates a banner.
func TestAppFigletComposeFlow(t *testing.T) {
	m := newApp(t)

	m = sendKey(t, m, "g")
	if m.tm.Active().Key() != "g" {
		t.Fatalf("active tool = %q, want figlet", m.tm.Active().Key())
	}

	// Click to place the banner anchor.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	if !m.figletPending {
		t.Fatal("click did not start figlet composition")
	}

	// Typing must not switch tools or quit; it fills the buffer.
	m = typeRunes(t, m, "HI")
	if m.figletBuf != "HI" {
		t.Fatalf("figlet buffer = %q, want HI", m.figletBuf)
	}

	// Enter generates the banner.
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.figletPending {
		t.Fatal("Enter did not finish composition")
	}
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1 banner", len(m.doc.Shapes))
	}
	banner := m.doc.Shapes[0]
	if len(banner.Content) < 3 {
		t.Errorf("banner has %d lines, want a multi-line FIGlet banner: %q", len(banner.Content), banner.Content)
	}
	if banner.X != 10 || banner.Y != 4 {
		t.Errorf("banner at (%d,%d), want the click position (10,4)", banner.X, banner.Y)
	}
}

// TestAppFigletEscapeCancels verifies Escape abandons a composition.
func TestAppFigletEscapeCancels(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "XY")
	m = sendSpecial(t, m, tea.KeyEsc)

	if m.figletPending {
		t.Error("escape did not cancel composition")
	}
	if len(m.doc.Shapes) != 0 {
		t.Errorf("shapes = %d, want 0 after cancel", len(m.doc.Shapes))
	}
}

// TestAppGroupUsesShiftG verifies group/ungroup moved off the 'g' key (which
// now selects the figlet tool) onto shift+g.
func TestAppGroupUsesShiftG(t *testing.T) {
	m := newApp(t)

	// Two rectangles.
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 2, 2)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 6, 5)
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 2)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 14, 5)

	// Select both via drag-select on empty-ish space around them.
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 6)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 15, 6)

	if len(m.sel.SelectedIDs()) != 2 {
		t.Fatalf("selected %d shapes, want 2", len(m.sel.SelectedIDs()))
	}

	m = sendKey(t, m, "shift+g")
	if len(m.doc.Groups) != 1 {
		t.Fatalf("groups = %d, want 1 after shift+g", len(m.doc.Groups))
	}

	m = sendKey(t, m, "shift+u")
	if len(m.doc.Groups) != 0 {
		t.Errorf("groups = %d, want 0 after shift+u", len(m.doc.Groups))
	}
}
