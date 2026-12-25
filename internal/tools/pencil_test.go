package tools

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/canvas"
)

// newPencilCanvas returns a canvas and an activated pencil tool bound to it.
func newPencilCanvas(t *testing.T, w, h int) (*canvas.Canvas, *PencilTool) {
	t.Helper()
	cv := canvas.NewCanvas(nil, w, h)
	pt := NewPencilTool()
	pt.SetCanvas(cv)
	pt.Activate(cv.Doc)
	return cv, pt
}

func TestPencilToolIdentity(t *testing.T) {
	pt := NewPencilTool()
	if pt.Name() != "Pencil" {
		t.Errorf("Name() = %q, want Pencil", pt.Name())
	}
	if pt.Key() != "p" {
		t.Errorf("Key() = %q, want \"p\"", pt.Key())
	}
	if pt.CursorShape() == 0 {
		t.Error("CursorShape() should not be zero")
	}
	char, _, _ := pt.Style()
	if char != DefaultFreehandChar {
		t.Errorf("default draw char = %q, want %q", char, DefaultFreehandChar)
	}
}

func TestPencilToolSatisfiesTool(t *testing.T) {
	var _ Tool = NewPencilTool()
}

func TestPencilToolDrawsOnPress(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(press(3, 4), cv.Doc)
	if !pt.IsDrawing() {
		t.Fatal("tool should be drawing after press")
	}
	cd, ok := cv.GetCell(3, 4)
	if !ok {
		t.Fatal("press should draw a cell")
	}
	if cd.Rune != DefaultFreehandChar {
		t.Errorf("cell rune = %q, want %q", cd.Rune, DefaultFreehandChar)
	}
	if !cv.Doc.Dirty {
		t.Error("drawing should mark the document dirty")
	}

	pt.HandleMouse(release(3, 4), cv.Doc)
	if pt.IsDrawing() {
		t.Error("release should end the stroke")
	}
}

func TestPencilToolDragDrawsContinuousLine(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(press(0, 0), cv.Doc)
	pt.HandleMouse(move(19, 0), cv.Doc)

	// Every cell along the path must be filled: a fast drag must not leave gaps.
	for x := 0; x <= 19; x++ {
		if _, ok := cv.GetCell(x, 0); !ok {
			t.Errorf("gap in the stroke at (%d,0)", x)
		}
	}
	if n := cv.CellCount(); n != 20 {
		t.Errorf("stroke wrote %d cells, want 20", n)
	}
}

func TestPencilToolDrawsDiagonal(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(press(2, 2), cv.Doc)
	pt.HandleMouse(move(8, 8), cv.Doc)
	pt.HandleMouse(release(8, 8), cv.Doc)

	for i := 0; i <= 6; i++ {
		if _, ok := cv.GetCell(2+i, 2+i); !ok {
			t.Errorf("diagonal stroke is missing (%d,%d)", 2+i, 2+i)
		}
	}
}

func TestPencilToolStrokeFollowsEveryMotionEvent(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(press(0, 5), cv.Doc)
	pt.HandleMouse(move(4, 5), cv.Doc)
	pt.HandleMouse(move(4, 9), cv.Doc)
	pt.HandleMouse(release(9, 9), cv.Doc)

	for _, p := range []struct{ x, y int }{
		{0, 5}, {2, 5}, {4, 5}, {4, 7}, {4, 9}, {7, 9}, {9, 9},
	} {
		if _, ok := cv.GetCell(p.x, p.y); !ok {
			t.Errorf("stroke is missing (%d,%d)", p.x, p.y)
		}
	}
}

func TestPencilToolIgnoresOtherButtons(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(MouseEvent{Type: MousePress, X: 3, Y: 3, Button: 2}, cv.Doc)
	if pt.IsDrawing() {
		t.Error("right button should not start a stroke")
	}
	pt.HandleMouse(move(7, 7), cv.Doc)
	if cv.CellCount() != 0 {
		t.Errorf("right drag drew %d cells, want 0", cv.CellCount())
	}
}

func TestPencilToolMoveAndReleaseWithoutPressAreIgnored(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(move(5, 5), cv.Doc)
	pt.HandleMouse(release(6, 6), cv.Doc)
	if cv.CellCount() != 0 {
		t.Errorf("got %d cells, want 0", cv.CellCount())
	}
}

