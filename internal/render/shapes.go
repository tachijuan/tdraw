package render

import (
	"math"

	"github.com/juan/tdraw/internal/model"
)

// renderAdvancedShape draws the non-rectangular outlines inside the shape's
// bounding box: diamond, circle, ellipse, parallelogram, and the mermaid
// subroutine, cylinder, hexagon and trapezoid.
//
// It reports whether the shape has a dedicated outline. A false result means the
// caller should fall back to the plain rectangular border, which is also what a
// shape too small to show its geometry gets: a one-row hexagon, for example, is
// just a box.
func (r *Renderer) renderAdvancedShape(buf *CellBuffer, shape *model.Shape, fg string) bool {
	if shape.BorderStyle == model.BorderNone {
		return false
	}

	x0, y0, w, h := shape.Bounds()
	if w <= 0 || h <= 0 {
		return false
	}
	bc := model.BorderChars(shape.BorderStyle)
	horiz := bc[4]

	put := func(x, y int, rn rune) {
		buf.Set(x, y, Cell{Rune: rn, FGColor: fg, BGColor: shape.BGColor})
	}
	// insetAt maps a row of the shape to how far its left edge is inset, the
	// geometry the slanted mermaid shapes are drawn from.
	insetAt := shape.RowLeftInset

	switch shape.Type {
	case model.ShapeDiamond:
		renderDiamondOutline(x0, y0, w, h, horiz, put)
		return true
	case model.ShapeCircle, model.ShapeEllipse:
		renderEllipseOutline(x0, y0, w, h, put)
		return true
	case model.ShapeParallelogram:
		renderParallelogramOutline(x0, y0, w, h, horiz, put)
		return true
	case model.ShapeSubroutine:
		if w < 6 || h < 3 {
			return false
		}
		renderSubroutineOutline(x0, y0, w, h, bc, put)
		return true
	case model.ShapeCylinder:
		if w < 4 || h < 2 {
			return false
		}
		renderCylinderOutline(x0, y0, w, h, bc, put)
		return true
	case model.ShapeHexagon:
		if w < 4 || h < 3 {
			return false
		}
		renderHexagonOutline(x0, y0, w, h, bc, insetAt, put)
		return true
	case model.ShapeTrapezoid:
		if w < 4 || h < 3 {
			return false
		}
		renderTrapezoidOutline(x0, y0, w, h, bc, insetAt, put)
		return true
	}
	return false
}

// asciiGlyph picks between a box-drawing and a pure-ASCII glyph so the junctions
// of the mermaid shapes follow the same rule as the border styles: in ASCII-only
// mode (the "m" toggle) every glyph must stay inside 32-127.
func asciiGlyph(extended, plain rune) rune {
	if model.ASCIIOnly() {
		return plain
	}
	return extended
}

// renderRectOutline draws a plain box border, the fallback for advanced shapes
// that are too small to show their geometry.
func renderRectOutline(x0, y0, w, h int, bc [6]rune, put func(int, int, rune)) {
	tl, tr, bl, br, horiz, vert := bc[0], bc[1], bc[2], bc[3], bc[4], bc[5]
	put(x0, y0, tl)
	put(x0+w-1, y0, tr)
	if h >= 2 {
		put(x0, y0+h-1, bl)
		put(x0+w-1, y0+h-1, br)
	}
	for x := x0 + 1; x < x0+w-1; x++ {
		put(x, y0, horiz)
		if h >= 2 {
			put(x, y0+h-1, horiz)
		}
	}
	for y := y0 + 1; y < y0+h-1; y++ {
		put(x0, y, vert)
		put(x0+w-1, y, vert)
	}
}

// renderSubroutineOutline draws a box with a pair of vertical bars one cell
// inside each side, the ASCII spelling of Mermaid's [[subroutine]] node:
//
//	┌──┬──────┬──┐
//	│  ║ text ║  │
//	└──┴──────┴──┘
func renderSubroutineOutline(x0, y0, w, h int, bc [6]rune, put func(int, int, rune)) {
	renderRectOutline(x0, y0, w, h, bc, put)

	bar := asciiGlyph('║', '|')
	topJoin := asciiGlyph('┬', '+')
	botJoin := asciiGlyph('┴', '+')
	l, r := x0+1, x0+w-2

	// The bars are joined to the top and bottom edges so they read as one
	// bracket on each side rather than as floating marks.
	put(l, y0, topJoin)
	put(r, y0, topJoin)
	put(l, y0+h-1, botJoin)
	put(r, y0+h-1, botJoin)
	for y := y0 + 1; y < y0+h-1; y++ {
		put(l, y, bar)
		put(r, y, bar)
	}
}

