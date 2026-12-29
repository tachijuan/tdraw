// Package canvas implements the drawing surface for tdraw: a sparse,
// arbitrarily large cell grid plus a viewport that scrolls over it.
//
// World coordinates are absolute cell positions on the canvas. Screen
// coordinates are positions inside the terminal viewport, where (0,0) is the
// top-left cell of the visible area.
//
// This package is deliberately free of UI dependencies: it imports the model
// package and nothing else from tdraw, so it can be unit tested and reused by
// any front end.
package canvas

import (
	"github.com/juan/tdraw/internal/model"
)

// contentMargin is the amount of empty space (in cells) kept around content
// when the canvas grows.
const contentMargin = 10

// DefaultCanvasWidth and DefaultCanvasHeight are used for a freshly created
// canvas until the real terminal size is known.
const (
	DefaultCanvasWidth  = 200
	DefaultCanvasHeight = 100
)

// Canvas manages the drawing surface and the viewport over it.
//
// A Canvas is not safe for concurrent use; the UI goroutine owns it.
type Canvas struct {
	Doc    *model.Document
	Width  int // logical canvas width in cells
	Height int // logical canvas height in cells

	ViewportX int // top-left visible cell (world coords)
	ViewportY int
	ViewportW int // terminal width in cells
	ViewportH int // terminal height in cells

	GridSnap bool // when true, SnapToGrid rounds coordinates
	GridSize int  // grid cell size in cells (1 = no snapping)

	// Cells is the freehand drawing layer. It is stored sparsely so that a
	// huge mostly-empty canvas costs no memory.
	Cells map[Point]CellData
}

// Point represents a 2D coordinate.
type Point struct {
	X, Y int
}

// CellData holds the content of a single cell in the freehand layer.
// Colors are raw SGR-friendly strings: an ANSI 256-color index ("205"), a
// "#rrggbb" hex triplet, or a basic color name ("red", "brightRed", ...).
// An empty string means "inherit the terminal default".
type CellData struct {
	Rune    rune
	FGColor string
	BGColor string
}

// NewCanvas creates a new canvas over doc. The canvas starts at the document
// size (or the supplied fallback when doc is nil) with the viewport covering
// the whole surface.
func NewCanvas(doc *model.Document, w, h int) *Canvas {
	if doc == nil {
		doc = model.NewDocument()
	}
	if w <= 0 {
		w = doc.Width
	}
	if h <= 0 {
		h = doc.Height
	}
	if w <= 0 {
		w = DefaultCanvasWidth
	}
	if h <= 0 {
		h = DefaultCanvasHeight
	}
	c := &Canvas{
		Doc:       doc,
		Width:     w,
		Height:    h,
		ViewportW: w,
		ViewportH: h,
		GridSnap:  false,
		GridSize:  1,
		Cells:     make(map[Point]CellData),
	}
	if doc.Width <= 0 {
		doc.Width = w
	}
	if doc.Height <= 0 {
		doc.Height = h
	}
	return c
}

// SetCell writes a cell in the freehand layer.
func (c *Canvas) SetCell(x, y int, r rune, fg, bg string) {
	if c.Cells == nil {
		c.Cells = make(map[Point]CellData)
	}
	if r == 0 {
		// A NUL rune is indistinguishable from "unset" when rendering;
		// store a space so the cell counts as written.
		r = ' '
	}
	c.Cells[Point{x, y}] = CellData{Rune: r, FGColor: fg, BGColor: bg}
	if c.Doc != nil {
		c.Doc.Dirty = true
	}
}

// GetCell returns the content of a cell in the freehand layer.
func (c *Canvas) GetCell(x, y int) (CellData, bool) {
	cd, ok := c.Cells[Point{x, y}]
	return cd, ok
}

// ClearCell removes a cell from the freehand layer.
func (c *Canvas) ClearCell(x, y int) {
	delete(c.Cells, Point{x, y})
	if c.Doc != nil {
		c.Doc.Dirty = true
	}
}

// HasCell reports whether the freehand layer has anything at (x, y).
func (c *Canvas) HasCell(x, y int) bool {
	_, ok := c.Cells[Point{x, y}]
	return ok
}

// CellCount returns the number of occupied freehand cells.
func (c *Canvas) CellCount() int {
	return len(c.Cells)
}

