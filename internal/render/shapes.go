package render

import (
	"github.com/juan/tdraw/internal/model"
)

// renderAdvancedShape draws diamond, circle, ellipse, and parallelogram shapes.
func (r *Renderer) renderAdvancedShape(buf *CellBuffer, shape *model.Shape, fg string) {
	if shape.BorderStyle == model.BorderNone {
		return
	}

	x0, y0, w, h := shape.Bounds()
	bc := model.BorderChars(shape.BorderStyle)
	horiz, vert := bc[4], bc[5]

	put := func(x, y int, rn rune) {
		buf.Set(x, y, Cell{Rune: rn, FGColor: fg, BGColor: shape.BGColor})
	}

	switch shape.Type {
	case model.ShapeDiamond:
		r.renderDiamond(buf, x0, y0, w, h, horiz, vert, put)
	case model.ShapeCircle:
		r.renderCircle(buf, x0, y0, w, h, put)
	case model.ShapeEllipse:
		r.renderEllipse(buf, x0, y0, w, h, put)
	case model.ShapeParallelogram:
		r.renderParallelogram(buf, x0, y0, w, h, horiz, vert, put)
	}
}

// renderDiamond draws a diamond shape.
func (r *Renderer) renderDiamond(buf *CellBuffer, x0, y0, w, h int, horiz, vert rune, put func(int, int, rune)) {
	cx := x0 + w/2
	cy := y0 + h/2

	// Draw the diamond outline using / and \ characters
	for row := 0; row < h; row++ {
		y := y0 + row
		// Calculate the width at this row
		distFromCenter := row - cy
		if distFromCenter < 0 {
			distFromCenter = -distFromCenter
		}
		widthAtRow := w - 2*distFromCenter
		if widthAtRow < 1 {
			widthAtRow = 1
		}

		startX := cx - widthAtRow/2
		endX := startX + widthAtRow - 1

		if startX >= x0 && startX <= x0+w-1 {
			put(startX, y, '/')
		}
		if endX >= x0 && endX <= x0+w-1 && endX != startX {
			put(endX, y, '\\')
		}

		// Fill horizontal parts if width is sufficient
		if widthAtRow > 2 {
			for x := startX + 1; x < endX; x++ {
				put(x, y, horiz)
			}
		}
	}
}

// renderCircle draws a circle shape using ASCII characters.
func (r *Renderer) renderCircle(buf *CellBuffer, x0, y0, w, h int, put func(int, int, rune)) {
	cx := float64(x0 + w/2)
	cy := float64(y0 + h/2)
	radius := float64(w) / 2.0
	if float64(h)/2.0 < radius {
		radius = float64(h) / 2.0
	}

	// Draw circle outline using midpoint circle algorithm approximation
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			dist := dx*dx + dy*dy
			radiusSq := radius * radius

			// Check if this cell is on the circle boundary (with some tolerance)
			if dist >= radiusSq-radius && dist <= radiusSq+radius {
				put(x, y, 'o')
			}
		}
	}
}

// renderEllipse draws an ellipse shape.
func (r *Renderer) renderEllipse(buf *CellBuffer, x0, y0, w, h int, put func(int, int, rune)) {
	cx := float64(x0 + w/2)
	cy := float64(y0 + h/2)
	rx := float64(w) / 2.0
	ry := float64(h) / 2.0

	// Draw ellipse outline
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			// Ellipse equation: (dx/rx)^2 + (dy/ry)^2 = 1
			value := (dx*dx)/(rx*rx) + (dy*dy)/(ry*ry)

			// Check if this cell is on the ellipse boundary (with tolerance)
			if value >= 0.9 && value <= 1.1 {
				put(x, y, 'o')
			}
		}
	}
}

// renderParallelogram draws a parallelogram shape.
func (r *Renderer) renderParallelogram(buf *CellBuffer, x0, y0, w, h int, horiz, vert rune, put func(int, int, rune)) {
	skew := w / 4 // Amount of horizontal skew
	if skew < 1 {
		skew = 1
	}

	// Draw top and bottom edges (skewed)
	for x := 0; x < w; x++ {
		topX := x0 + x + skew
		botX := x0 + x

		if topX < x0+w {
			put(topX, y0, horiz)
		}
		put(botX, y0+h-1, horiz)
	}

	// Draw left and right edges (slanted)
	for row := 1; row < h-1; row++ {
		y := y0 + row
		leftX := x0 + (row * skew / h)
		rightX := x0 + w - 1 + (row * skew / h)

		if leftX >= x0 && leftX < x0+w {
			put(leftX, y, vert)
		}
		if rightX >= x0 && rightX < x0+w {
			put(rightX, y, vert)
		}
	}

	// Draw corners
	put(x0+skew, y0, '/')
	put(x0+w-1, y0, '/')
	put(x0, y0+h-1, '\\')
	put(x0+w-1+skew, y0+h-1, '\\')
}