func TestPencilToolStyleAndColor(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.SetStyle('#', "205", "16")
	pt.HandleMouse(press(1, 1), cv.Doc)
	cd, ok := cv.GetCell(1, 1)
	if !ok {
		t.Fatal("cell was not drawn")
	}
	if cd.Rune != '#' {
		t.Errorf("cell rune = %q, want '#'", cd.Rune)
	}
	if cd.FGColor != "205" || cd.BGColor != "16" {
		t.Errorf("cell colors = %q/%q, want 205/16", cd.FGColor, cd.BGColor)
	}
}

func TestPencilToolCycleCharacter(t *testing.T) {
	_, pt := newPencilCanvas(t, 40, 20)

	start := pt.drawChar()
	pt.HandleKey(".", pt.doc)
	if pt.drawChar() == start {
		t.Error("'.' should change the draw character")
	}
	char := pt.drawChar()
	for i := 0; i < len(DrawChars); i++ {
		pt.HandleKey(",", pt.doc)
	}
	if pt.drawChar() != char {
		t.Errorf("cycling through the character list did not return to %q, got %q", char, pt.drawChar())
	}
}

// TestPencilToolCycleOrderChecksTheDocumentedOrder verifies the cycle really
// runs from the densest entry to the lightest one and back, in both directions,
// starting from the pencil's default.
func TestPencilToolCycleOrderChecksTheDocumentedOrder(t *testing.T) {
	_, pt := newPencilCanvas(t, 40, 20)

	if got := pt.drawChar(); got != DrawChars[0] {
		t.Fatalf("the pencil starts on %q, want the densest entry %q", got, DrawChars[0])
	}
	pt.HandleKey(".", pt.doc)
	if got := pt.drawChar(); got != DrawChars[1] {
		t.Errorf("'.' from the densest entry gave %q, want %q", got, DrawChars[1])
	}
	pt.HandleKey(",", pt.doc)
	if got := pt.drawChar(); got != DrawChars[0] {
		t.Errorf("',' back from %q gave %q, want %q", DrawChars[1], got, DrawChars[0])
	}
	// Walking off the dense end wraps to the light one.
	pt.HandleKey(",", pt.doc)
	if got := pt.drawChar(); got != DrawChars[len(DrawChars)-1] {
		t.Errorf("',' past the densest entry gave %q, want %q", got, DrawChars[len(DrawChars)-1])
	}
}

// TestPencilToolCycleReportsTheNewCharacter checks the press is not silent: the
// tool publishes the character it will draw so the status line can show it.
func TestPencilToolCycleReportsTheNewCharacter(t *testing.T) {
	_, pt := newPencilCanvas(t, 40, 20)

	pt.HandleKey(".", pt.doc)
	msg := pt.LastError()
	if msg == "" {
		t.Fatal("picking a character should record a status message")
	}
	if !strings.Contains(msg, string(pt.drawChar())) {
		t.Errorf("the message %q does not name the selected character %q", msg, pt.drawChar())
	}
	if !strings.Contains(msg, "[,.]") {
		t.Errorf("the message %q does not repeat the keys that change it", msg)
	}
	// The cursor previews the selection, exactly like the fill tool's.
	if pt.CursorShape() != pt.drawChar() {
		t.Errorf("CursorShape() = %q, want the selected character %q", pt.CursorShape(), pt.drawChar())
	}
}

// TestPencilToolCycleKeepsColors verifies cycling only ever changes the glyph.
func TestPencilToolCycleKeepsColors(t *testing.T) {
	_, pt := newPencilCanvas(t, 40, 20)
	pt.SetStyle('#', "205", "16")

	pt.HandleKey(".", pt.doc)
	char, fg, bg := pt.Style()
	if char == '#' {
		t.Error("'.' should have changed the character")
	}
	if fg != "205" || bg != "16" {
		t.Errorf("cycling changed the colors to %q/%q, want 205/16", fg, bg)
	}
}

func TestPencilToolZeroCharFallsBackToDefault(t *testing.T) {
	_, pt := newPencilCanvas(t, 40, 20)
	pt.SetStyle(0, "", "")
	if char, _, _ := pt.Style(); char != DefaultFreehandChar {
		t.Errorf("Style() = %q, want the default character", char)
	}
}

func TestPencilToolEscapeCancelsStroke(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(press(1, 1), cv.Doc)
	pt.HandleKey("escape", cv.Doc)
	if pt.IsDrawing() {
		t.Fatal("escape should cancel the stroke")
	}
	before := cv.CellCount()
	pt.HandleMouse(move(9, 9), cv.Doc)
	if cv.CellCount() != before {
		t.Error("a cancelled stroke should not draw")
	}
}