// WorldToScreen converts world coordinates to viewport (screen) coordinates.
func (c *Canvas) WorldToScreen(wx, wy int) (int, int) {
	return wx - c.ViewportX, wy - c.ViewportY
}

// ScreenToWorld converts viewport (screen) coordinates to world coordinates.
func (c *Canvas) ScreenToWorld(sx, sy int) (int, int) {
	return sx + c.ViewportX, sy + c.ViewportY
}

// WorldToScreenF converts world coordinates to screen coordinates and reports
// whether the result falls inside the visible area.
func (c *Canvas) WorldToScreenF(wx, wy int) (int, int, bool) {
	sx, sy := c.WorldToScreen(wx, wy)
	return sx, sy, sx >= 0 && sy >= 0 && sx < c.ViewportW && sy < c.ViewportH
}

// Scroll moves the viewport by (dx, dy) cells, clamped to the canvas.
func (c *Canvas) Scroll(dx, dy int) {
	c.ViewportX += dx
	c.ViewportY += dy
	c.clampViewport()
}

// SetViewport moves the viewport top-left corner to (x, y), clamped to the
// canvas.
func (c *Canvas) SetViewport(x, y int) {
	c.ViewportX = x
	c.ViewportY = y
	c.clampViewport()
}

// CenterOn centers the viewport on the world coordinate (x, y), clamped to
// the canvas. If the canvas is smaller than the viewport the viewport stays
// anchored at its clamped position.
func (c *Canvas) CenterOn(x, y int) {
	c.ViewportX = x - c.ViewportW/2
	c.ViewportY = y - c.ViewportH/2
	c.clampViewport()
}

// SetViewportSize updates the terminal dimensions and re-clamps the viewport.
func (c *Canvas) SetViewportSize(w, h int) {
	if w > 0 {
		c.ViewportW = w
	}
	if h > 0 {
		c.ViewportH = h
	}
	c.clampViewport()
}

// clampViewport keeps the viewport inside the canvas bounds. When the canvas
// is smaller than the viewport in a dimension, that dimension is pinned to 0
// so the whole (tiny) canvas is shown.
func (c *Canvas) clampViewport() {
	if c.ViewportW < 0 {
		c.ViewportW = 0
	}
	if c.ViewportH < 0 {
		c.ViewportH = 0
	}
	if c.ViewportX < 0 {
		c.ViewportX = 0
	}
	if c.ViewportY < 0 {
		c.ViewportY = 0
	}
	if maxX := c.Width - c.ViewportW; maxX > 0 {
		if c.ViewportX > maxX {
			c.ViewportX = maxX
		}
	} else {
		// The canvas fits entirely: there is nothing to scroll to.
		c.ViewportX = 0
	}
	if maxY := c.Height - c.ViewportH; maxY > 0 {
		if c.ViewportY > maxY {
			c.ViewportY = maxY
		}
	} else {
		c.ViewportY = 0
	}
}

// VisibleBounds returns the world-coordinate bounds of the visible area. Both
// maximum values are inclusive: the visible cells satisfy
// minX <= x <= maxX && minY <= y <= maxY.
func (c *Canvas) VisibleBounds() (minX, minY, maxX, maxY int) {
	return c.ViewportX, c.ViewportY, c.ViewportX + c.ViewportW - 1, c.ViewportY + c.ViewportH - 1
}

