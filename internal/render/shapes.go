package render

import (
	"math"

	"github.com/juan/tdraw/internal/model"
)

// renderAdvancedShape draws diamond, circle, ellipse, and parallelogram
// outlines inside the shape's bounding box.
func (r *Renderer) renderAdvancedShape(buf *CellBuffer, shape *model.Shape, fg string) {
	if shape.BorderStyle == model.BorderNone {
		return
	}

	x0, y0, w, h := shape.Bounds()
	if w <= 0 || h <= 0 {
		return
	}
	bc := model.BorderChars(shape.BorderStyle)
	horiz := bc[4]

	put := func(x, y int, rn rune) {
		buf.Set(x, y, Cell{Rune: rn, FGColor: fg, BGColor: shape.BGColor})
	}

	switch shape.Type {
	case model.ShapeDiamond:
		renderDiamondOutline(x0, y0, w, h, horiz, put)
	case model.ShapeCircle, model.ShapeEllipse:
		renderEllipseOutline(x0, y0, w, h, put)
	case model.ShapeParallelogram:
		renderParallelogramOutline(x0, y0, w, h, horiz, put)
	}
}

// renderDiamondOutline draws a symmetric diamond: the widest row is the
// vertical centre, the top and bottom rows are single vertices. Edges use '/'
// and '\' so all four sides read as diagonals; the interior is joined with the
// border's horizontal character.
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
		// Join the edges with horizontal characters.
		for x := cx - half + 1; x < cx+half; x++ {
			put(x, y, horiz)
		}
	}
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