// renderCylinderOutline draws a database: a straight-sided cylinder with a
// rounded cap on the top and the bottom row.
//
//	╭──────────╮
//	┌┴────────┴┐
//	│          │
//	└┬────────┬┘
//	╰──────────╯
func renderCylinderOutline(x0, y0, w, h int, bc [6]rune, put func(int, int, rune)) {
	// The caps are always rounded: that is what makes the shape read as a
	// cylinder, and it is what the shape's border style decides the straight
	// sides from.
	cap := model.BorderChars(model.BorderRounded)
	l, r := x0+1, x0+w-2 // the columns the caps end on

	capRow := func(y int, left, right rune) {
		put(l, y, left)
		put(r, y, right)
		for x := l + 1; x < r; x++ {
			put(x, y, cap[4])
		}
	}

	capRow(y0, cap[0], cap[1])
	if h == 2 {
		capRow(y0+1, cap[2], cap[3])
		return
	}
	if h == 3 {
		put(l, y0+1, cap[5])
		put(r, y0+1, cap[5])
		capRow(y0+2, cap[2], cap[3])
		return
	}

	// The body is a box whose top and bottom edges are joined to the caps.
	topJoin := asciiGlyph('┴', '+')
	botJoin := asciiGlyph('┬', '+')
	renderRectEdge(x0, y0+1, w, bc[0], bc[1], bc[4], topJoin, l, r, put)
	renderRectEdge(x0, y0+h-2, w, bc[2], bc[3], bc[4], botJoin, l, r, put)
	for y := y0 + 2; y < y0+h-2; y++ {
		put(x0, y, bc[5])
		put(x0+w-1, y, bc[5])
	}
	capRow(y0+h-1, cap[2], cap[3])
}

// renderRectEdge draws one horizontal edge of a box from x to x+w-1, with the
// join character at capL and capR — the two columns where a cap meets it, or
// non-positive values to draw a plain edge.
func renderRectEdge(x, y, w int, left, right, horiz, join rune, capL, capR int, put func(int, int, rune)) {
	put(x, y, left)
	put(x+w-1, y, right)
	for cx := x + 1; cx < x+w-1; cx++ {
		put(cx, y, horiz)
	}
	for _, c := range [2]int{capL, capR} {
		if c > x && c < x+w-1 {
			put(c, y, join)
		}
	}
}

// renderHexagonOutline draws a hexagon with pointed left and right ends: the
// top and bottom edges are inset, and the sides slant outwards towards the middle
// rows, which are the widest.
//
//	╭────────╮
//	╱        ╲
//	╲        ╱
//	╰────────╯
func renderHexagonOutline(x0, y0, w, h int, bc [6]rune, insetAt func(int) int, put func(int, int, rune)) {
	// Top and bottom edges span the narrow rows.
	renderInsetEdge(x0, y0, w, bc[0], bc[1], bc[4], insetAt(0), put)
	renderInsetEdge(x0, y0+h-1, w, bc[2], bc[3], bc[4], insetAt(h-1), put)

	for row := 1; row < h-1; row++ {
		inset := insetAt(row)
		// The upper half's left edge runs down and out ('/'), the lower half's
		// down and in ('\'), mirroring renderDiamondOutline.
		lChar, rChar := '/', '\\'
		if 2*row > h-1 {
			lChar, rChar = '\\', '/'
		}
		put(x0+inset, y0+row, lChar)
		put(x0+w-1-inset, y0+row, rChar)
	}
}

// renderTrapezoidOutline draws a trapezoid: a narrow top edge, sides that slant
// outwards going down, and a full-width bottom edge.
//
//	╭──────╮
//	╱      ╲
//	╰──────────╯
func renderTrapezoidOutline(x0, y0, w, h int, bc [6]rune, insetAt func(int) int, put func(int, int, rune)) {
	renderInsetEdge(x0, y0, w, bc[0], bc[1], bc[4], insetAt(0), put)
	renderRectEdge(x0, y0+h-1, w, bc[2], bc[3], bc[4], 0, 0, 0, put)

	for row := 1; row < h-1; row++ {
		inset := insetAt(row)
		put(x0+inset, y0+row, '/')
		put(x0+w-1-inset, y0+row, '\\')
	}
}

// renderInsetEdge draws a horizontal edge inset from the bounding box on both
// sides by inset cells, with left/right as its corner characters and horiz as
// the edge itself.
func renderInsetEdge(x0, y int, w int, left, right, horiz rune, inset int, put func(int, int, rune)) {
	l, r := x0+inset, x0+w-1-inset
	if r < l {
		return
	}
	put(l, y, left)
	put(r, y, right)
	for x := l + 1; x < r; x++ {
		put(x, y, horiz)
	}
}

