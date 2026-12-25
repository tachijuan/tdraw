package tools

import (
	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

// DefaultFillLimit caps how many cells one bucket fill may touch, so that a
// click on an enormous empty canvas cannot freeze the UI.
const DefaultFillLimit = 500000

// FillTool performs a bucket (flood) fill over the freehand cell layer.
//
// Clicking spreads the tool's character and colors over the contiguous region
// of cells that hold the same character as the clicked cell. Empty cells count
// as spaces, so clicking blank space fills the blank area around the pointer
// and stops at the first cell holding something else. The search is bounded by
// the canvas size and by FillTool.Limit.
//
// The character is picked with the same "," / "." cycle the pencil uses (see
// DrawChars); it runs from the densest texture to the lightest and the fill tool
// starts on the lightest. CursorShape reports it so the cursor previews the
// next click.
type FillTool struct {
	freehandBase
	doc   *model.Document
	limit int
}

// NewFillTool creates a fill tool that starts on the lightest character of the
// cycle, which is the "." end the fill tool defaults to.
func NewFillTool() *FillTool {
	t := &FillTool{limit: DefaultFillLimit}
	t.SetStyle('.', "", "")
	return t
}

// Name returns the display name of the tool.
func (t *FillTool) Name() string { return "Fill" }

// Key returns the single-key shortcut for this tool.
func (t *FillTool) Key() string { return "f" }

// CursorShape returns the cursor character for this tool: the character the
// next click will paint.
func (t *FillTool) CursorShape() rune { return t.drawChar() }

// Activate makes the tool active.
func (t *FillTool) Activate(doc *model.Document) {
	t.doc = doc
	t.err = ""
}

// Deactivate is called when the tool is replaced by another.
func (t *FillTool) Deactivate(doc *model.Document) {
	t.doc = doc
}

// Limit returns the maximum number of cells one fill may touch.
func (t *FillTool) Limit() int { return t.limit }

// SetLimit sets the maximum number of cells one fill may touch. A value below
// one restores DefaultFillLimit.
func (t *FillTool) SetLimit(n int) {
	if n < 1 {
		n = DefaultFillLimit
	}
	t.limit = n
}

// HandleKey processes a key press. The fill tool steps through the same
// character cycle as the pencil (see DrawChars): "," moves toward the denser
// end and "." toward the lighter one, and each press records the new character
// as a status message so the choice is visible. The colors are kept.
func (t *FillTool) HandleKey(key string, doc *model.Document) Tool {
	t.doc = doc
	switch key {
	case ",":
		t.CycleChar(-1)
		t.announceChar("fill")
	case ".":
		t.CycleChar(1)
		t.announceChar("fill")
	}
	return nil
}

// HandleMouse processes a mouse event. A left-button press fills the shape
// under the pointer (its interior fill character and background), or flood
// fills the freehand layer when the click lands on empty canvas. Motion and
// release are ignored.
//
// The split between the two cases follows the shape's *visible* outline, not
// its bounding box: the empty corners of a diamond or a circle belong to the
// canvas, so clicking there floods the canvas and stops at the drawn outline
// instead of painting the shape the pointer never touched.
func (t *FillTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.doc = doc
	if evt.Type != MousePress || evt.Button != 0 {
		return nil
	}
	// Clicking a shape fills that shape, not the canvas around it.
	if s := hitTestInterior(doc, evt.X, evt.Y); s != nil {
		t.fillShape(s)
		return nil
	}
	t.Fill(evt.X, evt.Y)
	return nil
}

// hitTestInterior returns the topmost visible shape whose visible interior
// contains (x, y), or nil when the point is on empty canvas.
//
// HitTest answers "is this inside the shape's bounding box", which is the right
// question for selecting or moving a shape but the wrong one for filling: a
// click must land on what is actually drawn. The z-order rule matches HitTest,
// so overlapping shapes are filled by the one drawn on top.
func hitTestInterior(doc *model.Document, x, y int) *model.Shape {
	if doc == nil {
		return nil
	}
	var best *model.Shape
	bestZ := 0
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		if !s.InteriorContains(x, y) {
			continue
		}
		if best == nil || s.ZIndex >= bestZ {
			best = s
			bestZ = s.ZIndex
		}
	}
	return best
}

