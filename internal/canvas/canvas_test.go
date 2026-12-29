package canvas

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/model"
)

func newTestCanvas(w, h int) *Canvas {
	return NewCanvas(model.NewDocument(), w, h)
}

// --- coordinate transforms -------------------------------------------------

func TestWorldToScreenAndBack(t *testing.T) {
	c := newTestCanvas(100, 40)
	c.SetViewportSize(80, 20)
	c.SetViewport(10, 20)

	tests := []struct{ wx, wy int }{
		{0, 0},
		{10, 20},  // exactly the viewport origin
		{11, 21},  // second cell
		{100, 59}, // bottom-right of the viewport
		{-5, 33},  // left of the viewport (negative screen coord)
		{9, 19},   // one cell above-left
		{1000, 999},
	}
	for _, tc := range tests {
		sx, sy := c.WorldToScreen(tc.wx, tc.wy)
		if want := tc.wx - 10; sx != want {
			t.Errorf("WorldToScreen(%d,%d) x = %d, want %d", tc.wx, tc.wy, sx, want)
		}
		if want := tc.wy - 20; sy != want {
			t.Errorf("WorldToScreen(%d,%d) y = %d, want %d", tc.wx, tc.wy, sy, want)
		}
		// Round trip back to world coordinates.
		gx, gy := c.ScreenToWorld(sx, sy)
		if gx != tc.wx || gy != tc.wy {
			t.Errorf("round trip through screen for (%d,%d) = (%d,%d)", tc.wx, tc.wy, gx, gy)
		}
	}
}

func TestScreenToWorldRoundTrip(t *testing.T) {
	c := newTestCanvas(50, 30)
	c.SetViewport(7, 3)
	for sx := -3; sx < 20; sx++ {
		for sy := -3; sy < 20; sy++ {
			wx, wy := c.ScreenToWorld(sx, sy)
			gsx, gsy := c.WorldToScreen(wx, wy)
			if gsx != sx || gsy != sy {
				t.Fatalf("screen (%d,%d) -> world (%d,%d) -> screen (%d,%d)", sx, sy, wx, wy, gsx, gsy)
			}
		}
	}
}

func TestWorldToScreenFVisibility(t *testing.T) {
	c := newTestCanvas(100, 100)
	c.SetViewportSize(80, 40)
	c.SetViewport(10, 20)

	if _, _, ok := c.WorldToScreenF(10, 20); !ok {
		t.Error("viewport origin should be visible")
	}
	if _, _, ok := c.WorldToScreenF(9, 20); ok {
		t.Error("cell left of the viewport should not be visible")
	}
	if _, _, ok := c.WorldToScreenF(10, 19); ok {
		t.Error("cell above the viewport should not be visible")
	}
	if _, _, ok := c.WorldToScreenF(10+79, 20+39); !ok {
		t.Error("bottom-right cell of the viewport should be visible")
	}
	if _, _, ok := c.WorldToScreenF(10+80, 20); ok {
		t.Error("cell one past the right edge should not be visible")
	}
	if _, _, ok := c.WorldToScreenF(10, 20+40); ok {
		t.Error("cell one past the bottom edge should not be visible")
	}
}

// --- viewport scrolling and clamping --------------------------------------

func TestScroll(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.SetViewportSize(20, 10)

	c.Scroll(5, 3)
	if c.ViewportX != 5 || c.ViewportY != 3 {
		t.Fatalf("after Scroll(5,3) = (%d,%d), want (5,3)", c.ViewportX, c.ViewportY)
	}
	c.Scroll(-5, -3)
	if c.ViewportX != 0 || c.ViewportY != 0 {
		t.Fatalf("after scrolling back = (%d,%d), want (0,0)", c.ViewportX, c.ViewportY)
	}
	c.Scroll(1000, 1000)
	if c.ViewportX != 80 || c.ViewportY != 40 {
		t.Fatalf("overscroll clamped to (%d,%d), want (80,40)", c.ViewportX, c.ViewportY)
	}
	c.Scroll(-1000, -1000)
	if c.ViewportX != 0 || c.ViewportY != 0 {
		t.Fatalf("under-scroll clamped to (%d,%d), want (0,0)", c.ViewportX, c.ViewportY)
	}
}