func TestPencilToolDeactivateCancelsStroke(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(press(1, 1), cv.Doc)
	pt.Deactivate(cv.Doc)
	if pt.IsDrawing() {
		t.Error("deactivating should cancel the stroke")
	}
	pt.HandleMouse(move(9, 9), cv.Doc)
	if cv.CellCount() != 1 {
		t.Errorf("got %d cells after deactivating, want 1", cv.CellCount())
	}
}

func TestPencilToolWithoutCanvasReportsError(t *testing.T) {
	doc := newDoc()
	pt := NewPencilTool()
	pt.Activate(doc)

	pt.HandleMouse(press(1, 1), doc)
	if pt.LastError() == "" {
		t.Error("drawing without a canvas should record an error")
	}
	if pt.IsDrawing() {
		t.Error("a stroke with no canvas should not stay in progress")
	}
	if pt.CellsDrawn() != 0 {
		t.Errorf("CellsDrawn() = %d, want 0", pt.CellsDrawn())
	}
}

func TestPencilToolGridSnap(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)
	cv.GridSnap = true
	cv.GridSize = 4

	pt.HandleMouse(press(5, 6), cv.Doc)
	if _, ok := cv.GetCell(4, 4); !ok {
		t.Error("the press should be snapped to the grid cell containing it")
	}
	if _, ok := cv.GetCell(5, 6); ok {
		t.Error("an unsnapped cell was written")
	}
}

func TestPencilToolCellsDrawnCounter(t *testing.T) {
	cv, pt := newPencilCanvas(t, 40, 20)

	pt.HandleMouse(press(0, 0), cv.Doc)
	pt.HandleMouse(release(4, 0), cv.Doc)
	if got := pt.CellsDrawn(); got != 5 {
		t.Errorf("CellsDrawn() = %d, want 5", got)
	}
	if _, ok := cv.GetCell(0, 0); !ok {
		t.Error("the press point should be drawn even when it is re-released")
	}
}

// cpoint builds a canvas point for test tables.
func cpoint(x, y int) canvas.Point { return canvas.Point{X: x, Y: y} }

// linePoints collects the points eachLinePoint visits, in order.
func linePoints(x0, y0, x1, y1 int) []canvas.Point {
	var pts []canvas.Point
	eachLinePoint(x0, y0, x1, y1, func(x, y int) {
		pts = append(pts, cpoint(x, y))
	})
	return pts
}

func TestEachLinePointEndpoints(t *testing.T) {
	tests := []struct {
		name           string
		x0, y0, x1, y1 int
		want           []canvas.Point
	}{
		{"single point", 3, 3, 3, 3, []canvas.Point{cpoint(3, 3)}},
		{"horizontal", 0, 0, 3, 0, []canvas.Point{cpoint(0, 0), cpoint(1, 0), cpoint(2, 0), cpoint(3, 0)}},
		{"negative direction", 3, 0, 0, 0, []canvas.Point{cpoint(3, 0), cpoint(2, 0), cpoint(1, 0), cpoint(0, 0)}},
		{"vertical", 0, 0, 0, 2, []canvas.Point{cpoint(0, 0), cpoint(0, 1), cpoint(0, 2)}},
		{"diagonal", 0, 0, 2, 2, []canvas.Point{cpoint(0, 0), cpoint(1, 1), cpoint(2, 2)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := linePoints(tt.x0, tt.y0, tt.x1, tt.y1)
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestEachLinePointCoversEveryCell(t *testing.T) {
	// A long stroke must visit exactly one cell per column it crosses and each
	// step must touch the next cell, otherwise a fast drag leaves gaps.
	pts := linePoints(0, 0, 50, 13)
	if len(pts) != 51 {
		t.Fatalf("line from (0,0) to (50,13) has %d points, want 51", len(pts))
	}
	for i, p := range pts {
		if p.X != i {
			t.Fatalf("point %d is at x=%d, want %d", i, p.X, i)
		}
		if i > 0 {
			dy := p.Y - pts[i-1].Y
			if dy < -1 || dy > 1 {
				t.Fatalf("step from (%d,%d) to (%d,%d) jumps %d rows",
					pts[i-1].X, pts[i-1].Y, p.X, p.Y, dy)
			}
		}
	}
	if last := pts[len(pts)-1]; last != cpoint(50, 13) {
		t.Errorf("line ends at (%d,%d), want (50,13)", last.X, last.Y)
	}
}