// fillShape paints a shape's interior with the tool's current character and
// background colour.
func (t *FillTool) fillShape(s *model.Shape) {
	if s == nil {
		return
	}
	char := t.drawChar()
	if char != 0 {
		s.FillChar = char
	}
	if t.bg != "" {
		s.BGColor = t.bg
	}
	if t.doc != nil {
		t.doc.Dirty = true
	}
	t.err = ""
}

// shapeBlocks reports whether (x, y) lies inside a visible shape, so a
// freehand flood fill stops at shape outlines instead of leaking through them.
func shapeBlocks(doc *model.Document, x, y int) bool {
	if doc == nil {
		return false
	}
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		if s.InteriorContains(x, y) {
			return true
		}
	}
	return false
}

// Fill flood fills the region containing (x, y) and returns the number of cells
// painted. It reports 0 when the tool has no canvas, when (x, y) lies outside
// the canvas, or when nothing could be painted.
func (t *FillTool) Fill(x, y int) int {
	cv := t.cv
	if cv == nil {
		t.err = "fill has no canvas"
		return 0
	}

	w, h := cv.Width, cv.Height
	if w <= 0 {
		w = canvas.DefaultCanvasWidth
	}
	if h <= 0 {
		h = canvas.DefaultCanvasHeight
	}
	if x < 0 || y < 0 || x >= w || y >= h {
		t.err = "fill is outside the canvas"
		return 0
	}

	seed, hadSeed := cv.GetCell(x, y)
	target := cellRuneOf(seed, hadSeed)
	char := t.drawChar()
	fg, bg := t.fg, t.bg
	if char == target && (!hadSeed || (seed.FGColor == fg && seed.BGColor == bg)) {
		// The region already holds exactly what would be painted.
		t.err = ""
		return 0
	}

	type cell struct{ x, y int }
	start := cell{x, y}
	visited := map[cell]bool{start: true}
	queue := []cell{start}
	filled := 0
	truncated := false

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		cv.SetCell(cur.x, cur.y, char, fg, bg)
		filled++

		if len(queue) >= t.limit {
			truncated = true
			break
		}
		for _, next := range [...]cell{
			{cur.x + 1, cur.y},
			{cur.x - 1, cur.y},
			{cur.x, cur.y + 1},
			{cur.x, cur.y - 1},
		} {
			if next.x < 0 || next.y < 0 || next.x >= w || next.y >= h {
				continue
			}
			if visited[next] {
				continue
			}
			visited[next] = true
			// Shapes are walls: the fill stops at their outline instead of
			// flooding through the whole canvas.
			if shapeBlocks(t.doc, next.x, next.y) {
				continue
			}
			if cellRune(cv, next.x, next.y) != target {
				continue
			}
			queue = append(queue, next)
		}
	}

	t.err = ""
	if truncated {
		t.err = "fill stopped at the cell limit"
	}
	if t.doc != nil {
		t.doc.Dirty = true
	}
	if cv.Doc != nil {
		cv.Doc.Dirty = true
	}
	return filled
}

// cellRune returns the rune stored at (x, y), treating an unset cell and a NUL
// rune as a space.
func cellRune(cv *canvas.Canvas, x, y int) rune {
	cd, ok := cv.GetCell(x, y)
	return cellRuneOf(cd, ok)
}

// cellRuneOf applies the same "unset means space" rule to an already fetched
// cell.
func cellRuneOf(cd canvas.CellData, ok bool) rune {
	if !ok || cd.Rune == 0 {
		return ' '
	}
	return cd.Rune
}