func TestScrollClampedAtEdges(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.SetViewportSize(20, 10)
	maxX, maxY := 100-20, 50-10

	for i := 0; i < 200; i++ {
		c.Scroll(7, 5)
	}
	if c.ViewportX != maxX || c.ViewportY != maxY {
		t.Errorf("scroll far right/down = (%d,%d), want (%d,%d)", c.ViewportX, c.ViewportY, maxX, maxY)
	}
	for i := 0; i < 200; i++ {
		c.Scroll(-7, -5)
	}
	if c.ViewportX != 0 || c.ViewportY != 0 {
		t.Errorf("scroll far left/up = (%d,%d), want (0,0)", c.ViewportX, c.ViewportY)
	}
}

func TestSetViewportClamps(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.SetViewportSize(20, 10)

	c.SetViewport(-10, -10)
	if c.ViewportX != 0 || c.ViewportY != 0 {
		t.Errorf("SetViewport(-10,-10) = (%d,%d), want (0,0)", c.ViewportX, c.ViewportY)
	}
	c.SetViewport(500, 500)
	if c.ViewportX != 80 || c.ViewportY != 40 {
		t.Errorf("SetViewport(500,500) = (%d,%d), want (80,40)", c.ViewportX, c.ViewportY)
	}
	c.SetViewport(30, 25)
	if c.ViewportX != 30 || c.ViewportY != 25 {
		t.Errorf("SetViewport(30,25) = (%d,%d), want (30,25)", c.ViewportX, c.ViewportY)
	}
}

func TestSetViewportSizeClampsViewport(t *testing.T) {
	// A wide canvas scrolled to the far right, then the terminal is widened
	// so the far-right position becomes out of bounds.
	c := newTestCanvas(100, 50)
	c.SetViewportSize(20, 10)
	c.Scroll(1000, 1000)
	if c.ViewportX != 80 || c.ViewportY != 40 {
		t.Fatalf("setup: viewport = (%d,%d), want (80,40)", c.ViewportX, c.ViewportY)
	}

	c.SetViewportSize(90, 45) // maxX is now 10, maxY is 5
	if c.ViewportX != 10 || c.ViewportY != 5 {
		t.Errorf("after widening terminal = (%d,%d), want (10,5)", c.ViewportX, c.ViewportY)
	}

	// A terminal larger than the canvas pins the viewport at the origin.
	c.SetViewportSize(200, 200)
	if c.ViewportX != 0 || c.ViewportY != 0 {
		t.Errorf("terminal larger than canvas = (%d,%d), want (0,0)", c.ViewportX, c.ViewportY)
	}

	// Zero or negative sizes are ignored rather than wiping the viewport.
	c.SetViewportSize(80, 24)
	c.SetViewportSize(0, 0)
	if c.ViewportW != 80 || c.ViewportH != 24 {
		t.Errorf("SetViewportSize(0,0) changed size to (%d,%d), want (80,24)", c.ViewportW, c.ViewportH)
	}
}

func TestScrollOnSmallCanvas(t *testing.T) {
	c := newTestCanvas(10, 5)
	c.SetViewportSize(10, 5) // viewport covers everything
	c.Scroll(5, 5)
	if c.ViewportX != 0 || c.ViewportY != 0 {
		t.Errorf("viewport = (%d,%d), want (0,0) when canvas fits", c.ViewportX, c.ViewportY)
	}
}

// --- CenterOn --------------------------------------------------------------

func TestCenterOn(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.SetViewportSize(20, 10)

	c.CenterOn(50, 30)
	// 50 - 20/2 = 40 ; 30 - 10/2 = 25
	if c.ViewportX != 40 || c.ViewportY != 25 {
		t.Errorf("CenterOn(50,30) = (%d,%d), want (40,25)", c.ViewportX, c.ViewportY)
	}
	// The centered point must map to the middle of the viewport.
	sx, sy := c.WorldToScreen(50, 30)
	if sx != 10 || sy != 5 {
		t.Errorf("centered point at screen (%d,%d), want (10,5)", sx, sy)
	}
}

func TestCenterOnClamps(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.SetViewportSize(20, 10)

	c.CenterOn(0, 0)
	if c.ViewportX != 0 || c.ViewportY != 0 {
		t.Errorf("CenterOn(0,0) = (%d,%d), want (0,0)", c.ViewportX, c.ViewportY)
	}
	c.CenterOn(1000, 1000)
	if c.ViewportX != 80 || c.ViewportY != 40 {
		t.Errorf("CenterOn(1000,1000) = (%d,%d), want (80,40)", c.ViewportX, c.ViewportY)
	}
	// Centering near the far edge should still put the point on screen.
	c.CenterOn(95, 45)
	if c.ViewportX != 80 || c.ViewportY != 40 {
		t.Errorf("CenterOn(95,45) = (%d,%d), want (80,40)", c.ViewportX, c.ViewportY)
	}
	mx, my, ok := c.WorldToScreenF(95, 45)
	if !ok {
		t.Errorf("point (95,45) should be visible with viewport at (%d,%d)", c.ViewportX, c.ViewportY)
	}
	_ = mx
	_ = my
}

