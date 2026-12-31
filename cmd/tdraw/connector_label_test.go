package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/juan/tdraw/internal/fileio"
	"github.com/juan/tdraw/internal/model"
)

// TestConnectorLabelEndToEnd verifies the documented workflow for adding a
// label to a connector: create a connector with the connector tool, select the
// line with the select tool, open the connector panel with 's', navigate to the
// label row, type a label, and verify it renders inline on the connector's
// route. The test also checks that the label persists (one undo step).
func TestConnectorLabelEndToEnd(t *testing.T) {
	// Draw two boxes with the rectangle tool.
	m := newApp(t)
	m = drawRect(t, m, 2, 2, 6, 4)
	m = drawRect(t, m, 12, 2, 16, 4)
	if len(m.doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2", len(m.doc.Shapes))
	}

	// Draw a connector between them with the connector tool.
	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 7, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 3)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(m.doc.Connectors))
	}
	conn := m.doc.Connectors[0]
	connID := conn.ID

	// Switch to the select tool (the connector tool stays active after a drag,
	// so 'v' switches explicitly).
	m = sendKey(t, m, "v")

	// Click the connector's line to select it. The line runs from the right
	// edge of the first box (around x=7) to the left edge of the second (x=11),
	// so clicking at (9, 3) hits it.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 9, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 9, 3)
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("selected connector = %q, want %q", m.sel.SelectedConnectorID(), connID)
	}

	// Open the connector panel with 's'.
	m = sendKey(t, m, "s")
	if m.insp == nil {
		t.Fatal("inspector did not open with 's'")
	}
	if m.insp.connID != connID {
		t.Fatalf("panel edits %q, want %q", m.insp.connID, connID)
	}

	// Verify the panel shows the label row.
	view := m.View()
	if findRow(modalRows(view), "label") < 0 {
		t.Fatalf("connector panel is missing the label row:\n%s", view)
	}

	// Navigate to the label row (row 4: line style, arrow start, arrow end,
	// router, label).
	for i := 0; i < 4; i++ {
		m = sendKey(t, m, "down")
	}

	// Press Enter to start typing the label.
	m = sendKey(t, m, "enter")
	if !m.insp.labelEdit {
		t.Fatal("enter did not start editing the label")
	}

	// Type "test-label".
	m = typeRunes(t, m, "test-label")

	// Press Enter to apply the label.
	m = sendKey(t, m, "enter")

	// Verify the label was applied to the connector.
	got := m.doc.GetConnector(connID)
	if got == nil {
		t.Fatal("connector disappeared")
	}
	if got.Label != "test-label" {
		t.Fatalf("label = %q, want %q", got.Label, "test-label")
	}

	// Verify the label renders inline on the connector's route. The label
	// should appear in the rendered view.
	view = m.View()
	if !strings.Contains(view, "test-label") {
		t.Errorf("the label is not drawn on the connector:\n%s", view)
	}

	// Undo the label edit (one undo step).
	m = sendKey(t, m, "ctrl+z")
	got = m.doc.GetConnector(connID)
	if got == nil {
		t.Fatal("connector disappeared after undo")
	}
	if got.Label != "" {
		t.Fatalf("undo did not clear the label, got %q", got.Label)
	}
}

// TestConnectorLabelPersists verifies that a label survives a document save and
// reload (the label field is serialized and deserialized correctly).
func TestConnectorLabelPersists(t *testing.T) {
	// Create a document with a labelled connector.
	m := newApp(t)
	a := testRect(5, 5, 10, 4)
	b := testRect(30, 5, 10, 4)
	m.doc.AddShape(a)
	m.doc.AddShape(b)
	c := model.NewConnector(a.ID, 1, b.ID, 3)
	c.Label = "persisted-label"
	m.doc.AddConnector(c)

	// Save and reload the document.
	dir := t.TempDir()
	path := filepath.Join(dir, "test.tdraw")
	if err := fileio.Save(path, m.doc); err != nil {
		t.Fatalf("save: %v", err)
	}
	doc2, err := fileio.Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	_ = os.Remove(path)

	// Verify the label survived.
	got := doc2.GetConnector(c.ID)
	if got == nil {
		t.Fatal("connector did not survive the round trip")
	}
	if got.Label != "persisted-label" {
		t.Fatalf("label = %q, want %q", got.Label, "persisted-label")
	}
}

// TestHelpOverlayDocumentsConnectorLabels verifies the help overlay carries the
// documented label workflow: the connector line selection ("click line"), the
// inspector key ("s") and the label entry added for it.
func TestHelpOverlayDocumentsConnectorLabels(t *testing.T) {
	h := NewHelpOverlay()
	h.Toggle()
	out := h.Render()
	for _, want := range []string{"click line", "inspector", "label line", "s→lbl→ent"} {
		if !strings.Contains(out, want) {
			t.Errorf("help overlay is missing the label documentation %q:\n%s", want, out)
		}
	}
}

// TestConnectorLabelEmptyClears verifies that typing an empty label clears an
// existing one.
func TestConnectorLabelEmptyClears(t *testing.T) {
	m, c := newConnectorApp(t)
	id := c.ID

	// Set an initial label.
	m = openConnInspector(t, m)
	m = sendKey(t, m, "down") // row 1: arrow start
	m = sendKey(t, m, "down") // row 2: arrow end
	m = sendKey(t, m, "down") // row 3: router
	m = sendKey(t, m, "down") // row 4: label
	m = sendKey(t, m, "enter")
	m = typeRunes(t, m, "initial")
	m = sendKey(t, m, "enter")
	if got := connAt(t, m, id).Label; got != "initial" {
		t.Fatalf("label = %q, want %q", got, "initial")
	}

	// Clear the label: the cursor is still on the label row (applying an
	// edit leaves it there), so re-enter the row and empty the buffer.
	m = sendKey(t, m, "enter")
	for range "initial" {
		m = sendKey(t, m, "backspace")
	}
	m = sendKey(t, m, "enter")

	// Verify the label is now empty.
	if got := connAt(t, m, id).Label; got != "" {
		t.Fatalf("label = %q, want empty", got)
	}
}
