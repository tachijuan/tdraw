package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// sendKeyMsg feeds a fully typed key message to the model.
func sendKeyMsg(t *testing.T, m *appModel, msg tea.KeyMsg) *appModel {
	t.Helper()
	next, _ := m.Update(msg)
	got, ok := next.(*appModel)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return got
}

func sendSpecial(t *testing.T, m *appModel, typ tea.KeyType) *appModel {
	t.Helper()
	return sendKeyMsg(t, m, tea.KeyMsg{Type: typ})
}

func typeRunes(t *testing.T, m *appModel, s string) *appModel {
	t.Helper()
	for _, r := range s {
		m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func TestAppTextToolCreatesAndEditsBox(t *testing.T) {
	m := newApp(t)

	m = sendKey(t, m, "t")
	if a := m.tm.Active(); a == nil || a.Key() != "t" {
		t.Fatalf("active tool = %v, want the text tool", a)
	}

	// Click empty canvas space; screen y 3 is world y 2.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	if !m.text.Editing() {
		t.Fatal("clicking empty space did not start editing")
	}
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1", len(m.doc.Shapes))
	}
	created := m.doc.Shapes[0]
	if created.Type != model.ShapeText {
		t.Fatalf("created shape type = %v, want text", created.Type)
	}
	if created.X != 5 || created.Y != 2 {
		t.Errorf("created at (%d,%d), want (5,2)", created.X, created.Y)
	}

	m = typeRunes(t, m, "hello")
	m = sendSpecial(t, m, tea.KeyEnter)
	m = typeRunes(t, m, "there")

	s := m.text.Shape(m.doc)
	if s == nil {
		t.Fatal("no shape being edited")
	}
	if got := s.Text(); got != "hello\nthere" {
		t.Errorf("content = %q, want hello\\nthere", got)
	}
	// The box grew to fit the longer line.
	if s.Width < 7 || s.Height < 4 {
		t.Errorf("size = %dx%d, want at least 7x4", s.Width, s.Height)
	}

	// The text must reach the screen. The edited shape is highlighted while
	// editing, so every cell carries a colour escape: match against the
	// plain-text view.
	view := stripANSI(m.View())
	if !strings.Contains(view, "hello") || !strings.Contains(view, "there") {
		t.Errorf("rendered view is missing the text:\n%s", view)
	}
}

func TestAppTextEditingCapturesKeys(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "t")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)

	// "q" and "v" are not quit/select while a text box is open.
	m = typeRunes(t, m, "qv")
	if m.quitting {
		t.Error("q quit while editing text")
	}
	if s := m.text.Shape(m.doc); s == nil || s.Content[0] != "qv" {
		t.Errorf("content = %q, want qv", contentOf(s))
	}
	if a := m.tm.Active(); a.Key() != "t" {
		t.Errorf("tool switched to %q while editing", a.Key())
	}

	// Escape ends editing and keeps what was typed.
	m = sendSpecial(t, m, tea.KeyEsc)
	if m.text.Editing() {
		t.Error("escape did not stop editing")
	}
	if len(m.doc.Shapes) != 1 || m.doc.Shapes[0].Content[0] != "qv" {
		t.Errorf("after escape: %#v", m.doc.Shapes)
	}
}

func TestAppTextEditingBackspaceAndNewline(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "t")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)

	m = typeRunes(t, m, "abc")
	m = sendSpecial(t, m, tea.KeyBackspace)
	m = sendSpecial(t, m, tea.KeyEnter)
	m = typeRunes(t, m, "de")

	s := m.text.Shape(m.doc)
	if s == nil {
		t.Fatal("no shape being edited")
	}
	if len(s.Content) != 2 || s.Content[0] != "ab" || s.Content[1] != "de" {
		t.Errorf("content = %q, want [ab de]", s.Content)
	}
}

func TestAppTextToolAlignmentCycle(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "t")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)

	// New text boxes default to centered, so the first cycle moves to right.
	if got := m.text.CycleAlignment(m.doc); got != model.AlignRight {
		t.Fatalf("first cycle = %v, want right", got)
	}
	if view := m.View(); !strings.Contains(view, "align:right") {
		t.Errorf("status bar does not report the alignment:\n%s", view)
	}

	// ctrl+l cycles the alignment through the app's key handler.
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyCtrlL})
	if got := m.text.Shape(m.doc).TextAlign; got != model.AlignLeft {
		t.Errorf("align after ctrl+l = %v, want left", got)
	}
}

func TestAppTextToolEditsExistingShape(t *testing.T) {
	m := newApp(t)
	box := model.NewTextBox(4, 2, []string{"start"})
	m.doc.AddShape(box)

	m = sendKey(t, m, "t")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 3)
	if !m.text.Editing() {
		t.Fatal("clicking an existing text box did not start editing")
	}
	if s := m.text.Shape(m.doc); s == nil || s.ID != box.ID {
		t.Fatal("editing the wrong shape")
	}

	m = typeRunes(t, m, "!")
	if got := m.text.Shape(m.doc).Content[0]; got != "start!" {
		t.Errorf("content = %q, want start!", got)
	}
	if len(m.doc.Shapes) != 1 {
		t.Errorf("shapes = %d, want the existing box reused", len(m.doc.Shapes))
	}
}

func TestAppEmptyTextDiscardOnEscape(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "t")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendSpecial(t, m, tea.KeyEsc)

	if len(m.doc.Shapes) != 0 {
		t.Errorf("an empty text box was left on the canvas: %#v", m.doc.Shapes)
	}
}

func contentOf(s *model.Shape) string {
	if s == nil || len(s.Content) == 0 {
		return "<nil>"
	}
	return s.Content[0]
}
