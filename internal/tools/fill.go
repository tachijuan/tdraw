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
type FillTool struct {
	freehandBase
	doc   *model.Document
	limit int
}

// NewFillTool creates a fill tool that paints a dotted character.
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

// HandleKey processes a key press. The fill tool has no keys of its own; the
// character and colors are shared with the pencil and can be changed with "["
// and "]" there.
func (t *FillTool) HandleKey(key string, doc *model.Document) Tool {
	t.doc = doc
	switch key {
	case "[":
		t.SetStyle(nextPencilChar(t.drawChar(), -1), t.fg, t.bg)
	case "]":
		t.SetStyle(nextPencilChar(t.drawChar(), 1), t.fg, t.bg)
	}
	return nil
}

// HandleMouse processes a mouse event. A left-button press flood fills the
// clicked cell; motion and release are ignored.
func (t *FillTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.doc = doc
	if evt.Type != MousePress || evt.Button != 0 {
		return nil
	}
	t.Fill(evt.X, evt.Y)
	return nil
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

	target := cellRune(cv, x, y)
	char := t.drawChar()
	fg, bg := t.fg, t.bg
	if char == target && fg == fgOf(cv, x, y) && bg == bgOf(cv, x, y) {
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
	if !ok || cd.Rune == 0 {
		return ' '
	}
	return cd.Rune
}

// fgOf returns the foreground color stored at (x, y), or "".
func fgOf(cv *canvas.Canvas, x, y int) string {
	cd, _ := cv.GetCell(x, y)
	return cd.FGColor
}

// bgOf returns the background color stored at (x, y), or "".
func bgOf(cv *canvas.Canvas, x, y int) string {
	cd, _ := cv.GetCell(x, y)
	return cd.BGColor
}
