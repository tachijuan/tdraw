package tools

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

// newFillCanvas returns a canvas and an activated fill tool bound to it.
func newFillCanvas(t *testing.T, w, h int) (*canvas.Canvas, *FillTool) {
	t.Helper()
	cv := canvas.NewCanvas(nil, w, h)
	ft := NewFillTool()
	ft.SetCanvas(cv)
	ft.Activate(cv.Doc)
	return cv, ft
}

// walledBox draws a rectangular wall of '#' cells at (x, y).
func walledBox(cv *canvas.Canvas, x, y, w, h int) {
	for i := 0; i < w; i++ {
		cv.SetCell(x+i, y, '#', "", "")
		cv.SetCell(x+i, y+h-1, '#', "", "")
	}
	for j := 0; j < h; j++ {
		cv.SetCell(x, y+j, '#', "", "")
		cv.SetCell(x+w-1, y+j, '#', "", "")
	}
}

func TestFillToolIdentity(t *testing.T) {
	ft := NewFillTool()
	if ft.Name() != "Fill" {
		t.Errorf("Name() = %q, want Fill", ft.Name())
	}
	if ft.Key() != "f" {
		t.Errorf("Key() = %q, want \"f\"", ft.Key())
	}
	if ft.CursorShape() != ft.drawChar() {
		t.Errorf("CursorShape() = %q, want the fill character %q", ft.CursorShape(), ft.drawChar())
	}
	if ft.Limit() != DefaultFillLimit {
		t.Errorf("Limit() = %d, want %d", ft.Limit(), DefaultFillLimit)
	}
	ft.SetLimit(0)
	if ft.Limit() != DefaultFillLimit {
		t.Errorf("SetLimit(0) = %d, want the default", ft.Limit())
	}
}

func TestFillToolSatisfiesTool(t *testing.T) {
	var _ Tool = NewFillTool()
}

func TestFillToolFillsEnclosedRegion(t *testing.T) {
	cv, ft := newFillCanvas(t, 40, 20)
	walledBox(cv, 2, 2, 8, 5)
	before := cv.CellCount()

	ft.SetStyle('*', "205", "")
	n := ft.Fill(3, 3)

	// The 8x5 box has a 6x3 interior, which starts out empty.
	if n != 18 {
		t.Errorf("Fill() = %d cells, want 18", n)
	}
	if want := before + 18; cv.CellCount() != want {
		t.Errorf("the cell count went from %d to %d, want %d", before, cv.CellCount(), want)
	}
	for y := 3; y <= 5; y++ {
		for x := 3; x <= 7; x++ {
			cd, ok := cv.GetCell(x, y)
			if !ok || cd.Rune != '*' || cd.FGColor != "205" {
				t.Errorf("interior cell (%d,%d) = %+v, ok=%v", x, y, cd, ok)
			}
		}
	}
	// The walls must be untouched.
	for x := 2; x <= 9; x++ {
		cd, _ := cv.GetCell(x, 2)
		if cd.Rune != '#' {
			t.Errorf("wall cell (%d,2) = %q, want '#'", x, cd.Rune)
		}
	}
}

func TestFillToolStopsAtDifferentCharacter(t *testing.T) {
	cv, ft := newFillCanvas(t, 10, 5)
	// A wall across the whole canvas splits it into two regions.
	for y := 0; y < 5; y++ {
		cv.SetCell(4, y, '#', "", "")
	}

	ft.SetStyle('=', "", "")
	n := ft.Fill(2, 2)

	// The left half is 4 cells wide, the wall is 1 and the right half 5.
	if n != 20 {
		t.Errorf("Fill() = %d, want the 20 cells left of the wall", n)
	}
	for y := 0; y < 5; y++ {
		if cd, ok := cv.GetCell(4, y); !ok || cd.Rune != '#' {
			t.Errorf("wall cell (4,%d) = %+v ok=%v, want '#'", y, cd, ok)
		}
		if cd, ok := cv.GetCell(3, y); !ok || cd.Rune != '=' {
			t.Errorf("cell (3,%d) = %+v ok=%v, want '='", y, cd, ok)
		}
	}
	// The region stops at the wall: the far side is untouched.
	if _, ok := cv.GetCell(5, 2); ok {
		t.Error("the fill crossed the wall")
	}
}