func TestCenterOnLargeCanvas(t *testing.T) {
	c := newTestCanvas(1000, 1000)
	c.SetViewportSize(80, 24)
	c.CenterOn(500, 500)
	if c.ViewportX != 460 || c.ViewportY != 488 {
		t.Errorf("CenterOn(500,500) = (%d,%d), want (460,488)", c.ViewportX, c.ViewportY)
	}
}

// --- VisibleBounds ---------------------------------------------------------

func TestVisibleBounds(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.SetViewportSize(80, 24)
	c.SetViewport(10, 20)

	minX, minY, maxX, maxY := c.VisibleBounds()
	if minX != 10 || minY != 20 {
		t.Errorf("VisibleBounds min = (%d,%d), want (10,20)", minX, minY)
	}
	if maxX != 89 || maxY != 43 {
		t.Errorf("VisibleBounds max = (%d,%d), want (89,43)", maxX, maxY)
	}
	// Max must be inclusive: the span equals the viewport size.
	if maxX-minX+1 != c.ViewportW || maxY-minY+1 != c.ViewportH {
		t.Errorf("VisibleBounds span (%d,%d) does not match viewport (%d,%d)",
			maxX-minX+1, maxY-minY+1, c.ViewportW, c.ViewportH)
	}
}

func TestVisibleBoundsAtOrigin(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.SetViewportSize(10, 5)
	c.SetViewport(0, 0)

	minX, minY, maxX, maxY := c.VisibleBounds()
	if minX != 0 || minY != 0 || maxX != 9 || maxY != 4 {
		t.Errorf("VisibleBounds = (%d,%d,%d,%d), want (0,0,9,4)", minX, minY, maxX, maxY)
	}
}

// --- cell set / get / clear ------------------------------------------------

func TestSetGetClearCell(t *testing.T) {
	doc := model.NewDocument()
	c := NewCanvas(doc, 50, 30)

	if _, ok := c.GetCell(5, 5); ok {
		t.Error("empty cell should not exist")
	}
	if c.HasCell(5, 5) {
		t.Error("HasCell should be false for an empty cell")
	}
	if c.CellCount() != 0 {
		t.Errorf("CellCount = %d, want 0", c.CellCount())
	}

	c.SetCell(5, 5, 'X', "1", "2")
	cd, ok := c.GetCell(5, 5)
	if !ok {
		t.Fatal("cell should exist after SetCell")
	}
	if cd.Rune != 'X' || cd.FGColor != "1" || cd.BGColor != "2" {
		t.Errorf("cell = %+v, want {X 1 2}", cd)
	}
	if !doc.Dirty {
		t.Error("SetCell should mark the document dirty")
	}
	if !c.HasCell(5, 5) {
		t.Error("HasCell should be true after SetCell")
	}
	if c.CellCount() != 1 {
		t.Errorf("CellCount = %d, want 1", c.CellCount())
	}

	// Overwriting replaces the cell.
	c.SetCell(5, 5, 'Y', "", "")
	cd, _ = c.GetCell(5, 5)
	if cd.Rune != 'Y' || cd.FGColor != "" || cd.BGColor != "" {
		t.Errorf("overwritten cell = %+v, want {Y  }", cd)
	}
	if c.CellCount() != 1 {
		t.Errorf("CellCount after overwrite = %d, want 1", c.CellCount())
	}

	doc.Dirty = false
	c.ClearCell(5, 5)
	if _, ok := c.GetCell(5, 5); ok {
		t.Error("cell should be gone after ClearCell")
	}
	if c.CellCount() != 0 {
		t.Errorf("CellCount after clear = %d, want 0", c.CellCount())
	}
	if !doc.Dirty {
		t.Error("ClearCell should mark the document dirty")
	}

	// Clearing a cell that does not exist is a no-op.
	c.ClearCell(99, 99)
	if c.CellCount() != 0 {
		t.Error("clearing a missing cell should not add one")
	}
}