// renderDiamondOutline draws a symmetric, hollow diamond: the widest row is
// the vertical centre, the top and bottom rows are single vertices. Edges use
// '/' and '\' so all four sides read as diagonals; the interior is left empty
// so the shape is an outline, not a solid block.
func renderDiamondOutline(x0, y0, w, h int, horiz rune, put func(int, int, rune)) {
	cx := x0 + (w-1)/2
	maxHalf := (w - 1) / 2

	for row := 0; row < h; row++ {
		// d = distance of this row from the centre row, 0..h-1.
		d := 2*row - (h - 1)
		if d < 0 {
			d = -d
		}
		// half shrinks linearly from maxHalf at the centre to 0 at the tips.
		// The + (h-1)/2 term rounds to nearest.
		half := (maxHalf*(h-1-d) + (h-1)/2) / (h - 1)
		if h == 1 {
			half = maxHalf
		}
		y := y0 + row

		// Upper half slopes out as '/' ... '\'; lower half mirrors.
		lChar, rChar := '/', '\\'
		if 2*row > h-1 {
			lChar, rChar = '\\', '/'
		}

		if half <= 0 {
			// Vertex row: a single character continuing the edge slope.
			put(cx, y, lChar)
			continue
		}

		put(cx-half, y, lChar)
		put(cx+half, y, rChar)
	}
	_ = horiz // kept for signature symmetry; the diamond is hollow
}

// renderEllipseOutline draws a smooth, symmetric ellipse inscribed in the
// bounding box. Each row's half-width comes from the ellipse equation; the
// boundary character follows how the boundary moves relative to the row above
// ('/' widening, '\' narrowing, '|' at the sides), and the top and bottom tips
// get short horizontal caps. The result reads as:
//
//	  _____
//	 /     \
//	|       |
//	 \_____/
func renderEllipseOutline(x0, y0, w, h int, put func(int, int, rune)) {
	cx := x0 + (w-1)/2
	halfW := float64(w-1) / 2

	halfAt := func(row int) int {
		ny := (2*float64(row) - float64(h-1)) / math.Max(1, float64(h-1))
		v := 1 - ny*ny
		if v < 0 {
			v = 0
		}
		return int(math.Round(halfW * math.Sqrt(v)))
	}

	capW := w / 5
	if capW < 1 {
		capW = 1
	}

	prevHalf := -1
	for row := 0; row < h; row++ {
		half := halfAt(row)
		y := y0 + row

		if half <= 0 {
			// Tip row: a short horizontal cap.
			for x := cx - capW/2; x <= cx+capW/2; x++ {
				put(x, y, '-')
			}
			prevHalf = -1
			continue
		}

		lChar, rChar := '|', '|'
		switch {
		case prevHalf < 0 || half > prevHalf:
			// Widening downward (upper half): left boundary runs down-left.
			lChar, rChar = '/', '\\'
		case half < prevHalf:
			// Narrowing downward (lower half): mirrored.
			lChar, rChar = '\\', '/'
		}
		put(cx-half, y, lChar)
		put(cx+half, y, rChar)
		prevHalf = half
	}
}

// renderParallelogramOutline draws a parallelogram with strictly parallel
// sides: horizontal top and bottom edges offset by `skew`, and two slanted
// edges that both shift right by the same amount over the same number of rows,
// so they are parallel by construction. The top edge sits `skew` cells to the
// right of the bottom edge.
func renderParallelogramOutline(x0, y0, w, h int, horiz rune, put func(int, int, rune)) {
	skew := h - 1 // 45-degree slant; zero for a single-row box
	if skew < 0 {
		skew = 0
	}

	// Top edge is shifted right by skew; bottom edge is not.
	for x := 0; x < w; x++ {
		put(x0+x+skew, y0, horiz)
		put(x0+x, y0+h-1, horiz)
	}

	if h <= 2 {
		return
	}

	// Slanted sides connect the bottom corners to the top corners. At row r
	// (0 = top) the edges sit skew*(h-1-r)/(h-1) cells right of x0, so the top
	// row is at +skew and the bottom row at +0: the same slope on both sides.
	for row := 1; row < h-1; row++ {
		shift := (skew*(h-1-row) + (h-1)/2) / (h - 1) // rounded, 0..skew
		y := y0 + row
		put(x0+shift, y, '/')
		put(x0+w-1+shift, y, '/')
	}
}