func TestFillToolRespectsSeedCharacter(t *testing.T) {
	cv, ft := newFillCanvas(t, 40, 20)
	cv.SetCell(4, 4, '.', "", "") // seed region
	cv.SetCell(4, 5, '.', "", "")
	cv.SetCell(6, 4, '.', "", "") // separate region

	ft.SetStyle('o', "", "")
	n := ft.Fill(4, 4)

	if n != 2 {
		t.Errorf("Fill() = %d, want 2 (only the connected region)", n)
	}
	if cd, ok := cv.GetCell(6, 4); !ok || cd.Rune != '.' {
		t.Errorf("the disconnected region changed: %+v ok=%v", cd, ok)
	}
	if cd, _ := cv.GetCell(4, 4); cd.Rune != 'o' {
		t.Errorf("seed cell = %q, want 'o'", cd.Rune)
	}
}

func TestFillToolTreatsUnsetCellsAsSpaces(t *testing.T) {
	cv, ft := newFillCanvas(t, 20, 10)
	// A single wall cell splits the blank area.
	cv.SetCell(3, 0, '#', "", "")
	cv.SetCell(3, 1, '#', "", "")
	cv.SetCell(3, 2, '#', "", "")
	cv.SetCell(3, 3, '#', "", "")
	cv.SetCell(3, 4, '#', "", "")
	cv.SetCell(3, 5, '#', "", "")
	cv.SetCell(3, 6, '#', "", "")
	cv.SetCell(3, 7, '#', "", "")
	cv.SetCell(3, 8, '#', "", "")
	cv.SetCell(3, 9, '#', "", "")

	ft.SetStyle('%', "", "")
	n := ft.Fill(0, 0)
	if n != 30 {
		t.Errorf("Fill() = %d, want the 30 cells left of the wall", n)
	}
	if cd, ok := cv.GetCell(4, 0); ok && cd.Rune != ' ' {
		t.Errorf("the far side of the wall changed: %+v", cd)
	}
}

func TestFillToolIsBoundedByTheCanvas(t *testing.T) {
	cv, ft := newFillCanvas(t, 10, 5)

	ft.SetStyle('%', "", "")
	n := ft.Fill(0, 0)
	if n != 50 {
		t.Errorf("Fill() = %d, want the whole 10x5 canvas", n)
	}
	for y := 0; y < 5; y++ {
		for x := 0; x < 10; x++ {
			if cd, ok := cv.GetCell(x, y); !ok || cd.Rune != '%' {
				t.Fatalf("cell (%d,%d) not filled: %+v ok=%v", x, y, cd, ok)
			}
		}
	}
}

func TestFillToolOutsideCanvas(t *testing.T) {
	cv, ft := newFillCanvas(t, 10, 5)

	if n := ft.Fill(-1, 0); n != 0 {
		t.Errorf("Fill(-1,0) = %d, want 0", n)
	}
	if ft.LastError() == "" {
		t.Error("filling outside the canvas should record an error")
	}
	if n := ft.Fill(10, 0); n != 0 {
		t.Errorf("Fill(10,0) = %d, want 0", n)
	}
	if cv.CellCount() != 0 {
		t.Errorf("CellCount() = %d, want 0", cv.CellCount())
	}
}

func TestFillToolHonoursTheCellLimit(t *testing.T) {
	cv, ft := newFillCanvas(t, 100, 100)
	ft.SetLimit(5)

	n := ft.Fill(0, 0)
	if n < 1 {
		t.Fatalf("Fill() = %d, want at least one cell", n)
	}
	// The canvas holds 10000 cells; the limit must keep the fill far below that.
	if n > 20 {
		t.Errorf("Fill() = %d, want the limit to bound the work", n)
	}
	if !strings.Contains(ft.LastError(), "limit") {
		t.Errorf("LastError() = %q, want a limit complaint", ft.LastError())
	}
	if cv.CellCount() > 20 {
		t.Errorf("the fill wrote %d cells", cv.CellCount())
	}
}

func TestFillToolIgnoresMotionAndOtherButtons(t *testing.T) {
	cv, ft := newFillCanvas(t, 20, 10)

	ft.HandleMouse(move(3, 3), cv.Doc)
	ft.HandleMouse(release(3, 3), cv.Doc)
	if cv.CellCount() != 0 {
		t.Error("only a press should fill")
	}

	ft.HandleMouse(MouseEvent{Type: MousePress, X: 3, Y: 3, Button: 2}, cv.Doc)
	if cv.CellCount() != 0 {
		t.Error("a right click should not fill")
	}

	ft.HandleMouse(press(3, 3), cv.Doc)
	if cv.CellCount() == 0 {
		t.Error("a left click should fill")
	}
}