func TestSetCellNegativeCoordinates(t *testing.T) {
	c := newTestCanvas(50, 30)
	c.SetCell(-3, -7, '#', "", "")
	cd, ok := c.GetCell(-3, -7)
	if !ok || cd.Rune != '#' {
		t.Errorf("negative-coordinate cell = %+v, ok=%v", cd, ok)
	}
}

func TestSetCellNulBecomesSpace(t *testing.T) {
	c := newTestCanvas(50, 30)
	c.SetCell(1, 1, 0, "", "")
	cd, ok := c.GetCell(1, 1)
	if !ok || cd.Rune != ' ' {
		t.Errorf("NUL cell = %+v, ok=%v; want a space rune", cd, ok)
	}
}

func TestNewCanvasNilDoc(t *testing.T) {
	c := NewCanvas(nil, 10, 5)
	if c.Doc == nil {
		t.Fatal("NewCanvas(nil, ...) should create a document")
	}
	c.SetCell(0, 0, 'a', "", "")
	if !c.Doc.Dirty {
		t.Error("the synthesized document should be marked dirty")
	}
}

func TestNewCanvasZeroSize(t *testing.T) {
	c := NewCanvas(model.NewDocument(), 0, 0)
	if c.ViewportW <= 0 || c.ViewportH <= 0 {
		t.Errorf("NewCanvas with 0 size produced viewport (%d,%d)", c.ViewportW, c.ViewportH)
	}
}

// --- EnsureSize ------------------------------------------------------------

func TestEnsureSizeGrowsForShapes(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 50, 30
	c := NewCanvas(doc, 50, 30)
	c.SetViewportSize(20, 10)

	doc.AddShape(model.NewShape(model.ShapeRect, 40, 20, 10, 5))
	c.EnsureSize()

	if c.Width < 60 {
		t.Errorf("Width = %d, want at least 60 (40+10+margin)", c.Width)
	}
	if c.Height < 35 {
		t.Errorf("Height = %d, want at least 35 (20+5+margin)", c.Height)
	}
	if doc.Width != c.Width || doc.Height != c.Height {
		t.Errorf("document size (%d,%d) out of sync with canvas (%d,%d)",
			doc.Width, doc.Height, c.Width, c.Height)
	}
}

func TestEnsureSizeGrowsForFreehandCells(t *testing.T) {
	c := newTestCanvas(50, 30)
	c.SetViewportSize(20, 10)

	c.SetCell(120, 80, '*', "", "")
	c.EnsureSize()

	if c.Width < 130 || c.Height < 90 {
		t.Errorf("canvas = %dx%d after freehand growth, want at least 130x90", c.Width, c.Height)
	}
	if _, ok := c.GetCell(120, 80); !ok {
		t.Error("the freehand cell should still be present after EnsureSize")
	}
}

func TestEnsureSizeKeepsExistingCells(t *testing.T) {
	c := newTestCanvas(50, 30)
	c.SetCell(1, 1, 'a', "", "")
	c.SetCell(2, 1, 'b', "", "")
	c.SetCell(1, 2, 'c', "", "")
	before := make(map[Point]CellData, len(c.Cells))
	for p, cd := range c.Cells {
		before[p] = cd
	}

	c.SetCell(200, 200, 'z', "", "")
	c.EnsureSize()

	if len(c.Cells) != 4 {
		t.Fatalf("cell count = %d, want 4", len(c.Cells))
	}
	for p, want := range before {
		got, ok := c.GetCell(p.X, p.Y)
		if !ok {
			t.Errorf("cell at %v disappeared", p)
			continue
		}
		if got != want {
			t.Errorf("cell at %v = %+v, want %+v", p, got, want)
		}
	}
}

func TestEnsureSizeShiftsNegativeShapes(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 50, 30
	c := NewCanvas(doc, 50, 30)
	c.SetViewportSize(20, 10)

	doc.AddShape(model.NewShape(model.ShapeRect, -20, -15, 5, 5))
	c.EnsureSize()

	s := doc.Shapes[0]
	if s.X < 0 || s.Y < 0 {
		t.Errorf("shape at (%d,%d) should have been shifted into positive space", s.X, s.Y)
	}
	// The shifted shape must still fit inside the canvas.
	if s.X+s.Width > c.Width || s.Y+s.Height > c.Height {
		t.Errorf("shape at (%d,%d) size %dx%d does not fit in %dx%d",
			s.X, s.Y, s.Width, s.Height, c.Width, c.Height)
	}
}

