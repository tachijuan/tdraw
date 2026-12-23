package canvas

import (
	"github.com/juan/tdraw/internal/model"
)

// Canvas manages the infinite drawing surface and viewport.
type Canvas struct {
	Doc       *model.Document
	Width     int  // logical canvas width
	Height    int  // logical canvas height
	ViewportX int  // top-left visible cell (world coords)
	ViewportY int
	ViewportW int  // terminal width in cells
	ViewportH int  // terminal height in cells
	GridSnap  bool
	GridSize  int

	// Cells is the freehand drawing layer (sparse map for memory efficiency)
	Cells map[Point]CellData
}

// Point represents a 2D coordinate.
type Point struct {
	X, Y int
}

// CellData holds the content of a single cell in the freehand layer.
type CellData struct {
	Rune    rune
	FGColor string
	BGColor string
}

// NewCanvas creates a new canvas with the given document.
func NewCanvas(doc *model.Document, w, h int) *Canvas {
	return &Canvas{
		Doc:       doc,
		Width:     w,
		Height:    h,
		ViewportW: w,
		ViewportH: h,
		GridSnap:  false,
		GridSize:  1,
		Cells:     make(map[Point]CellData),
	}
}

// SetCell sets the content of a cell in the freehand layer.
func (c *Canvas) SetCell(x, y int, r rune, fg, bg string) {
	c.Cells[Point{x, y}] = CellData{Rune: r, FGColor: fg, BGColor: bg}
	c.Doc.Dirty = true
}

// GetCell returns the content of a cell in the freehand layer.
func (c *Canvas) GetCell(x, y int) (CellData, bool) {
	cd, ok := c.Cells[Point{x, y}]
	return cd, ok
}

// ClearCell removes a cell from the freehand layer.
func (c *Canvas) ClearCell(x, y int) {
	delete(c.Cells, Point{x, y})
	c.Doc.Dirty = true
}

// WorldToScreen converts world coordinates to screen coordinates.
func (c *Canvas) WorldToScreen(wx, wy int) (int, int) {
	return wx - c.ViewportX, wy - c.ViewportY
}

// ScreenToWorld converts screen coordinates to world coordinates.
func (c *Canvas) ScreenToWorld(sx, sy int) (int, int) {
	return sx + c.ViewportX, sy + c.ViewportY
}

// Scroll moves the viewport by (dx, dy).
func (c *Canvas) Scroll(dx, dy int) {
	c.ViewportX += dx
	c.ViewportY += dy
	c.clampViewport()
}

// SetViewportSize updates the terminal dimensions.
func (c *Canvas) SetViewportSize(w, h int) {
	c.ViewportW = w
	c.ViewportH = h
	c.clampViewport()
}

// clampViewport ensures the viewport stays within canvas bounds.
func (c *Canvas) clampViewport() {
	if c.ViewportX < 0 {
		c.ViewportX = 0
	}
	if c.ViewportY < 0 {
		c.ViewportY = 0
	}
	maxX := c.Width - c.ViewportW
	maxY := c.Height - c.ViewportH
	if maxX > 0 && c.ViewportX > maxX {
		c.ViewportX = maxX
	}
	if maxY > 0 && c.ViewportY > maxY {
		c.ViewportY = maxY
	}
}

// EnsureSize grows the canvas if content extends beyond current bounds.
func (c *Canvas) EnsureSize() {
	minX, minY, maxX, maxY := c.Doc.ContentBounds()

	// Account for freehand cells
	for p := range c.Cells {
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}

	if minX < 0 {
		// Shift everything right
		shift := -minX
		for i := range c.Doc.Shapes {
			c.Doc.Shapes[i].X += shift
		}
		for p := range c.Cells {
			c.Cells[Point{p.X + shift, p.Y}] = c.Cells[p]
			delete(c.Cells, p)
		}
	}
	if minY < 0 {
		shift := -minY
		for i := range c.Doc.Shapes {
			c.Doc.Shapes[i].Y += shift
		}
		for p := range c.Cells {
			c.Cells[Point{p.X, p.Y + shift}] = c.Cells[p]
			delete(c.Cells, p)
		}
	}

	if maxX+10 > c.Width {
		c.Width = maxX + 10
	}
	if maxY+10 > c.Height {
		c.Height = maxY + 10
	}
}

// SnapToGrid snaps a world coordinate to the grid if grid snap is enabled.
func (c *Canvas) SnapToGrid(wx, wy int) (int, int) {
	if !c.GridSnap || c.GridSize <= 1 {
		return wx, wy
	}
	gx := (wx / c.GridSize) * c.GridSize
	gy := (wy / c.GridSize) * c.GridSize
	return gx, gy
}

// VisibleCells returns the cells visible in the current viewport.
func (c *Canvas) VisibleCells() []CellData {
	result := make([]CellData, 0, c.ViewportW*c.ViewportH)
	for y := c.ViewportY; y < c.ViewportY+c.ViewportH; y++ {
		for x := c.ViewportX; x < c.ViewportX+c.ViewportW; x++ {
			cd, ok := c.GetCell(x, y)
			if !ok {
				cd = CellData{Rune: ' '}
			}
			result = append(result, cd)
		}
	}
	return result
}