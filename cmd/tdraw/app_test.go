package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func newApp(t *testing.T) *appModel {
	t.Helper()
	m := initialModel()
	// Wide enough that the tool bar — every registered tool's label included —
	// stays on a single row, so the tests' hardcoded screen coordinates map to
	// world coordinates with a one-row header offset.
	m.winW, m.winH = 200, 24
	w, h := m.canvasSize()
	m.cv.SetViewportSize(w, h)
	return m
}

// send feeds a key to the model and returns the (possibly new) model.
func sendKey(t *testing.T, m *appModel, key string) *appModel {
	t.Helper()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	got, ok := next.(*appModel)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return got
}

func sendMouse(t *testing.T, m *appModel, action tea.MouseAction, button tea.MouseButton, x, y int) *appModel {
	t.Helper()
	next, _ := m.Update(tea.MouseMsg{
		Action: action,
		Button: button,
		X:      x,
		Y:      y,
	})
	got, ok := next.(*appModel)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return got
}

func TestAppDrawSelectAndMoveRectangle(t *testing.T) {
	m := newApp(t)

	// Switch to the rectangle tool and drag out a box on the canvas. The
	// canvas starts on screen row 1, so screen y = world y + 1.
	m = sendKey(t, m, "r")
	if m.tm.Active().Key() != "r" {
		t.Fatalf("active tool = %q", m.tm.Active().Key())
	}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 14, 9)

	// The preview must be visible before the button is released.
	if p := m.rect.Preview(); p == nil {
		t.Error("expected a live preview during the drag")
	} else if p.Width < 3 || p.Height < 3 {
		t.Errorf("preview is %dx%d", p.Width, p.Height)
	}
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 14, 9)

	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want 1", len(m.doc.Shapes))
	}
	shape := &m.doc.Shapes[0]
	if shape.X != 5 || shape.Y != 2 {
		t.Errorf("shape at (%d,%d), want (5,2)", shape.X, shape.Y)
	}
	if shape.Width != 10 || shape.Height != 7 {
		t.Errorf("shape is %dx%d, want 10x7", shape.Width, shape.Height)
	}

	// The finished drag should hand the shape to the select tool.
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool after drawing = %q, want the select tool", m.tm.Active().Key())
	}
	if m.sel.SelectedID() != shape.ID {
		t.Fatalf("selected %q, want %q", m.sel.SelectedID(), shape.ID)
	}

	// The rendered frame must contain the box and mark it as selected.
	view := m.View()
	if !strings.Contains(view, "┌") || !strings.Contains(view, "└") {
		t.Errorf("frame is missing the rectangle:\n%s", view)
	}
	if !strings.Contains(view, "Select") {
		t.Errorf("status bar should name the active tool:\n%s", view)
	}

	// Drag the selected shape to a new position.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 11, 7)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 11, 7)

	got := m.doc.GetShape(shape.ID)
	if got == nil {
		t.Fatal("shape disappeared")
	}
	if got.X != 8 || got.Y != 4 {
		t.Errorf("shape moved to (%d,%d), want (8,4)", got.X, got.Y)
	}
	if got.Width != 10 || got.Height != 7 {
		t.Errorf("moving changed the size to %dx%d", got.Width, got.Height)
	}
}

func TestAppToolSwitchingAndStatusBar(t *testing.T) {
	m := newApp(t)

	for key, want := range map[string]string{"v": "v", "r": "r", "t": "t"} {
		m = sendKey(t, m, key)
		if m.tm.Active().Key() != want {
			t.Errorf("key %q activated %q", key, m.tm.Active().Key())
		}
	}

	m = sendKey(t, m, "v")
	view := m.View()
	if !strings.Contains(view, "[v:Select]") {
		t.Errorf("tool bar should highlight the active tool:\n%s", view)
	}
	if !strings.Contains(view, "Select |") {
		t.Errorf("status bar should name the active tool:\n%s", view)
	}
}

func TestAppDeleteSelectedShape(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 2, 2)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 6, 6)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want 1", len(m.doc.Shapes))
	}

	// The shape is auto-selected after drawing; delete it with the keyboard.
	m = sendKey(t, m, "delete")
	if len(m.doc.Shapes) != 0 {
		t.Errorf("got %d shapes after delete, want 0", len(m.doc.Shapes))
	}
}

func TestAppScrollingOffsetRendering(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 0, 1)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 4, 5)

	before := m.View()
	for i := 0; i < 3; i++ {
		m = sendKey(t, m, "down")
	}
	after := m.View()

	if before == after {
		t.Error("scrolling down should change the rendered frame")
	}
	if m.cv.ViewportY != 3 {
		t.Errorf("viewport y = %d, want 3", m.cv.ViewportY)
	}
}

func TestAppQuit(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "q")
	if !m.quitting {
		t.Error("'q' should quit")
	}
	if got := m.View(); got != "Goodbye!\n" {
		t.Errorf("View() = %q", got)
	}
}

func TestAppTinyTerminal(t *testing.T) {
	m := initialModel()
	m.winW, m.winH = 3, 3
	if got := m.View(); got != "Terminal too small.\n" {
		t.Errorf("View() = %q", got)
	}
}
