package render

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// renderToString draws one shape into a buffer of the given size and returns
// the plain-text result.
func renderToString(t *testing.T, w, h int, s *model.Shape, selected bool) string {
	t.Helper()
	buf := NewCellBuffer(w, h)
	NewRenderer().RenderShape(buf, s, selected)
	return buf.ToText()
}

func TestRenderShapeGoldenSingle(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	s.BorderStyle = model.BorderSingle

	want := "┌───┐\n" +
		"│   │\n" +
		"└───┘\n"
	if got := renderToString(t, 5, 3, s, false); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderShapeGoldenOffset(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 2, 1, 4, 3)
	s.BorderStyle = model.BorderSingle

	buf := NewCellBuffer(8, 5)
	NewRenderer().RenderShape(buf, s, false)

	want := []string{
		"        ",
		"  ┌──┐  ",
		"  │  │  ",
		"  └──┘  ",
		"        ",
	}
	got := buf.ToLines()
	for i := range want {
		if got[i] != strings.TrimRight(want[i], " ") {
			t.Errorf("line %d = %q, want %q", i, got[i], strings.TrimRight(want[i], " "))
		}
	}
}

func TestRenderShapeAllBorderStyles(t *testing.T) {
	cases := []struct {
		style model.BorderStyle
		want  []string
	}{
		{model.BorderSingle, []string{"┌─┐", "│ │", "└─┘"}},
		{model.BorderDouble, []string{"╔═╗", "║ ║", "╚═╝"}},
		{model.BorderRounded, []string{"╭─╮", "│ │", "╰─╯"}},
		{model.BorderASCII, []string{"+-+", "| |", "+-+"}},
		{model.BorderHeavy, []string{"┏━┓", "┃ ┃", "┗━┛"}},
	}
	for _, tc := range cases {
		s := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
		s.BorderStyle = tc.style
		got := NewCellBuffer(3, 3)
		NewRenderer().RenderShape(got, s, false)
		lines := got.ToLines()
		for i := range tc.want {
			if lines[i] != tc.want[i] {
				t.Errorf("%s line %d = %q, want %q", tc.style, i, lines[i], tc.want[i])
			}
		}
	}
}

func TestRenderShapeBorderNone(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 3, 1)
	s.BorderStyle = model.BorderNone
	s.SetContent([]string{"hi"})

	got := renderToString(t, 3, 1, s, false)
	want := "hi\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestRenderShapeFill(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	s.FillChar = '#'

	got := renderToString(t, 5, 3, s, false)
	want := "┌───┐\n│###│\n└───┘\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderShapeBackgroundFill(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	s.BGColor = "21"

	buf := NewCellBuffer(3, 3)
	NewRenderer().RenderShape(buf, s, false)
	// Every cell of the box — border included — carries the background.
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			c, ok := buf.Get(x, y)
			if !ok || c.BGColor != "21" {
				t.Errorf("cell (%d,%d) = %#v, want background 21", x, y, c)
			}
		}
	}
}

func TestRenderShapeContentKeepsBackground(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	s.BGColor = "21"
	s.SetContent([]string{"AB"})

	buf := NewCellBuffer(5, 3)
	NewRenderer().RenderShape(buf, s, false)
	c, _ := buf.Get(1, 1)
	if c.BGColor != "21" {
		t.Errorf("content cell bg = %q, want 21", c.BGColor)
	}
}

func TestRenderShapeContentLeftAligned(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 6, 3)
	s.TextAlign = model.AlignLeft // new shapes default to centered
	s.SetContent([]string{"AB"})

	got := renderToString(t, 6, 3, s, false)
	want := "┌────┐\n│AB  │\n└────┘\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderShapeContentDefaultCentered verifies new shapes centre their text
// horizontally by default (NewShape sets AlignCenter).
func TestRenderShapeContentDefaultCentered(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 6, 3)
	s.SetContent([]string{"AB"})

	got := renderToString(t, 6, 3, s, false)
	want := "┌────┐\n│ AB │\n└────┘\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestRenderShapeContentVerticalCentering verifies the content block is centred
