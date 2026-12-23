package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/juan/tdraw/internal/tools"
)

func TestAppFreehandToolsAreRegisteredAndBound(t *testing.T) {
	m := newApp(t)

	for _, key := range []string{"p", "e", "f"} {
		if m.tm.GetTool(key) == nil {
			t.Fatalf("tool %q is not registered", key)
		}
		m = sendKey(t, m, key)
		if m.tm.Active().Key() != key {
			t.Errorf("key %q activated %q", key, m.tm.Active().Key())
		}
	}

	// The freehand tools write into the canvas, so all three must be bound.
	if m.pencil.Canvas() != m.cv {
		t.Error("the pencil is not bound to the canvas")
	}
	if m.eraser.Canvas() != m.cv {
		t.Error("the eraser is not bound to the canvas")
	}
	if m.fill.Canvas() != m.cv {
		t.Error("the fill tool is not bound to the canvas")
	}
}

func TestAppPencilDrawsStroke(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")

	// The canvas starts on screen row headerRows, so world y = screen y - 1.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	if !m.pencil.IsDrawing() {
		t.Fatal("the pencil should be drawing after the press")
	}
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 15, 3)
	if m.pencil.IsDrawing() {
		t.Error("the release should end the stroke")
	}

	// The stroke runs along world row 2 from x=5 to x=15 with no gaps.
	for x := 5; x <= 15; x++ {
		if !m.cv.HasCell(x, 2) {
			t.Errorf("gap in the stroke at world (%d,2)", x)
		}
	}
	if n := m.cv.CellCount(); n != 11 {
		t.Errorf("the stroke wrote %d cells, want 11", n)
	}

	view := m.View()
	if !strings.Contains(view, "█") {
		t.Errorf("the frame should show the stroke:\n%s", view)
	}
	if !strings.Contains(view, "Pencil") {
		t.Errorf("the status bar should name the active tool:\n%s", view)
	}
	if !strings.Contains(view, "cells:11") {
		t.Errorf("the status bar should report the cell count:\n%s", view)
	}
}

func TestAppPencilClickDrawsOneCell(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 8, 4)

	if n := m.cv.CellCount(); n != 1 {
		t.Errorf("a click wrote %d cells, want 1", n)
	}
	if !m.cv.HasCell(8, 3) {
		t.Error("the click should have drawn at the pointer")
	}
}

func TestAppPencilCharacterCycling(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")

	before, _, _ := m.pencil.Style()
	m = sendKey(t, m, "]")
	after, _, _ := m.pencil.Style()
	if before == after {
		t.Error("']' should change the drawing character")
	}

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 4, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 4, 3)
	if cd, ok := m.cv.GetCell(4, 2); !ok || cd.Rune != after {
		t.Errorf("cell = %+v ok=%v, want the selected character %q", cd, ok, after)
	}
}

func TestAppEraserRemovesFreehandCells(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 15, 3)
	if n := m.cv.CellCount(); n != 11 {
		t.Fatalf("the stroke wrote %d cells, want 11", n)
	}

	m = sendKey(t, m, "e")
	if m.tm.Active().Key() != "e" {
		t.Fatalf("active tool = %q, want the eraser", m.tm.Active().Key())
	}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 15, 3)

	if n := m.cv.CellCount(); n != 0 {
		t.Errorf("%d cells left after erasing, want 0", n)
	}
	if got := m.eraser.CellsErased(); got != 11 {
		t.Errorf("CellsErased() = %d, want 11", got)
	}
}

func TestAppEraserLeavesShapesAlone(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 4, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 10, 8)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want 1", len(m.doc.Shapes))
	}

	m = sendKey(t, m, "e")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 4, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 8)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 10, 8)

	if got := m.doc.GetShape(m.doc.Shapes[0].ID); got == nil {
		t.Error("erasing over the shape removed it")
	} else if got.Width < 3 || got.Height < 3 {
		t.Errorf("shape is now %dx%d", got.Width, got.Height)
	}
}

func TestAppFillToolFillsEnclosedArea(t *testing.T) {
	m := newApp(t)
	// Wall a 7x4 box on the freehand layer, leaving the interior blank.
	for x := 4; x <= 10; x++ {
		m.cv.SetCell(x, 2, '#', "", "")
		m.cv.SetCell(x, 5, '#', "", "")
	}
	for y := 2; y <= 5; y++ {
		m.cv.SetCell(4, y, '#', "", "")
		m.cv.SetCell(10, y, '#', "", "")
	}
	walls := m.cv.CellCount()

	m = sendKey(t, m, "f")
	if m.tm.Active().Key() != "f" {
		t.Fatalf("active tool = %q, want the fill tool", m.tm.Active().Key())
	}
	// Click the interior at world (7,3): screen (7,4).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 7, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 7, 4)

	for y := 3; y <= 4; y++ {
		for x := 5; x <= 9; x++ {
			cd, ok := m.cv.GetCell(x, y)
			if !ok || cd.Rune != '.' {
				t.Errorf("interior cell (%d,%d) = %+v ok=%v, want the fill character", x, y, cd, ok)
			}
		}
	}
	if got, want := m.cv.CellCount(), walls+10; got != want {
		t.Errorf("the fill wrote %d cells, want %d", got-walls, want-walls)
	}
	// The walls survive.
	if cd, _ := m.cv.GetCell(4, 3); cd.Rune != '#' {
		t.Errorf("wall cell = %q, want '#'", cd.Rune)
	}
	if view := m.View(); !strings.Contains(view, "Fill") {
		t.Errorf("the status bar should name the fill tool:\n%s", view)
	}
}

func TestAppFillOutsideCanvasReportsError(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "f")

	// The canvas is clamped to the viewport, so a click far right of it lands
	// outside the addressable area.
	m.fill.SetLimit(tools.DefaultFillLimit)
	if n := m.fill.Fill(-1, -1); n != 0 {
		t.Errorf("Fill(-1,-1) = %d, want 0", n)
	}
	if m.fill.LastError() == "" {
		t.Error("filling off the canvas should record an error")
	}
}