func TestEnsureSizeShiftsNegativeCells(t *testing.T) {
	c := newTestCanvas(50, 30)
	c.SetViewportSize(20, 10)

	c.SetCell(-30, -25, 'q', "", "")
	c.SetCell(-5, -1, 'w', "", "")
	c.EnsureSize()

	for _, p := range []Point{{-30, -25}, {-5, -1}} {
		if _, ok := c.GetCell(p.X, p.Y); ok {
			t.Errorf("stale cell left at %v after shifting", p)
		}
	}
	if len(c.Cells) != 2 {
		t.Fatalf("cell count = %d, want 2", len(c.Cells))
	}
	for p, cd := range c.Cells {
		if p.X < 0 || p.Y < 0 {
			t.Errorf("cell at %v is still in negative space", p)
		}
		_ = cd
	}
	// Both cells must survive the shift with their content intact.
	found := map[rune]bool{}
	for _, cd := range c.Cells {
		found[cd.Rune] = true
	}
	if !found['q'] || !found['w'] {
		t.Errorf("cells lost during shift: %v", found)
	}
}

func TestEnsureSizeNoDoubleShift(t *testing.T) {
	// With a shift of 10, a cell at (-10,0) lands on (0,0) and a cell at
	// (-5,0) lands on (5,0). If the shift were applied twice during map
	// iteration, one of them would end up at (10,0) or (15,0).
	c := newTestCanvas(50, 30)
	c.SetCell(-10, 0, 'a', "", "")
	c.SetCell(-5, 0, 'b', "", "")
	c.EnsureSize()

	if _, ok := c.GetCell(0, 0); !ok {
		t.Error("cell (-10,0) should have moved to (0,0)")
	}
	if _, ok := c.GetCell(5, 0); !ok {
		t.Error("cell (-5,0) should have moved to (5,0)")
	}
	if len(c.Cells) != 2 {
		t.Errorf("cell count = %d, want 2 (double shift would collide/lose one)", len(c.Cells))
	}
}

func TestEnsureSizeIdempotent(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 40, 20
	c := NewCanvas(doc, 40, 20)
	doc.AddShape(model.NewShape(model.ShapeRect, 100, 100, 5, 5))
	c.SetCell(-4, -4, 'x', "", "")

	c.EnsureSize()
	w, h := c.Width, c.Height
	xs := make([]int, len(c.Cells))
	ys := make([]int, len(c.Cells))
	i := 0
	for p := range c.Cells {
		xs[i], ys[i] = p.X, p.Y
		i++
	}
	shapeX, shapeY := doc.Shapes[0].X, doc.Shapes[0].Y

	c.EnsureSize()

	if c.Width != w || c.Height != h {
		t.Errorf("second EnsureSize changed canvas size to %dx%d from %dx%d", c.Width, c.Height, w, h)
	}
	if doc.Shapes[0].X != shapeX || doc.Shapes[0].Y != shapeY {
		t.Errorf("second EnsureSize moved the shape from (%d,%d) to (%d,%d)",
			shapeX, shapeY, doc.Shapes[0].X, doc.Shapes[0].Y)
	}
	for j := range xs {
		if _, ok := c.GetCell(xs[j], ys[j]); !ok {
			t.Errorf("second EnsureSize moved the cell (%d,%d)", xs[j], ys[j])
		}
	}
}

func TestEnsureSizeEmptyCanvas(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 40, 20
	c := NewCanvas(doc, 40, 20)
	c.SetViewportSize(10, 5)
	c.SetViewport(5, 5)

	c.EnsureSize()

	if c.Width != 40 || c.Height != 20 {
		t.Errorf("empty canvas resized to %dx%d", c.Width, c.Height)
	}
	if c.ViewportX != 5 || c.ViewportY != 5 {
		t.Errorf("empty canvas viewport moved to (%d,%d)", c.ViewportX, c.ViewportY)
	}
}

func TestEnsureSizeKeepsViewportInView(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 40, 20
	c := NewCanvas(doc, 40, 20)
	c.SetViewportSize(10, 5)
	c.Scroll(1000, 1000)
	beforeX, beforeY := c.ViewportX, c.ViewportY

	c.EnsureSize() // grows the canvas; the viewport may legitimately move

	if c.ViewportX < 0 || c.ViewportY < 0 {
		t.Errorf("viewport went negative: (%d,%d)", c.ViewportX, c.ViewportY)
	}
	if c.ViewportX > c.Width-c.ViewportW || c.ViewportY > c.Height-c.ViewportH {
		t.Errorf("viewport (%d,%d) out of bounds for %dx%d", c.ViewportX, c.ViewportY, c.Width, c.Height)
	}
	_ = beforeX
	_ = beforeY
}