func TestFillToolWithoutCanvasReportsError(t *testing.T) {
	doc := newDoc()
	ft := NewFillTool()
	ft.Activate(doc)

	if n := ft.Fill(1, 1); n != 0 {
		t.Errorf("Fill() = %d, want 0", n)
	}
	if ft.LastError() == "" {
		t.Error("filling without a canvas should record an error")
	}
}

func TestFillToolMarksDocumentDirty(t *testing.T) {
	cv, ft := newFillCanvas(t, 10, 10)
	cv.Doc.Dirty = false

	ft.Fill(2, 2)
	if !cv.Doc.Dirty {
		t.Error("filling should mark the document dirty")
	}
}

func TestFillToolNoopWhenAlreadyMatching(t *testing.T) {
	cv, ft := newFillCanvas(t, 20, 10)
	walledBox(cv, 2, 2, 6, 4)
	before := cv.CellCount()

	// The clicked wall cell already holds '#' with the default colors, so the
	// fill has nothing to do.
	ft.SetStyle('#', "", "")
	if n := ft.Fill(2, 2); n != 0 {
		t.Errorf("Fill() = %d, want 0 when nothing would change", n)
	}
	if cv.CellCount() != before {
		t.Errorf("the cell count changed from %d to %d", before, cv.CellCount())
	}
	if ft.LastError() != "" {
		t.Errorf("LastError() = %q, want none", ft.LastError())
	}
}

func TestFillToolCycleCharacter(t *testing.T) {
	_, ft := newFillCanvas(t, 20, 10)
	start := ft.drawChar()
	ft.HandleKey(".", ft.doc)
	if ft.drawChar() == start {
		t.Error("'.' should change the fill character")
	}
	if ft.CursorShape() != ft.drawChar() {
		t.Error("the cursor should follow the fill character")
	}
}

// TestFillToolCycleOrderChecksTheDocumentedOrder verifies the fill tool starts
// on the lightest entry of the cycle and walks it in both directions.
func TestFillToolCycleOrderChecksTheDocumentedOrder(t *testing.T) {
	_, ft := newFillCanvas(t, 20, 10)

	if got := ft.drawChar(); got != DrawChars[len(DrawChars)-1] {
		t.Fatalf("the fill tool starts on %q, want the lightest entry %q",
			got, DrawChars[len(DrawChars)-1])
	}
	// Walking off the light end wraps to the dense one, then "," steps back.
	ft.HandleKey(".", ft.doc)
	if got := ft.drawChar(); got != DrawChars[0] {
		t.Errorf("'.' past the lightest entry gave %q, want %q", got, DrawChars[0])
	}
	ft.HandleKey(",", ft.doc)
	if got := ft.drawChar(); got != DrawChars[len(DrawChars)-1] {
		t.Errorf("',' back gave %q, want %q", got, DrawChars[len(DrawChars)-1])
	}
	ft.HandleKey(",", ft.doc)
	if got := ft.drawChar(); got != DrawChars[len(DrawChars)-2] {
		t.Errorf("',' gave %q, want %q", got, DrawChars[len(DrawChars)-2])
	}
}

// TestFillToolCycleReportsTheNewCharacter checks the press is visible: the tool
// publishes the character the next click will paint.
func TestFillToolCycleReportsTheNewCharacter(t *testing.T) {
	_, ft := newFillCanvas(t, 20, 10)

	ft.HandleKey(".", ft.doc)
	msg := ft.LastError()
	if msg == "" {
		t.Fatal("picking a fill character should record a status message")
	}
	if !strings.Contains(msg, string(ft.drawChar())) {
		t.Errorf("the message %q does not name the selected character %q", msg, ft.drawChar())
	}
	if !strings.Contains(msg, "[,.]") {
		t.Errorf("the message %q does not repeat the keys that change it", msg)
	}
}

// TestFillToolCycleKeepsColors verifies cycling only ever changes the glyph.
func TestFillToolCycleKeepsColors(t *testing.T) {
	_, ft := newFillCanvas(t, 20, 10)
	ft.SetStyle('.', "205", "16")

	ft.HandleKey(",", ft.doc)
	char, fg, bg := ft.Style()
	if char == '.' {
		t.Error("',' should have changed the fill character")
	}
	if fg != "205" || bg != "16" {
		t.Errorf("cycling changed the colors to %q/%q, want 205/16", fg, bg)
	}
}

