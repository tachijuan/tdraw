package render

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// The mermaid shapes are drawn with ASCII-art borders like the diamond and the
// circle. These tests check each outline is actually drawn, is symmetric where
// it should be, and stays inside pure ASCII when the ASCII mode is on.

// mermaidShapeText renders one shape and returns its rows, trailing spaces and
// empty trailing lines removed.
func mermaidShapeText(t *testing.T, st model.ShapeType, w, h int) []string {
	t.Helper()
	s := model.NewShape(st, 0, 0, w, h)
	s.BorderStyle = model.BorderSingle
	buf := NewCellBuffer(w, h)
	NewRenderer().RenderShape(buf, s, false)
	lines := strings.Split(strings.TrimRight(buf.ToText(), " \n"), "\n")
	return lines
}

func TestSubroutineHasDoubleBars(t *testing.T) {
	lines := mermaidShapeText(t, model.ShapeSubroutine, 14, 5)
	if len(lines) != 5 {
		t.Fatalf("got %d rows, want 5:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	bar := rune('║')
	if model.ASCIIOnly() {
		bar = '|'
	}
	for row, line := range lines {
		// Interior rows (1-3) should have bars; edge rows (0, 4) should not.
		expectBar := row > 0 && row < len(lines)-1
		for _, col := range []int{1, 12} {
			got := []rune(line)
			has := col < len(got) && got[col] == bar
			if expectBar && !has {
				t.Errorf("row %d: no double bar at column %d:\n%s", row, col, strings.Join(lines, "\n"))
			}
			if !expectBar && has {
				t.Errorf("row %d: a bar sits on the box edge:\n%s", row, strings.Join(lines, "\n"))
			}
		}
	}
	// The box outline itself is intact.
	if !strings.HasPrefix(lines[0], "┌") || !strings.HasSuffix(lines[0], "┐") {
		t.Errorf("top edge is not a box edge: %q", lines[0])
	}
	if !strings.HasPrefix(lines[4], "└") || !strings.HasSuffix(lines[4], "┘") {
		t.Errorf("bottom edge is not a box edge: %q", lines[4])
	}
}

func TestCylinderHasCapsAndStraightSides(t *testing.T) {
	lines := mermaidShapeText(t, model.ShapeCylinder, 14, 7)
	if len(lines) != 7 {
		t.Fatalf("got %d rows, want 7:\n%s", len(lines), strings.Join(lines, "\n"))
	}

	// Helper to find rune position in a string
	runeIndex := func(s, char string) int {
		for i, r := range []rune(s) {
			if string(r) == char {
				return i
			}
		}
		return -1
	}
	runeLastIndex := func(s, char string) int {
		runes := []rune(s)
		for i := len(runes) - 1; i >= 0; i-- {
			if string(runes[i]) == char {
				return i
			}
		}
		return -1
	}

	// The cylinder is one shape: a rounded cap, a rim band (the front arc of
	// the drum's top ellipse — what makes it read as a cylinder rather than a
	// rounded box), straight sides, and a rounded cap. The caps span the full
	// width so their ends sit directly on the side columns.
	if first := runeIndex(lines[0], "╭"); first != 0 {
		t.Errorf("top cap does not start at column 0 (col %d):\n%s", first, strings.Join(lines, "\n"))
	}
	if last := runeLastIndex(lines[0], "╮"); last != 13 {
		t.Errorf("top cap does not end at column 13 (col %d):\n%s", last, strings.Join(lines, "\n"))
	}
	// Row 1 is the rim band: tees at both ends meeting the side columns.
	if runeIndex(lines[1], "├") != 0 || runeLastIndex(lines[1], "┤") != 13 {
		t.Errorf("row 1 is not the rim band: %q", lines[1])
	}
	// The remaining middle rows are the straight sides of the cylinder.
	for row := 2; row <= 5; row++ {
		if runeIndex(lines[row], "│") != 0 || runeLastIndex(lines[row], "│") != 13 {
			t.Errorf("row %d is not a straight side: %q", row, lines[row])
		}
	}
	// The bottom cap mirrors the top one.
	if runeIndex(lines[6], "╰") != 0 || runeLastIndex(lines[6], "╯") != 13 {
		t.Errorf("bottom cap is not the mirror of the top:\n%s", strings.Join(lines, "\n"))
	}
}

func TestCylinderDegenerateHeightsDoNotPanic(t *testing.T) {
	for _, size := range [][2]int{{8, 2}, {8, 3}, {4, 4}, {16, 5}} {
		lines := mermaidShapeText(t, model.ShapeCylinder, size[0], size[1])
		if len(lines) != size[1] {
			t.Errorf("%dx%d: got %d rows:\n%s", size[0], size[1], len(lines), strings.Join(lines, "\n"))
		}
		for _, l := range lines {
			if strings.TrimSpace(l) == "" {
				t.Errorf("%dx%d: empty row in:\n%s", size[0], size[1], strings.Join(lines, "\n"))
			}
		}
	}
}

// TestHexagonIsWidestInItsMiddle checks the hexagon's silhouette: the top and
// bottom rows are inset and the middle rows reach the full width.
func TestHexagonIsWidestInItsMiddle(t *testing.T) {
	const w, h = 16, 7
	lines := mermaidShapeText(t, model.ShapeHexagon, w, h)
	if len(lines) != h {
		t.Fatalf("got %d rows, want %d:\n%s", len(lines), h, strings.Join(lines, "\n"))
	}

	// Helper to find rune position in a string
	runeIndexAny := func(s, chars string) int {
		for i, r := range []rune(s) {
			if strings.ContainsRune(chars, r) {
				return i
			}
		}
		return -1
	}
	runeLastIndexAny := func(s, chars string) int {
		runes := []rune(s)
		for i := len(runes) - 1; i >= 0; i-- {
			if strings.ContainsRune(chars, runes[i]) {
				return i
			}
		}
		return -1
	}

	width := func(row string) int {
		first := runeIndexAny(row, "╔╗╚╝╱╲│─/\\")
		last := runeLastIndexAny(row, "╔╗╚╝╱╲│─/\\")
		if first < 0 {
			return 0
		}
		return last - first + 1
	}

	mid := width(lines[h/2])
	if mid != w {
		t.Errorf("middle row is %d wide, want the full %d:\n%s", mid, w, strings.Join(lines, "\n"))
	}
	for _, row := range []int{0, h - 1} {
		if got := width(lines[row]); got >= mid {
			t.Errorf("row %d is %d wide, want narrower than the middle row:\n%s",
				row, got, strings.Join(lines, "\n"))
		}
	}
}

// TestTrapezoidIsNarrowerAtTheTop checks the trapezoid's silhouette: a narrow
// top edge, slanted sides and a full-width bottom edge.
func TestTrapezoidIsNarrowerAtTheTop(t *testing.T) {
	const w, h = 16, 7
	lines := mermaidShapeText(t, model.ShapeTrapezoid, w, h)
	if len(lines) != h {
		t.Fatalf("got %d rows, want %d:\n%s", len(lines), h, strings.Join(lines, "\n"))
	}

	// Helper to find rune position in a string
	runeIndexAny := func(s, chars string) int {
		for i, r := range []rune(s) {
			if strings.ContainsRune(chars, r) {
				return i
			}
		}
		return -1
	}
	runeLastIndexAny := func(s, chars string) int {
		runes := []rune(s)
		for i := len(runes) - 1; i >= 0; i-- {
			if strings.ContainsRune(chars, runes[i]) {
				return i
			}
		}
		return -1
	}

	width := func(row string) int {
		first := runeIndexAny(row, "╔╗╚╝┌┐└┘╱╲│─/\\")
		last := runeLastIndexAny(row, "┌┐└┘╱╲─/\\")
		if first < 0 || last < 0 {
			return 0
		}
		return last - first + 1
	}

	if width(lines[h-1]) != w {
		t.Errorf("bottom row is %d wide, want the full %d:\n%s", width(lines[h-1]), w, strings.Join(lines, "\n"))
	}
	if width(lines[0]) >= width(lines[h-1]) {
		t.Errorf("top row (%d) is not narrower than the bottom (%d):\n%s",
			width(lines[0]), width(lines[h-1]), strings.Join(lines, "\n"))
	}
	// Every interior row has a slanted edge.
	for row := 1; row < h-1; row++ {
		if !strings.Contains(lines[row], "/") && !strings.Contains(lines[row], "╱") {
			t.Errorf("row %d has no left slanted side: %q", row, lines[row])
		}
		if !strings.Contains(lines[row], "\\") && !strings.Contains(lines[row], "╲") {
			t.Errorf("row %d has no right slanted side: %q", row, lines[row])
		}
	}
}

// TestMermaidShapesFitInsideTheirBoundingBox verifies no shape paints outside
// the box it was given: the renderer clips to the buffer, so a shape drawn wider
// than itself would show up as a clipped or missing corner.
func TestMermaidShapesFitInsideTheirBoundingBox(t *testing.T) {
	for _, typ := range []model.ShapeType{
		model.ShapeSubroutine, model.ShapeCylinder, model.ShapeHexagon, model.ShapeTrapezoid,
	} {
		const w, h = 18, 7
		s := model.NewShape(typ, 2, 1, w, h)
		s.BorderStyle = model.BorderSingle
		s.SetContent([]string{"db", "data"})
		// The buffer is one cell wider and taller than the shape on every side,
		// so anything outside the shape's box is visible.
		buf := NewCellBuffer(w+2, h+2)
		NewRenderer().RenderShape(buf, s, false)
		lines := buf.ToLines()
		for y, line := range lines {
			for x, r := range []rune(line) {
				if r == ' ' {
					continue
				}
				inX := x >= 2 && x < 2+w
				inY := y >= 1 && y < 1+h
				if !inX || !inY {
					t.Errorf("%v painted (%d,%d) = %q outside its box:\n%s", typ, x, y, r, strings.Join(lines, "\n"))
				}
			}
		}
		// The shape's own content is drawn.
		joined := strings.Join(lines, "\n")
		if !strings.Contains(joined, "db") {
			t.Errorf("%v content missing:\n%s", typ, joined)
		}
	}
}

// TestMermaidShapesAtOffsets renders the new shapes away from the origin: their
// geometry is derived from the shape's own bounds, so an offset must not shift
// the outline out of place.
func TestMermaidShapesAtOffsets(t *testing.T) {
	for _, typ := range []model.ShapeType{
		model.ShapeSubroutine, model.ShapeCylinder, model.ShapeHexagon, model.ShapeTrapezoid,
	} {
		for _, origin := range [][2]int{{0, 0}, {7, 4}} {
			const w, h = 16, 6
			s := model.NewShape(typ, origin[0], origin[1], w, h)
			s.BorderStyle = model.BorderSingle
			buf := NewCellBuffer(w+origin[0]+2, h+origin[1]+2)
			NewRenderer().RenderShape(buf, s, false)
			lines := buf.ToLines()
			if len(lines) != h+origin[1]+2 {
				t.Fatalf("%v at %v: %d rows, want %d", typ, origin, len(lines), h+origin[1]+2)
			}
			// The shape's box is fully drawn: its last row has content.
			last := lines[origin[1]+h-1]
			if strings.TrimSpace(last) == "" {
				t.Errorf("%v at %v: empty bottom row:\n%s", typ, origin, strings.Join(lines, "\n"))
			}
		}
	}
}

// TestMermaidShapesInASCIIMode checks the ASCII toggle keeps every glyph of the
// new shapes inside printable ASCII, like the rest of the drawing does.
func TestMermaidShapesInASCIIMode(t *testing.T) {
	model.SetASCIIOnly(true)
	defer model.SetASCIIOnly(false)

	for _, style := range []model.BorderStyle{
		model.BorderSingle, model.BorderDouble, model.BorderRounded,
		model.BorderASCII, model.BorderHeavy,
	} {
		for _, typ := range []model.ShapeType{
			model.ShapeSubroutine, model.ShapeCylinder, model.ShapeHexagon, model.ShapeTrapezoid,
		} {
			s := model.NewShape(typ, 0, 0, 16, 7)
			s.BorderStyle = style
			buf := NewCellBuffer(16, 7)
			NewRenderer().RenderShape(buf, s, false)
			out := buf.ToText()
			for _, r := range out {
				if r != '\n' && (r < 32 || r > 127) {
					t.Errorf("%v/%s: non-ASCII rune %q in:\n%s", typ, style, r, out)
				}
			}
			if strings.TrimSpace(out) == "" {
				t.Errorf("%v/%s drew nothing", typ, style)
			}
		}
	}
}

// TestMermaidShapesWithFill checks a filled shape paints its interior without
// spilling into the corners its outline leaves empty.
func TestMermaidShapesWithFill(t *testing.T) {
	hex := model.NewShape(model.ShapeHexagon, 0, 0, 16, 7)
	hex.FillChar = '#'
	hex.BorderStyle = model.BorderSingle

	// Render the configured shape directly (mermaidShapeText creates a new one).
	buf := NewCellBuffer(16, 7)
	NewRenderer().RenderShape(buf, hex, false)
	lines := strings.Split(strings.TrimRight(buf.ToText(), " \n"), "\n")

	if strings.Contains(lines[0], "#") {
		t.Errorf("hexagon's narrow top row was filled:\n%s", strings.Join(lines, "\n"))
	}
	if !strings.Contains(strings.Join(lines, "\n"), "#") {
		t.Errorf("hexagon interior was not filled:\n%s", strings.Join(lines, "\n"))
	}
}

// TestMermaidShapesTooSmallFallBackToABox verifies a shape that is too small to
// show its geometry degrades to a plain box instead of drawing nothing.
func TestMermaidShapesTooSmallFallBackToABox(t *testing.T) {
	cases := []struct {
		typ     model.ShapeType
		size    [2]int
		corners []string
	}{
		{model.ShapeSubroutine, [2]int{4, 3}, []string{"┌", "┐", "└", "┘"}},
		{model.ShapeHexagon, [2]int{3, 2}, []string{"┌", "┐", "└", "┘"}},
		{model.ShapeTrapezoid, [2]int{3, 2}, []string{"┌", "┐", "└", "┘"}},
	}
	for _, tc := range cases {
		lines := mermaidShapeText(t, tc.typ, tc.size[0], tc.size[1])
		joined := strings.Join(lines, "\n")
		for _, c := range tc.corners {
			if !strings.Contains(joined, c) {
				t.Errorf("%v at %v: no %q in the fallback box:\n%s", tc.typ, tc.size, c, joined)
			}
		}
	}
}

// TestMermaidShapeContentIsCentredInsideTheOutline checks text stays inside the
// drawn outline of a slanted shape: it is aligned to the shape's narrowed text
// area rather than to its full interior.
func TestMermaidShapeContentIsCentredInsideTheOutline(t *testing.T) {
	const w, h = 20, 7
	s := model.NewShape(model.ShapeTrapezoid, 0, 0, w, h)
	s.BorderStyle = model.BorderSingle
	s.SetContent([]string{"wide"})
	buf := NewCellBuffer(w, h)
	NewRenderer().RenderShape(buf, s, false)
	lines := buf.ToLines()

	for row, line := range lines {
		text := strings.Index(line, "wide")
		if text < 0 {
			continue
		}
		// The text must not start left of the outline on its row.
		inset := s.RowLeftInset(row)
		if row == 0 || row == h-1 {
			continue // the edges themselves are drawn, not text rows
		}
		if text < inset {
			t.Errorf("row %d: text starts at column %d, inside the edge at %d:\n%s",
				row, text, inset, strings.Join(lines, "\n"))
		}
	}
}
