package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/juan/tdraw/internal/model"
)

// TestCtrlLRedrawsScreen verifies that ctrl+l outside text editing forces a
// full repaint. bubbletea diffs every frame against the previous one, so a
// terminal garbled by an external resize or a stray escape sequence keeps
// showing stale cells that no model change will overwrite; the handler has to
// hand the program a ClearScreen command, which wipes the screen and resets the
// renderer's frame cache.
func TestCtrlLRedrawsScreen(t *testing.T) {
	m := newApp(t)
	openStartupFile(m, "../../examples/mermaid-advanced.mmd")
	shapes := len(m.doc.Shapes)

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	got, ok := next.(*appModel)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	if cmd == nil {
		t.Fatal("ctrl+l returned no command, so the screen would not be repainted")
	}
	if msg := cmd(); msg == nil {
		t.Error("the redraw command produced no message")
	}
	if !strings.Contains(got.err, "redrawn") {
		t.Errorf("status = %q, want it to report the redraw", got.err)
	}
	// A redraw must not disturb the drawing.
	if len(got.doc.Shapes) != shapes {
		t.Errorf("shapes = %d after the redraw, want %d", len(got.doc.Shapes), shapes)
	}
	// And the redrawn screen still shows the diagram.
	if view := stripANSI(got.View()); !strings.Contains(view, "Request") {
		t.Errorf("the screen after ctrl+l lost the diagram:\n%s", view)
	}
}

// TestCtrlLAlignsTextWhileEditing pins the other half of the binding: inside a
// text box ctrl+l still cycles the alignment instead of redrawing.
func TestCtrlLAlignsTextWhileEditing(t *testing.T) {
	m := newApp(t)
	m.doc.AddShape(model.NewTextBox(4, 2, []string{"start"}))
	m = sendKey(t, m, "t")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 3)
	if !m.text.Editing() {
		t.Fatal("clicking an existing text box did not start editing")
	}
	before := m.text.Shape(m.doc).TextAlign

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	got := next.(*appModel)
	if cmd != nil {
		t.Error("ctrl+l inside a text box should not queue a screen redraw")
	}
	if got.text.Shape(got.doc).TextAlign == before {
		t.Errorf("alignment did not change on ctrl+l while editing (%v)", before)
	}
}

// TestHelpListsRedraw checks the redraw is discoverable from the help overlay.
func TestHelpListsRedraw(t *testing.T) {
	h := NewHelpOverlay()
	h.Toggle()
	block := h.Render()
	if !strings.Contains(block, "redraw") {
		t.Errorf("the help overlay does not mention the redraw command:\n%s", block)
	}
}
