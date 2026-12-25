package render

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// TestRenderMarchingBoxDrawsDashedRect verifies the animated selection box
// draws a dashed rectangle one cell outside the given bounds, in the
// selection-handle colour, with gaps in the dash pattern.
func TestRenderMarchingBoxDrawsDashedRect(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	buf := NewCellBuffer(30, 20)
	r := NewRenderer()
	// Box around content (5,5)-(10,8): the outline sits at (4,4)-(11,9).
	r.RenderMarchingBox(buf, 5, 5, 10, 8, 0)

	// Every cell of the outline must carry either a dash or nothing (a gap),
	// never a shape cell, and every dash must use the selection colour.
	for _, p := range []struct{ x, y int }{
		{4, 4}, {11, 4}, {4, 9}, {11, 9}, // corners
		{6, 4}, {5, 9}, // top/bottom edges
		{4, 6}, {11, 6}, // left/right edges
	} {
		c, ok := buf.Get(p.x, p.y)
		if !ok {
			t.Fatalf("cell (%d,%d) out of buffer", p.x, p.y)
		}
		if !c.Blank() && c.FGColor != ColorSelectionHandle {
			t.Errorf("cell (%d,%d) = %+v, want selection-handle colour when dashed", p.x, p.y, c)
		}
	}

	// The outline must actually be dashed: at least one cell on each edge is
	// a gap in some frame of the animation.
	dashed := 0
	for x := 4; x <= 11; x++ {
		if c, _ := buf.Get(x, 4); !c.Blank() {
			dashed++
		}
	}
	if dashed == 0 || dashed == 8 {
		t.Errorf("top edge has %d dash cells, want a strict subset of the 8 edge cells", dashed)
	}

	// Cells inside and outside the box are untouched.
	if c, _ := buf.Get(5, 5); !c.Blank() {
		t.Error("box painted its own content area")
	}
	if c, _ := buf.Get(3, 4); !c.Blank() {
		t.Error("box painted a cell outside its outline")
	}
}

// TestRenderMarchingBoxAnimatesWithOffset verifies shifting the offset moves
// the dash pattern, which is what makes the ants march.
func TestRenderMarchingBoxAnimatesWithOffset(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	frame := func(offset int) []string {
		buf := NewCellBuffer(30, 20)
		NewRenderer().RenderMarchingBox(buf, 5, 5, 10, 8, offset)
		return buf.ToLines()
	}
	a, b := frame(0), frame(1)
	same := true
	for i := range a {
		if a[i] != b[i] {
			same = false
			break
		}
	}
	if same {
		t.Error("offset 0 and offset 1 produced identical frames; the dashes would not march")
	}
	// The full cycle returns to the first frame (period 4).
	c := frame(4)
	if c[4] != a[4] || c[9] != a[9] {
		t.Errorf("offset 4 differs from offset 0; the dash period should be %d", MarchingAntsPeriod)
	}
}

// TestRenderMarchingBoxASCII verifies the pure-ASCII glyph fallback.
func TestRenderMarchingBoxASCII(t *testing.T) {
	model.SetASCIIOnly(true)
	defer model.SetASCIIOnly(false)

	buf := NewCellBuffer(30, 20)
	NewRenderer().RenderMarchingBox(buf, 5, 5, 10, 8, 0)
	found := false
	for _, l := range buf.ToLines() {
		for _, r := range l {
			if r == '-' || r == '|' {
				found = true
			}
			if r == '─' || r == '│' {
				t.Errorf("ASCII mode drew extended glyph %q", r)
			}
		}
	}
	if !found {
		t.Error("ASCII mode drew no dashes")
	}
}

// TestRenderMarchingBoxDegenerate verifies malformed bounds draw nothing
// rather than panicking.
func TestRenderMarchingBoxDegenerate(t *testing.T) {
	buf := NewCellBuffer(10, 10)
	r := NewRenderer()
	r.RenderMarchingBox(buf, 5, 5, 4, 8, 0)  // inverted x
	r.RenderMarchingBox(buf, 5, 5, 10, 4, 0) // inverted y
	r.RenderMarchingBox(nil, 5, 5, 10, 8, 0) // nil buffer
	for x := 0; x < 10; x++ {
		for y := 0; y < 10; y++ {
			if !buf.IsBlank(x, y) {
				t.Fatalf("degenerate call painted (%d,%d)", x, y)
			}
		}
	}
}