// --- grid snap -------------------------------------------------------------

func TestSnapToGridDisabled(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.GridSnap = false
	c.GridSize = 4

	if gx, gy := c.SnapToGrid(7, 9); gx != 7 || gy != 9 {
		t.Errorf("snap disabled: (%d,%d), want (7,9)", gx, gy)
	}
}

func TestSnapToGridEnabled(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.GridSnap = true
	c.GridSize = 4

	tests := []struct {
		wx, wy       int
		wantX, wantY int
	}{
		{0, 0, 0, 0},
		{1, 1, 0, 0},
		{3, 3, 0, 0},
		{4, 4, 4, 4},
		{5, 7, 4, 4},
		{7, 9, 4, 8},
		{100, 100, 100, 100},
		{103, 101, 100, 100},
		// Negative coordinates floor toward -inf.
		{-1, -1, -4, -4},
		{-4, -4, -4, -4},
		{-5, -3, -8, -4},
		{-7, -7, -8, -8},
	}
	for _, tc := range tests {
		gx, gy := c.SnapToGrid(tc.wx, tc.wy)
		if gx != tc.wantX || gy != tc.wantY {
			t.Errorf("SnapToGrid(%d,%d) = (%d,%d), want (%d,%d)",
				tc.wx, tc.wy, gx, gy, tc.wantX, tc.wantY)
		}
		// A snapped coordinate must land exactly on a grid line and must
		// never overshoot its input.
		if gx%c.GridSize != 0 || gy%c.GridSize != 0 {
			t.Errorf("SnapToGrid(%d,%d) = (%d,%d) is not on a grid line", tc.wx, tc.wy, gx, gy)
		}
	}
}

func TestSnapToGridGridSizeOne(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.GridSnap = true
	c.GridSize = 1
	if gx, gy := c.SnapToGrid(7, 9); gx != 7 || gy != 9 {
		t.Errorf("GridSize 1: (%d,%d), want (7,9)", gx, gy)
	}
}

func TestSnapToGridZeroOrNegativeGridSize(t *testing.T) {
	c := newTestCanvas(100, 50)
	c.GridSnap = true
	for _, size := range []int{0, -1, -4} {
		c.GridSize = size
		if gx, gy := c.SnapToGrid(7, 9); gx != 7 || gy != 9 {
			t.Errorf("GridSize %d: (%d,%d), want (7,9)", size, gx, gy)
		}
	}
}

