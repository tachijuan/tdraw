package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// TestAppFigletReturnsToSelectAfterGenerate pins the creation pattern every
// shape tool follows: once the figlet composer's Enter turns the buffer into a
// banner, the app hands the banner to the select tool instead of staying in
// figlet mode.
func TestAppFigletReturnsToSelectAfterGenerate(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	if m.tm.Active().Key() != "g" {
		t.Fatalf("active tool = %q, want figlet", m.tm.Active().Key())
	}

	// Click places the banner anchor; the composer takes over.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	if !m.figletPending {
		t.Fatal("the figlet click did not open the composer")
	}
	m = typeRunes(t, m, "HI")
	m = sendSpecial(t, m, tea.KeyEnter)

	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want 1 banner", len(m.doc.Shapes))
	}
	if m.tm.Active().Key() != "v" {
		t.Errorf("active tool after generating = %q, want the select tool", m.tm.Active().Key())
	}
	if m.sel.SelectedID() != m.doc.Shapes[0].ID {
		t.Errorf("selected %q, want the new banner %q", m.sel.SelectedID(), m.doc.Shapes[0].ID)
	}
}

// TestAppFigletDoubleClickEditStaysInSelect verifies the edit flow is
// untouched: a banner re-opened by double-clicking it is composed from select
// mode and stays there when Enter replaces it.
func TestAppFigletDoubleClickEditStaysInSelect(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "HI")
	m = sendSpecial(t, m, tea.KeyEnter)

	// Double-click the banner: the composer re-opens from select mode.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 12, 6)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 12, 6)
	if !m.figletPending {
		t.Fatal("double-click did not re-open the figlet composer")
	}
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool during the edit = %q, want select", m.tm.Active().Key())
	}
	// The composer re-opens with the banner's source ("HI") and the caret at
	// its end: cut the old text, then type the replacement.
	m = sendSpecial(t, m, tea.KeyBackspace)
	m = sendSpecial(t, m, tea.KeyBackspace)
	m = typeRunes(t, m, "BYE")
	m = sendSpecial(t, m, tea.KeyEnter)

	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want the banner replaced in place", len(m.doc.Shapes))
	}
	if m.doc.Shapes[0].Source != "BYE" {
		t.Errorf("banner source = %q, want BYE", m.doc.Shapes[0].Source)
	}
	if m.tm.Active().Key() != "v" {
		t.Errorf("active tool after the edit = %q, want select", m.tm.Active().Key())
	}
}

// TestAppTextReturnsToSelectAfterCreate pins the same pattern for the text
// tool: a box the tool created is handed to select when the editing session
// ends, instead of leaving the app in text mode.
func TestAppTextReturnsToSelectAfterCreate(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "t")

	// Click empty canvas: a new text box opens for editing.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	if !m.text.Editing() {
		t.Fatal("clicking empty space did not start editing")
	}
	m = typeRunes(t, m, "hi")
	m = sendSpecial(t, m, tea.KeyEsc)

	if m.text.Editing() {
		t.Fatal("escape did not stop editing")
	}
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want the typed box", len(m.doc.Shapes))
	}
	if m.tm.Active().Key() != "v" {
		t.Errorf("active tool after creating = %q, want the select tool", m.tm.Active().Key())
	}
	s := m.doc.GetShape(m.sel.SelectedID())
	if s == nil || s.Type.String() != "text" || s.Content[0] != "hi" {
		t.Errorf("selected = %+v, want the created text box", s)
	}
}

// TestAppTextEmptyBoxCreationReturnsToSelect covers the discarded-box path: a
// click that creates an empty box and escapes leaves nothing behind, and the
// creation gesture still ends in select mode.
func TestAppTextEmptyBoxCreationReturnsToSelect(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "t")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendSpecial(t, m, tea.KeyEsc)

	if len(m.doc.Shapes) != 0 {
		t.Errorf("got %d shapes, want the empty box discarded", len(m.doc.Shapes))
	}
	if m.tm.Active().Key() != "v" {
		t.Errorf("active tool after the cancelled creation = %q, want select", m.tm.Active().Key())
	}
}

// TestAppTextDoubleClickEditKeepsTextTool verifies the edit flow is untouched:
// double-clicking an existing shape edits it with the text tool, and finishing
// the edit leaves the text tool active, exactly as it always has.
func TestAppTextDoubleClickEditKeepsTextTool(t *testing.T) {
	m := newApp(t)
	box := model.NewShape(model.ShapeRect, 2, 2, 10, 7)
	m.doc.AddShape(box)

	// Double-click inside the box. Screen (6,5) is world (6,4).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	if !m.text.Editing() {
		t.Fatal("double-click did not enter text mode")
	}
	m = typeRunes(t, m, "ab")
	m = sendSpecial(t, m, tea.KeyEsc)

	if m.text.Editing() {
		t.Fatal("escape did not stop editing")
	}
	if a := m.tm.Active(); a == nil || a.Key() != "t" {
		t.Errorf("active tool after the edit = %v, want the text tool (the edit flow keeps it)", a)
	}
	if s := m.doc.GetShape(box.ID); s == nil || s.Content[0] != "ab" {
		t.Errorf("edited box = %+v, want content ab", s)
	}
}