// vertically within the shape interior.
func TestRenderShapeContentVerticalCentering(t *testing.T) {
	t.Run("single line in tall box", func(t *testing.T) {
		s := model.NewShape(model.ShapeRect, 0, 0, 10, 5)
		s.TextAlign = model.AlignLeft
		s.SetContent([]string{"text"})

		// Interior is 8x3; the one line sits on interior row (3-1)/2 = 1.
		got := renderToString(t, 10, 5, s, false)
		want := "┌────────┐\n" +
			"│        │\n" +
			"│text    │\n" +
			"│        │\n" +
			"└────────┘\n"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("two lines center as a block", func(t *testing.T) {
		s := model.NewShape(model.ShapeRect, 0, 0, 10, 6)
		s.TextAlign = model.AlignCenter
		s.SetContent([]string{"ab", "cd"})

		// Interior is 8x4; the two-line block starts at row (4-2)/2 = 1.
		got := renderToString(t, 10, 6, s, false)
		want := "┌────────┐\n" +
			"│        │\n" +
			"│   ab   │\n" +
			"│   cd   │\n" +
			"│        │\n" +
			"└────────┘\n"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("offset recomputed as lines are added", func(t *testing.T) {
		s := model.NewShape(model.ShapeRect, 0, 0, 8, 7)
		s.TextAlign = model.AlignLeft
		// Interior is 6x5: one line at row 2, two lines at row 1.
		s.SetContent([]string{"one"})
		buf := NewCellBuffer(8, 7)
		NewRenderer().RenderShape(buf, s, false)
		if c, _ := buf.Get(1, 3); c.Rune != 'o' {
			t.Errorf("one line: expected text at row 3, got %q", string(c.Rune))
		}
		if c, _ := buf.Get(1, 2); !c.Blank() {
			t.Errorf("one line: row 2 should be empty, got %q", string(c.Rune))
		}

		s.SetContent([]string{"one", "two"})
		buf = NewCellBuffer(8, 7)
		NewRenderer().RenderShape(buf, s, false)
		if c, _ := buf.Get(1, 2); c.Rune != 'o' {
			t.Errorf("two lines: expected text at row 2, got %q", string(c.Rune))
		}
		if c, _ := buf.Get(1, 3); c.Rune != 't' {
			t.Errorf("two lines: expected second line at row 3, got %q", string(c.Rune))
		}
	})
}

func TestRenderShapeContentAlignment(t *testing.T) {
	for _, tc := range []struct {
		align model.TextAlign
		want  string
	}{
		{model.AlignCenter, "┌────┐\n│ AB │\n└────┘\n"},
		{model.AlignRight, "┌────┐\n│  AB│\n└────┘\n"},
	} {
		s := model.NewShape(model.ShapeRect, 0, 0, 6, 3)
		s.TextAlign = tc.align
		s.SetContent([]string{"AB"})
		if got := renderToString(t, 6, 3, s, false); got != tc.want {
			t.Errorf("align %s: got:\n%s\nwant:\n%s", tc.align, got, tc.want)
		}
	}
}

func TestRenderShapeContentClipped(t *testing.T) {
	// Interior is 3 wide and 1 tall: overflow is truncated with "~" and the
	// second content line does not fit at all.
	s := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	s.SetContent([]string{"ABCDEFG", "second"})

	got := renderToString(t, 5, 3, s, false)
	want := "┌───┐\n│AB~│\n└───┘\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRenderShapeSelectedUsesHighlightColor(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 3, 3)

	buf := NewCellBuffer(3, 3)
	NewRenderer().RenderShape(buf, s, true)

	for _, p := range [][2]int{{0, 0}, {2, 0}, {0, 2}, {2, 2}, {1, 0}, {0, 1}} {
		c, _ := buf.Get(p[0], p[1])
		if c.FGColor != ColorSelected {
			t.Errorf("cell %v fg = %q, want %q", p, c.FGColor, ColorSelected)
		}
	}

	// Unselected shapes keep their own (empty) color.
	buf2 := NewCellBuffer(3, 3)
	NewRenderer().RenderShape(buf2, s, false)
	c, _ := buf2.Get(0, 0)
	if c.FGColor != "" {
		t.Errorf("unselected border fg = %q, want empty", c.FGColor)
	}
}

func TestRenderShapeSelectedKeepsShapeColorForContent(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	s.FGColor = "196"
	s.SetContent([]string{"AB"})

	buf := NewCellBuffer(5, 3)
	NewRenderer().RenderShape(buf, s, true)

	c, _ := buf.Get(1, 1)
	if c.FGColor != "196" {
		t.Errorf("content fg = %q, want 196", c.FGColor)
	}
	bc, _ := buf.Get(0, 0)
	if bc.FGColor != ColorSelected {
		t.Errorf("border fg = %q, want %q", bc.FGColor, ColorSelected)
	}
}

func TestRenderShapeShadow(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	s.Shadow = true

	got := renderToString(t, 5, 5, s, false)
	// The shadow is an L-shaped offset copy; the part hidden behind the box is
	// covered by the (opaque) shape body.
	want := "┌─┐\n" +
		"│ │┐\n" +
		"└─┘│\n" +
		" └─┘\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	buf := NewCellBuffer(5, 5)
	NewRenderer().RenderShape(buf, s, false)
	c, _ := buf.Get(3, 3)
	if c.FGColor != ColorShadow {
		t.Errorf("shadow cell fg = %q, want %q", c.FGColor, ColorShadow)
	}
}

// A shadow paints over whatever is already in the buffer: callers draw it
// immediately before the shape's own body, so the body still wins over the part
// of the shadow under it, but content drawn BEFORE the shape (a lower-Z shape,
// the freehand layer) loses to the shadow — that is what makes a shadow fall
// on the objects below its shape.
func TestRenderShapeShadowPaintsOverExistingContent(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	s.Shadow = true

	buf := NewCellBuffer(5, 5)
	buf.At(3, 3, 'X') // outside the box, where the shadow would land
	NewRenderer().RenderShape(buf, s, false)

	if c, _ := buf.Get(3, 3); c.Rune == 'X' {
		t.Errorf("the shadow hid under the existing cell; want it painted over:\n%s", buf.ToText())
	}
	if c, _ := buf.Get(3, 3); c.FGColor != ColorShadow {
		t.Errorf("cell (3,3) fg = %q, want the shadow color", c.FGColor)
	}
	// The shape's own body still wins over its shadow where they overlap: the
	// left edge's '│' at (0,1) casts a shadow onto (1,2), which is the box's
	// own bottom edge — the body is drawn after the shadow and must cover it.
	if c, _ := buf.Get(1, 2); c.Rune != '─' || c.FGColor == ColorShadow {
		t.Errorf("the shape's body lost to its own shadow at (1,2): %q/%q\n%s",
			string(c.Rune), c.FGColor, buf.ToText())
	}
}

func TestRenderShapeHidden(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	s.Hidden = true

	got := renderToString(t, 3, 3, s, false)
	if strings.TrimSpace(got) != "" {
		t.Fatalf("hidden shape rendered %q, want nothing", got)
	}
}

func TestRenderShapeNilSafety(t *testing.T) {
	r := NewRenderer()
	buf := NewCellBuffer(2, 2)

	r.RenderShape(buf, nil, false)
	r.RenderShape(nil, model.NewShape(model.ShapeRect, 0, 0, 2, 2), false)
	r.RenderShape(buf, model.NewShape(model.ShapeRect, 0, 0, 0, 0), false)
	r.RenderDocument(buf, nil, nil)
	r.RenderSelectionBox(buf, nil)
	r.RenderDocument(NewCellBuffer(0, 0), model.NewDocument(), []string{"x"})
}

func TestRenderShapeClippedByBuffer(t *testing.T) {
	s := model.NewShape(model.ShapeRect, -2, -2, 5, 5)
	s.BorderStyle = model.BorderSingle

	// Must not panic; only the bottom-right part is visible.
	buf := NewCellBuffer(2, 2)
	NewRenderer().RenderShape(buf, s, false)
	if len(buf.ToLines()) != 2 {
		t.Fatal("expected 2 lines")
	}
}

func TestRenderShapeDegenerateSizes(t *testing.T) {
	// 2x2 and 1x3 boxes must still draw their corners without panicking.
	for _, size := range [][2]int{{1, 3}, {3, 1}, {2, 2}} {
		s := model.NewShape(model.ShapeRect, 0, 0, size[0], size[1])
		buf := NewCellBuffer(size[0], size[1])
		NewRenderer().RenderShape(buf, s, false)
		if strings.TrimRight(buf.ToText(), "\n") == "" {
			t.Errorf("%dx%d shape rendered nothing", size[0], size[1])
		}
	}
}

func TestRenderDocumentZOrder(t *testing.T) {
	doc := model.NewDocument()

	// The lower ZIndex shape is added first but drawn first, so the higher
	// ZIndex shape wins wherever they overlap.
	low := model.NewShape(model.ShapeRect, 1, 1, 3, 3) // front, drawn last
	low.ZIndex = 5
	low.FGColor = "196"
	high := model.NewShape(model.ShapeRect, 0, 0, 3, 3) // back
	high.ZIndex = 1
	high.FGColor = "21"
	doc.AddShape(high)
	doc.AddShape(low)

	buf := NewCellBuffer(6, 6)
	NewRenderer().RenderDocument(buf, doc, nil)

	// (1,1) is inside both boxes: the top one's interior color must show.
	if c, _ := buf.Get(1, 1); c.FGColor != "196" {
		t.Errorf("overlap cell fg = %q, want 196 (top shape)", c.FGColor)
	}
	// (0,0) belongs only to the back box's border.
	if c, _ := buf.Get(0, 0); c.FGColor != "21" {
		t.Errorf("back-only cell fg = %q, want 21", c.FGColor)
	}
}

func TestRenderDocumentSelection(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 4, 0, 3, 3)
	doc.AddShape(a)
	doc.AddShape(b)

	buf := NewCellBuffer(8, 3)
	NewRenderer().RenderDocument(buf, doc, []string{b.ID})

	ca, _ := buf.Get(0, 0)
	cb, _ := buf.Get(4, 0)
	if ca.FGColor == ColorSelected {
		t.Error("shape A should not be highlighted")
	}
	if cb.FGColor != ColorSelected {
		t.Errorf("shape B fg = %q, want %q", cb.FGColor, ColorSelected)
	}
}

// TestRenderDocumentMultiSelection verifies that every ID in the selection is
// drawn with the selection highlight, not just the first: a shift-click or
// marquee multi-selection must light up all of its members.
func TestRenderDocumentMultiSelection(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 4, 0, 3, 3)
	doc.AddShape(a)
	doc.AddShape(b)

	buf := NewCellBuffer(8, 3)
	NewRenderer().RenderDocument(buf, doc, []string{a.ID, b.ID})

	ca, _ := buf.Get(0, 0)
	cb, _ := buf.Get(4, 0)
	if ca.FGColor != ColorSelected {
		t.Errorf("shape A fg = %q, want %q (every selected shape is highlighted)", ca.FGColor, ColorSelected)
	}
	if cb.FGColor != ColorSelected {
		t.Errorf("shape B fg = %q, want %q", cb.FGColor, ColorSelected)
	}
}

func TestRenderSelectionBox(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 1, 1, 3, 3)
	buf := NewCellBuffer(5, 5)
	NewRenderer().RenderSelectionBox(buf, s)

	for _, p := range [][2]int{{0, 0}, {4, 0}, {0, 4}, {4, 4}} {
		c, _ := buf.Get(p[0], p[1])
		if c.FGColor != ColorSelectionHandle {
			t.Errorf("cell %v = %#v, want a selection handle", p, c)
		}
	}
}

func TestRenderShapeStyledOutputContainsColor(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	buf := NewCellBuffer(3, 3)
	NewRenderer().RenderShape(buf, s, true)

	out := buf.Render()
	if !strings.Contains(out, "\x1b[38;5;"+ColorSelected+"m") {
		t.Errorf("selection color missing from %q", out)
	}
}