func TestDivFloor(t *testing.T) {
	tests := []struct{ a, b, want int }{
		{0, 4, 0},
		{3, 4, 0},
		{4, 4, 1},
		{7, 4, 1},
		{8, 4, 2},
		{-1, 4, -1},
		{-4, 4, -1},
		{-5, 4, -2},
		{-8, 4, -2},
		{-9, 4, -3},
	}
	for _, tc := range tests {
		if got := divFloor(tc.a, tc.b); got != tc.want {
			t.Errorf("divFloor(%d,%d) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

// --- rendering -------------------------------------------------------------

func TestRenderEmptyCanvas(t *testing.T) {
	c := newTestCanvas(20, 10)
	c.SetViewportSize(5, 3)

	got := c.Render()
	// Every row is blank, so trailing blanks are trimmed away.
	want := "\n\n"
	if got != want {
		t.Errorf("Render() = %q, want %q", got, want)
	}
	lines := c.RenderLines()
	if len(lines) != 3 {
		t.Errorf("RenderLines() returned %d lines, want 3", len(lines))
	}
	for _, l := range lines {
		if l != "" {
			t.Errorf("RenderLines() line = %q, want empty", l)
		}
	}
}

func TestRenderCells(t *testing.T) {
	c := newTestCanvas(20, 10)
	c.SetViewportSize(4, 2)
	c.SetCell(0, 0, 'a', "", "")
	c.SetCell(1, 0, 'b', "", "")
	c.SetCell(3, 1, 'd', "", "")

	want := "ab\n   d"
	if got := c.Render(); got != want {
		t.Errorf("Render() = %q, want %q", got, want)
	}
}

func TestRenderOnlyShowsViewport(t *testing.T) {
	c := newTestCanvas(40, 20)
	c.SetViewportSize(3, 2)
	c.SetCell(0, 0, 'x', "", "") // scrolled out of view
	c.SetViewport(10, 10)
	c.SetCell(10, 10, 'y', "", "")
	c.SetCell(11, 10, 'z', "", "")

	// The second row is blank, so its trailing blanks are trimmed.
	want := "yz\n"
	if got := c.Render(); got != want {
		t.Errorf("Render() = %q, want %q", got, want)
	}
	if got := c.RenderPadded(3); got != "yz \n   " {
		t.Errorf("RenderPadded(3) = %q, want %q", got, "yz \n   ")
	}
}

func TestRenderPadded(t *testing.T) {
	c := newTestCanvas(20, 10)
	c.SetViewportSize(4, 2)
	c.SetCell(0, 0, 'a', "", "")

	got := c.RenderPadded(6)
	want := "a     \n      "
	if got != want {
		t.Errorf("RenderPadded(6) = %q, want %q", got, want)
	}
	for _, line := range strings.Split(got, "\n") {
		if DisplayWidth(line) != 6 {
			t.Errorf("RenderPadded line %q has width %d, want 6", line, DisplayWidth(line))
		}
	}
}

func TestRenderWideRune(t *testing.T) {
	c := newTestCanvas(20, 10)
	c.SetViewportSize(4, 1)
	c.SetCell(0, 0, '界', "", "")

	got := c.Render()
	if DisplayWidth(got) != 2 {
		t.Errorf("Render() width = %d, want 2 for a wide rune", DisplayWidth(got))
	}
}

func TestVisibleCellsRowMajor(t *testing.T) {
	c := newTestCanvas(20, 10)
	c.SetViewportSize(2, 2)
	c.SetCell(0, 0, 'a', "", "")
	c.SetCell(1, 0, 'b', "", "")
	c.SetCell(0, 1, 'c', "", "")
	c.SetCell(1, 1, 'd', "", "")

	cells := c.VisibleCells()
	if len(cells) != 4 {
		t.Fatalf("VisibleCells() returned %d cells, want 4", len(cells))
	}
	want := []rune{'a', 'b', 'c', 'd'}
	for i, r := range want {
		if cells[i].Rune != r {
			t.Errorf("VisibleCells()[%d] = %q, want %q", i, cells[i].Rune, r)
		}
	}
}

func TestRenderColors(t *testing.T) {
	c := newTestCanvas(20, 10)
	c.SetViewportSize(2, 1)
	c.SetCell(0, 0, 'a', "196", "")

	got := c.Render()
	if !strings.Contains(got, "\x1b[0;38;5;196m") {
		t.Errorf("Render() = %q, want an SGR foreground sequence", got)
	}
	if DisplayWidth(got) != 1 {
		t.Errorf("Render() width = %d, want 1 (escapes are not printable)", DisplayWidth(got))
	}
}

func TestColorSGR(t *testing.T) {
	tests := []struct{ kind, color, want string }{
		{"fg", "", ""},
		{"fg", "196", "38;5;196"},
		{"bg", "196", "48;5;196"},
		{"fg", "#ff0000", "38;2;255;0;0"},
		{"bg", "#00ff00", "48;2;0;255;0"},
		{"fg", "red", "31"},
		{"bg", "red", "41"},
		{"fg", "brightRed", "91"},
		{"bg", "brightRed", "101"},
		{"fg", "nonsense", ""},
		{"fg", "#zzz", ""},
		{"fg", "256", ""},
	}
	for _, tc := range tests {
		if got := colorSGR(tc.kind, tc.color); got != tc.want {
			t.Errorf("colorSGR(%q,%q) = %q, want %q", tc.kind, tc.color, got, tc.want)
		}
	}
}

func TestDisplayWidth(t *testing.T) {
	tests := []struct {
		s    string
		want int
	}{
		{"", 0},
		{"a", 1},
		{"abc", 3},
		{"\x1b[0;38;5;196ma\x1b[0m", 1},
		{"ab\x1b[31mc\x1b[0m", 3},
		{"界", 2},
	}
	for _, tc := range tests {
		if got := DisplayWidth(tc.s); got != tc.want {
			t.Errorf("DisplayWidth(%q) = %d, want %d", tc.s, got, tc.want)
		}
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		s    string
		w    int
		want string
	}{
		{"abc", 5, "abc"},
		{"abc", 2, "ab\x1b[0m"},
		{"abc", 0, ""},
		{"abc", 3, "abc"},
		{"ab\x1b[31mc\x1b[0m", 1, "a\x1b[0m"},
	}
	for _, tc := range tests {
		if got := Truncate(tc.s, tc.w); got != tc.want {
			t.Errorf("Truncate(%q,%d) = %q, want %q", tc.s, tc.w, got, tc.want)
		}
	}
}

// --- integration-ish ------------------------------------------------------

func TestCellSurvivesScrollAndRender(t *testing.T) {
	c := newTestCanvas(200, 200)
	c.SetViewportSize(10, 10)
	c.SetCell(105, 105, '+', "", "")

	c.Scroll(100, 100)
	sx, sy := c.WorldToScreen(105, 105)
	if sx != 5 || sy != 5 {
		t.Fatalf("cell at screen (%d,%d), want (5,5)", sx, sy)
	}
	lines := c.RenderLines()
	if len(lines) != 10 {
		t.Fatalf("got %d lines, want 10", len(lines))
	}
	if got := lines[5]; got != "     +" {
		t.Errorf("line 5 = %q, want %q", got, "     +")
	}
}

func TestEnsureSizeThenScrollToCell(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 50, 30
	c := NewCanvas(doc, 50, 30)
	c.SetViewportSize(10, 10)

	c.SetCell(300, 300, '#', "", "")
	c.EnsureSize()
	c.CenterOn(300, 300)

	sx, sy := c.WorldToScreen(300, 300)
	if sx != 5 || sy != 5 {
		t.Errorf("cell centered at screen (%d,%d), want (5,5)", sx, sy)
	}
	lines := c.RenderLines()
	if got := lines[sy]; got != "     #" {
		t.Errorf("line %d = %q, want %q", sy, got, "     #")
	}
}

// TestEnsureSizeShiftsConnectorWaypoints checks that pulling content out of
// negative coordinates moves a connector's waypoints along with the shapes.
// They live in the same world coordinate space, and a verbatim (mermaid) route
// is drawn through them as-is, so shifting only the shapes leaves the line
// hanging in the old coordinates — off the top-left of the canvas.
func TestEnsureSizeShiftsConnectorWaypoints(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 50, 30
	c := NewCanvas(doc, 50, 30)

	a := model.NewShape(model.ShapeRect, -4, -6, 6, 4)
	b := model.NewShape(model.ShapeRect, 20, 20, 6, 4)
	doc.AddShape(a)
	doc.AddShape(b)

	conn := model.NewConnector(a.ID, 2, b.ID, 0)
	conn.Verbatim = true
	conn.Waypoints = []model.Point{{X: -6, Y: 10}, {X: 10, Y: 10}}
	doc.AddConnector(conn)

	c.EnsureSize()

	// Everything that was negative is now at or past zero, by one shift.
	shift := 0
	for _, p := range doc.Connectors[0].Waypoints {
		if p.X < 0 || p.Y < 0 {
			t.Fatalf("waypoints %+v still have a negative coordinate after EnsureSize",
				doc.Connectors[0].Waypoints)
		}
		if shift == 0 {
			shift = 6 - p.X
		}
	}
	if shift != 6 {
		t.Errorf("inferred shift = %d, want 6 (the leftmost waypoint was at x=-6)", shift)
	}
	if got := doc.Shapes[0].X; got != 2 {
		t.Errorf("shape X = %d, want 2 (it moved by the same shift)", got)
	}
	if got := doc.Shapes[0].Y; got != 0 {
		t.Errorf("shape Y = %d, want 0 (it moved by the same shift)", got)
	}
}

// TestEnsureSizeGrowsForConnectorWaypoints checks that a route reaching outside
// the boxes it links still stretches the canvas, so the whole line can be
// scrolled to.
func TestEnsureSizeGrowsForConnectorWaypoints(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 50, 30
	c := NewCanvas(doc, 50, 30)
	c.SetViewportSize(20, 10)

	a := model.NewShape(model.ShapeRect, 5, 5, 6, 4)
	b := model.NewShape(model.ShapeRect, 5, 20, 6, 4)
	doc.AddShape(a)
	doc.AddShape(b)

	conn := model.NewConnector(a.ID, 1, b.ID, 3)
	conn.Waypoints = []model.Point{{X: 140, Y: 12}}
	doc.AddConnector(conn)

	c.EnsureSize()

	if c.Width < 150 {
		t.Errorf("Width = %d, want at least 150 to reach the waypoint at x=140", c.Width)
	}
	if doc.Width != c.Width {
		t.Errorf("document width %d out of sync with canvas %d", doc.Width, c.Width)
	}
}