// EnsureSize grows the canvas so that every shape, freehand cell and connector
// route fits, and shifts content out of negative coordinates so the whole
// drawing is addressable. Keep a document's Width/Height in sync with the
// canvas.
func (c *Canvas) EnsureSize() {
	var hasContent bool
	minX, minY := 0, 0
	maxX, maxY := -1, -1

	for i := range c.Doc.Shapes {
		s := &c.Doc.Shapes[i]
		if s.Width < 0 {
			s.Width = 0
		}
		if s.Height < 0 {
			s.Height = 0
		}
		if !hasContent {
			hasContent = true
			minX, minY = s.X, s.Y
			maxX, maxY = s.X+s.Width, s.Y+s.Height
			continue
		}
		if s.X < minX {
			minX = s.X
		}
		if s.Y < minY {
			minY = s.Y
		}
		if s.X+s.Width > maxX {
			maxX = s.X + s.Width
		}
		if s.Y+s.Height > maxY {
			maxY = s.Y + s.Height
		}
	}

	// A connector's waypoints are part of the drawing: a verbatim route (a
	// mermaid import) is drawn through them as-is, so they can sit outside the
	// boxes they link. Counting them keeps the canvas from being too small to
	// scroll to them, and keeps the shift below from leaving a route half off
	// the canvas.
	for i := range c.Doc.Connectors {
		for _, p := range c.Doc.Connectors[i].Waypoints {
			if !hasContent {
				hasContent = true
				minX, minY = p.X, p.Y
				maxX, maxY = p.X, p.Y
				continue
			}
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
	}

	for p := range c.Cells {
		if !hasContent {
			hasContent = true
			minX, minY = p.X, p.Y
			maxX, maxY = p.X, p.Y
			continue
		}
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

	if !hasContent {
		return
	}

	// A translation moves the whole bounding box, so the tracked maxima shift
	// along with the content. Without this the growth step below would use a
	// stale bound and a second EnsureSize call would grow the canvas again.
	if minX < 0 {
		shift := -minX
		for i := range c.Doc.Shapes {
			c.Doc.Shapes[i].X += shift
		}
		// Connector waypoints share the shapes' coordinate space, so a route
		// has to move with the boxes it links.
		for i := range c.Doc.Connectors {
			for j := range c.Doc.Connectors[i].Waypoints {
				c.Doc.Connectors[i].Waypoints[j].X += shift
			}
		}
		c.shiftCellsX(shift)
		maxX += shift
	}
	if minY < 0 {
		shift := -minY
		for i := range c.Doc.Shapes {
			c.Doc.Shapes[i].Y += shift
		}
		for i := range c.Doc.Connectors {
			for j := range c.Doc.Connectors[i].Waypoints {
				c.Doc.Connectors[i].Waypoints[j].Y += shift
			}
		}
		c.shiftCellsY(shift)
		maxY += shift
	}

	if w := maxX + contentMargin; w > c.Width {
		c.Width = w
	}
	if h := maxY + contentMargin; h > c.Height {
		c.Height = h
	}
	if c.Doc.Width < c.Width {
		c.Doc.Width = c.Width
	}
	if c.Doc.Height < c.Height {
		c.Doc.Height = c.Height
	}
	c.clampViewport()
}

// shiftCellsX translates every freehand cell dx cells to the right. The cells
// are rebuilt into a fresh map so that a cell landing on a key that is
// inserted later in the same range loop cannot be shifted twice.
func (c *Canvas) shiftCellsX(dx int) {
	if dx == 0 || len(c.Cells) == 0 {
		return
	}
	m := make(map[Point]CellData, len(c.Cells))
	for p, cd := range c.Cells {
		m[Point{p.X + dx, p.Y}] = cd
	}
	c.Cells = m
}

// shiftCellsY translates every freehand cell dy cells down. See shiftCellsX.
func (c *Canvas) shiftCellsY(dy int) {
	if dy == 0 || len(c.Cells) == 0 {
		return
	}
	m := make(map[Point]CellData, len(c.Cells))
	for p, cd := range c.Cells {
		m[Point{p.X, p.Y + dy}] = cd
	}
	c.Cells = m
}

// SnapToGrid snaps a world coordinate to the grid when grid snapping is
// enabled. Snapping floors toward negative infinity, so with GridSize 4 the
// coordinate -3 snaps to -4, keeping the result inside the grid cell that
// contains it.
func (c *Canvas) SnapToGrid(wx, wy int) (int, int) {
	if !c.GridSnap || c.GridSize <= 1 {
		return wx, wy
	}
	return divFloor(wx, c.GridSize) * c.GridSize, divFloor(wy, c.GridSize) * c.GridSize
}

// divFloor divides a by b, rounding toward negative infinity. b must be > 0.
func divFloor(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// VisibleCells returns the cells visible in the current viewport in row-major
// order (y then x), ViewportW*ViewportH entries, with empty cells reported as
// spaces.
func (c *Canvas) VisibleCells() []CellData {
	grid := c.RenderGrid()
	result := make([]CellData, 0, len(grid)*max(0, c.viewportW()))
	for _, row := range grid {
		result = append(result, row...)
	}
	return result
}

// viewportW and viewportH clamp the viewport dimensions to non-negative.
func (c *Canvas) viewportW() int {
	if c.ViewportW < 0 {
		return 0
	}
	return c.ViewportW
}

func (c *Canvas) viewportH() int {
	if c.ViewportH < 0 {
		return 0
	}
	return c.ViewportH
}
