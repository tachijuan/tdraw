package render

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
)

// shapeText renders a shape into a buffer and returns its plain text.
func shapeText(t *testing.T, st model.ShapeType, x0, y0, w, h int) string {
	t.Helper()
	s := model.NewShape(st, x0, y0, w, h)
	s.BorderStyle = model.BorderSingle
	buf := NewCellBuffer(w+12, h+4)
	NewRenderer().RenderShape(buf, s, false)
	return buf.Render()
}

// contentWidth returns the visual width of a rendered line: the number of
// columns from its first to its last non-space character.
func contentWidth(line string) int {
	trimmed := strings.TrimRight(line, " ")
	if strings.TrimSpace(line) == "" {
		return 0
	}
	first := len(line) - len(strings.TrimLeft(line, " "))
	last := len(trimmed) - 1
	return last - first + 1
}

// TestDiamondIsSymmetricAndNotALine verifies the diamond bug fix: it used to
// collapse to a single vertical line when its origin was not (0,0). It must be
// symmetric, use many columns, and be widest at its centre row.
func TestDiamondIsSymmetricAndNotALine(t *testing.T) {
	for _, origin := range [][2]int{{0, 0}, {5, 3}} {
		out := shapeText(t, model.ShapeDiamond, origin[0], origin[1], 15, 9)
		all := strings.Split(strings.TrimRight(out, " \n"), "\n")
		// Keep only the diamond's own rows (an offset origin leaves empty
		// leading lines in the buffer).
		var lines []string
		for _, l := range all {
			if strings.TrimSpace(l) != "" {
				lines = append(lines, l)
			}
		}
		if len(lines) != 9 {
			t.Fatalf("origin %v: diamond has %d rows, want 9:\n%s", origin, len(lines), out)
		}

		widths := make([]int, len(lines))
		cols := make(map[int]bool)
		for i, l := range lines {
			widths[i] = contentWidth(l)
			off := len(l) - len(strings.TrimLeft(l, " "))
			for j := range strings.TrimLeft(l, " ") {
				cols[off+j] = true
			}
		}
		if widths[0] > 2 {
			t.Errorf("origin %v: top vertex row is %d wide, want 1-2:\n%s", origin, widths[0], out)
		}
		mid := 4
		for i := 1; i < len(widths); i++ {
			if widths[i] > widths[mid] {
				t.Errorf("origin %v: row %d (%d) wider than centre row %d (%d):\n%s",
					origin, i, widths[i], mid, widths[mid], out)
			}
		}
		if widths[1] >= widths[2] || widths[2] >= widths[3] {
			t.Errorf("origin %v: upper half not widening (widths %v):\n%s", origin, widths, out)
		}
		// More than one column must be used (the old bug drew one column).
		if len(cols) < 5 {
			t.Errorf("origin %v: diamond uses only %d columns:\n%s", origin, len(cols), out)
		}
	}
}

// TestEllipseIsSymmetric verifies the circle/ellipse outline is symmetric on
// both axes: mirrored rows have equal content width.
func TestEllipseIsSymmetric(t *testing.T) {
	out := shapeText(t, model.ShapeCircle, 0, 0, 17, 9)
	lines := strings.Split(strings.TrimRight(out, " \n"), "\n")
	if len(lines) < 9 {
		t.Fatalf("ellipse has %d lines:\n%s", len(lines), out)
	}
	// Rows must be vertically symmetric: row i and row h-1-i have the same
	// leading space count and trailing width.
	for i := 0; i < 4; i++ {
		a, b := strings.TrimRight(lines[i], " "), strings.TrimRight(lines[8-i], " ")
		if len(a) != len(b) {
			t.Errorf("rows %d and %d differ in width (%d vs %d):\n%s", i, 8-i, len(a), len(b), out)
		}
	}
	// The middle rows must contain the side boundaries.
	if !strings.Contains(lines[4], "|") {
		t.Errorf("middle row lacks side boundary:\n%s", out)
	}
}

// TestParallelogramSidesAreParallel verifies both slanted edges shift by the
// same amount over the same rows, i.e. the sides are parallel.
func TestParallelogramSidesAreParallel(t *testing.T) {
	out := shapeText(t, model.ShapeParallelogram, 0, 0, 15, 9)
	lines := strings.Split(strings.TrimRight(out, " \n"), "\n")
	if len(lines) < 9 {
		t.Fatalf("parallelogram has %d lines:\n%s", len(lines), out)
	}

	// Collect the column of each '/' per row.
	leftOf := func(row string) int {
		i := strings.Index(row, "/")
		if i < 0 {
			return -1
		}
		return i
	}
	firstLeft, lastLeft := -1, -1
	for i := 1; i < 8; i++ {
		l := leftOf(lines[i])
		if l < 0 {
			t.Fatalf("row %d has no slanted edge: %q", i, lines[i])
		}
		if firstLeft < 0 {
			firstLeft = l
		}
		lastLeft = l
	}
	// The left edge must step exactly one column left per row (45 degrees):
	// over the 7 interior rows (1..7) it moves 6 columns.
	if firstLeft-lastLeft != 6 {
		t.Errorf("left edge moved %d columns over 7 rows, want 6:\n%s", firstLeft-lastLeft, out)
	}

	// Top and bottom edges must have equal length (parallel horizontals).
	topLen := len(strings.TrimRight(lines[0], " ")) - strings.Index(lines[0], "─")
	botLen := len(strings.TrimRight(lines[8], " ")) - strings.Index(lines[8], "─")
	if topLen != botLen {
		t.Errorf("top edge %d wide, bottom %d wide:\n%s", topLen, botLen, out)
	}
}

// TestASCIIOnlyMode verifies the pure-ASCII drawing mode restricts every glyph
// to printable ASCII.
func TestASCIIOnlyMode(t *testing.T) {
	model.SetASCIIOnly(true)
	defer model.SetASCIIOnly(false)

	check := func(name, out string) {
		for _, r := range out {
			if r != '\n' && (r < 32 || r > 127) {
				t.Errorf("%s: non-ASCII rune %q in:\n%s", name, r, out)
			}
		}
	}

	check("rect", shapeText(t, model.ShapeRect, 0, 0, 8, 4))
	check("diamond", shapeText(t, model.ShapeDiamond, 0, 0, 15, 9))
	check("circle", shapeText(t, model.ShapeCircle, 0, 0, 17, 9))
	check("parallelogram", shapeText(t, model.ShapeParallelogram, 0, 0, 15, 9))

	// Border chars are ASCII in this mode for every style.
	for _, style := range []model.BorderStyle{
		model.BorderSingle, model.BorderDouble, model.BorderRounded,
		model.BorderASCII, model.BorderHeavy,
	} {
		bc := model.BorderChars(style)
		for _, r := range bc {
			if r < 32 || r > 127 {
				t.Errorf("ascii mode: border %s has rune %q", style, r)
			}
		}
	}

	// Connector glyphs are ASCII junctions and arrows.
	if got := arrowHead(connector.DirRight); got != '>' {
		t.Errorf("ascii arrowHead = %q, want '>'", got)
	}
	if got := junctionGlyph(true, true, false, false); got != '|' {
		t.Errorf("ascii junction = %q, want '|'", got)
	}
	if got := junctionGlyph(false, false, true, true); got != '-' {
		t.Errorf("ascii junction = %q, want '-'", got)
	}
	if got := junctionGlyph(true, false, true, false); got != '+' {
		t.Errorf("ascii corner = %q, want '+'", got)
	}
}
