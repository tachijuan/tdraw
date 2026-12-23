package render

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

func TestRenderFreehandAppliesOriginOffset(t *testing.T) {
	cells := map[canvas.Point]canvas.CellData{
		{X: 10, Y: 5}: {Rune: '#'},
		{X: 11, Y: 5}: {Rune: '%'},
	}
	buf := NewCellBuffer(6, 3)
	RenderFreehand(buf, cells, 10, 5)

	if got := buf.ToLines()[0]; got != "#%" {
		t.Errorf("row 0 = %q, want \"#%%\" at the origin", got)
	}
	if got := buf.ToLines()[1]; got != "" {
		t.Errorf("row 1 = %q, want it empty", got)
	}
}

func TestRenderFreehandColors(t *testing.T) {
	cells := map[canvas.Point]canvas.CellData{
		{X: 1, Y: 1}: {Rune: '#', FGColor: "205", BGColor: "16"},
	}
	buf := NewCellBuffer(4, 4)
	RenderFreehand(buf, cells, 0, 0)

	styled := strings.Join(buf.ToStyledLines(), "\n")
	if !strings.Contains(styled, "\x1b[38;5;205m") {
		t.Errorf("foreground color missing from %q", styled)
	}
	if !strings.Contains(styled, "\x1b[48;5;16m") {
		t.Errorf("background color missing from %q", styled)
	}
}

func TestRenderFreehandNilRuneBecomesSpace(t *testing.T) {
	cells := map[canvas.Point]canvas.CellData{
		{X: 0, Y: 0}: {Rune: 0, FGColor: "205"},
	}
	buf := NewCellBuffer(3, 3)
	RenderFreehand(buf, cells, 0, 0)

	c, ok := buf.Get(0, 0)
	if !ok || c.Rune != BlankRune {
		t.Errorf("cell = %+v ok=%v, want a blank rune", c, ok)
	}
	if c.FGColor != "205" {
		t.Errorf("color = %q, want it preserved", c.FGColor)
	}
}

func TestRenderFreehandClipsToBuffer(t *testing.T) {
	cells := map[canvas.Point]canvas.CellData{
		{X: -5, Y: 0}:  {Rune: 'a'}, // left of the viewport
		{X: 100, Y: 0}: {Rune: 'b'}, // right of the viewport
		{X: 1, Y: 0}:   {Rune: 'c'},
	}
	buf := NewCellBuffer(4, 2)
	RenderFreehand(buf, cells, 0, 0)

	if got := buf.ToLines()[0]; got != " c" {
		t.Errorf("row 0 = %q, want \" c\"", got)
	}
}

func TestRenderFreehandNilSafety(t *testing.T) {
	cells := map[canvas.Point]canvas.CellData{{X: 0, Y: 0}: {Rune: '#'}}
	RenderFreehand(nil, cells, 0, 0)
	RenderFreehand(NewCellBuffer(2, 2), nil, 0, 0)

	var r *Renderer
	r.RenderCanvasFreehand(NewCellBuffer(2, 2), canvas.NewCanvas(nil, 4, 4))
	r.RenderCanvasFreehand(nil, nil)
}

func TestRenderCanvasFreehandUsesViewport(t *testing.T) {
	cv := canvas.NewCanvas(nil, 20, 20)
	// The viewport has to be smaller than the canvas, otherwise the canvas
	// pins it to the origin.
	cv.SetViewportSize(8, 5)
	cv.SetViewport(5, 4)
	if cv.ViewportX != 5 || cv.ViewportY != 4 {
		t.Fatalf("viewport = (%d,%d), want (5,4)", cv.ViewportX, cv.ViewportY)
	}
	cv.SetCell(5, 4, '+', "", "")
	cv.SetCell(7, 6, '*', "", "")

	buf := NewCellBuffer(8, 6)
	NewRenderer().RenderCanvasFreehand(buf, cv)

	lines := buf.ToLines()
	if lines[0] != "+" {
		t.Errorf("row 0 = %q, want the viewport origin", lines[0])
	}
	if got := lines[2]; got != "  *" {
		t.Errorf("row 2 = %q, want \"  *\" two cells right and down", got)
	}
	if _, ok := cv.GetCell(7, 6); !ok {
		t.Error("the source cell should still be on the canvas")
	}
}

func TestFreehandRendersBelowShapes(t *testing.T) {
	cv := canvas.NewCanvas(nil, 20, 20)
	cv.SetCell(3, 3, 'x', "", "")

	buf := NewCellBuffer(10, 8)
	r := NewRenderer()
	r.RenderCanvasFreehand(buf, cv)

	box := model.NewShape(model.ShapeRect, 1, 1, 6, 5)
	box.FillChar = '#'
	r.RenderShape(buf, box, false)

	// The freehand cell sits inside the box, so the box wins.
	if c, _ := buf.Get(3, 3); c.Rune != '#' {
		t.Errorf("cell (3,3) = %q, want the shape fill on top", c.Rune)
	}
	// A freehand cell outside the box is still visible.
	cv.SetCell(8, 7, '@', "", "")
	buf2 := NewCellBuffer(10, 8)
	r.RenderCanvasFreehand(buf2, cv)
	r.RenderShape(buf2, box, false)
	if c, _ := buf2.Get(8, 7); c.Rune != '@' {
		t.Errorf("cell (8,7) = %q, want the freehand cell", c.Rune)
	}
}