// TestFillToolPaintsWithTheCycledCharacter ties the selection to the click: the
// character picked with "," / "." is the one a click on empty canvas paints.
func TestFillToolPaintsWithTheCycledCharacter(t *testing.T) {
	cv, ft := newFillCanvas(t, 10, 5)

	// The default is the lightest entry; one press of "," moves to the next one.
	ft.HandleKey(",", ft.doc)
	want := ft.drawChar()

	ft.HandleMouse(press(0, 0), cv.Doc)
	if n := cv.CellCount(); n != 50 {
		t.Fatalf("the fill wrote %d cells, want the whole 10x5 canvas", n)
	}
	for y := 0; y < 5; y++ {
		for x := 0; x < 10; x++ {
			cd, ok := cv.GetCell(x, y)
			if !ok || cd.Rune != want {
				t.Fatalf("cell (%d,%d) = %+v ok=%v, want the selected %q", x, y, cd, ok, want)
			}
		}
	}
}

// TestFillToolClickOnShapeVsCanvas checks the split between the two targets
// follows the shape's visible outline: the empty corners of a diamond belong to
// the canvas, not to the shape.
func TestFillToolClickOnShapeVsCanvas(t *testing.T) {
	cv, ft := newFillCanvas(t, 30, 20)
	d := model.NewShape(model.ShapeDiamond, 10, 5, 11, 7)
	cv.Doc.AddShape(d)
	shape := &cv.Doc.Shapes[len(cv.Doc.Shapes)-1]

	// The bounding-box corner (10,5) is empty canvas next to the drawn outline,
	// even though HitTest would call it part of the shape.
	if HitTest(cv.Doc, 10, 5) == nil {
		t.Fatal("the test depends on the bounding-box corner being inside HitTest")
	}
	ft.HandleMouse(press(10, 5), cv.Doc)
	if shape.FillChar != ' ' {
		t.Errorf("clicking the diamond's empty corner painted the shape (FillChar = %q)", shape.FillChar)
	}
	if cv.CellCount() == 0 {
		t.Error("clicking the diamond's empty corner should flood the canvas")
	}

	// A click on the drawn outline (the middle row) fills the shape instead and
	// leaves the canvas alone.
	cv2, ft2 := newFillCanvas(t, 30, 20)
	d2 := model.NewShape(model.ShapeDiamond, 10, 5, 11, 7)
	cv2.Doc.AddShape(d2)
	shape2 := &cv2.Doc.Shapes[len(cv2.Doc.Shapes)-1]
	ft2.HandleMouse(press(15, 8), cv2.Doc)
	if shape2.FillChar == ' ' {
		t.Errorf("clicking the diamond's interior did not paint it (FillChar = %q)", shape2.FillChar)
	}
	if n := cv2.CellCount(); n != 0 {
		t.Errorf("the click on the shape wrote %d freehand cells, want 0", n)
	}
}

// TestHitTestInterior covers the fill tool's own hit test: it answers "is this
// on the drawn shape", ignores hidden shapes and keeps HitTest's z-order rule.
func TestHitTestInterior(t *testing.T) {
	doc := model.NewDocument()
	addRect(doc, 5, 5, 4, 4)

	if got := hitTestInterior(doc, 6, 6); got == nil {
		t.Error("the interior of the rectangle should be hit")
	}
	if got := hitTestInterior(doc, 4, 4); got != nil {
		t.Error("a point outside the bounding box should not be hit")
	}
	if got := hitTestInterior(nil, 0, 0); got != nil {
		t.Error("hit testing a nil document should return nil")
	}

	// A hidden shape is canvas as far as the fill tool is concerned.
	hidden := model.NewShape(model.ShapeRect, 20, 20, 4, 4)
	hidden.Hidden = true
	doc.AddShape(hidden)
	if got := hitTestInterior(doc, 21, 21); got != nil {
		t.Error("a hidden shape should not be filled")
	}

	// The topmost shape wins, matching HitTest.
	lower := addRect(doc, 5, 5, 4, 4)
	upper := model.NewShape(model.ShapeRect, 6, 6, 2, 2)
	upper.ZIndex = lower.ZIndex + 1
	doc.AddShape(upper)
	if got := hitTestInterior(doc, 6, 6); got == nil || got.ID != upper.ID {
		t.Errorf("hitTestInterior(6,6) = %v, want the shape drawn on top", got)
	}
}
