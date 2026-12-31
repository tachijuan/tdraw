package render

import (
	"sort"

	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/textrender"
	"github.com/mattn/go-runewidth"
)

// Color palette used by the renderer. Values are ANSI 256-color indices.
const (
	// ColorSelected is the border color used for the selected shape.
	ColorSelected = "226"
	// ColorShadow is the color of a shape's drop shadow.
	ColorShadow = "238"
	// ColorSelectionHandle marks the corners of a selection box.
	ColorSelectionHandle = "220"
)

// Renderer draws shapes and documents onto a cell buffer.
//
// A Renderer is stateless apart from optional style overrides, so a single
// instance can be shared and reused across frames.
type Renderer struct{}

// NewRenderer creates a new renderer.
func NewRenderer() *Renderer {
	return &Renderer{}
}

// RenderShape draws a shape into the provided cell buffer.
//
// Coordinates are absolute (world) coordinates; the buffer simply clips
// anything that falls outside it. When selected is true the border is drawn in
// the selection color.
func (r *Renderer) RenderShape(buf *CellBuffer, shape *model.Shape, selected bool) {
	if r == nil || buf == nil || shape == nil || shape.Hidden {
		return
	}
	// A figlet banner is created sized exactly to its art, and its border can
	// be turned on from the inspector without anything resizing it: grow the
	// shape first so the border lands around the art instead of over it (see
	// fitBannerForBorder in shapes.go).
	fitBannerForBorder(shape)
	if shape.Shadow {
		r.renderShadow(buf, shape)
	}
	r.renderBody(buf, shape, selected)
}

// RenderDocument draws every visible shape of a document in Z order. Every
// shape whose ID appears in selectedIDs is drawn as selected, so a
// multi-selection highlights all of its members, not just one.
//
// Each shape's drop shadow is drawn immediately before its own body, in Z
// order: a shadow paints over everything drawn so far — the freehand layer and
// every lower shape included — while its own body and every higher shape draw
// after it and win. The shadow therefore lands ON the objects below its shape,
// which is what a drop shadow is for; RenderConnectors is then meant to run
// after this, keeping connectors on top of everything.
func (r *Renderer) RenderDocument(buf *CellBuffer, doc *model.Document, selectedIDs []string) {
	if r == nil || buf == nil || doc == nil {
		return
	}
	selected := make(map[string]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		if id != "" {
			selected[id] = true
		}
	}
	order := drawOrder(doc)
	// Grow any figlet banner whose border needs room around its art before
	// anything is drawn, its shadow included (see fitBannerForBorder in
	// shapes.go).
	for _, i := range order {
		fitBannerForBorder(&doc.Shapes[i])
	}
	for _, i := range order {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		if s.Shadow {
			r.renderShadow(buf, s)
		}
		r.renderBody(buf, s, selected[s.ID])
	}
}

// RenderConnectors draws every connector of the document. It is meant to be
// called after RenderDocument so that connectors are drawn on top of the shapes
// they link.
//
// Routes are recomputed from the current shape positions on every call, so a
// connector follows its shapes as soon as they move.
//
// The draw happens in three passes: every connector's line cells first, then
// every connector's arrowheads, then the labels. A label drawn with its own
// route would be eroded by any route that happens to be drawn after it, and an
// arrowhead painted with its line can be painted over by a later connector
// crossing it — both matter more than the line cell underneath.
func (r *Renderer) RenderConnectors(buf *CellBuffer, doc *model.Document) {
	if r == nil || buf == nil || doc == nil {
		return
	}
	for i := range doc.Connectors {
		r.renderConnectorRoute(buf, &doc.Connectors[i], doc, false, routePassLines)
	}
	for i := range doc.Connectors {
		r.renderConnectorRoute(buf, &doc.Connectors[i], doc, false, routePassHeads)
	}
	for i := range doc.Connectors {
		c := &doc.Connectors[i]
		if c.Label == "" {
			continue
		}
		path := ConnectorPath(c, doc)
		if path == nil {
			continue
		}
		r.renderConnectorLabel(buf, path, c.Label, connectorColor(doc, c))
	}
}

// RenderSelectionBox draws a dotted/highlighted rectangle around the bounds of
// the given shape. It is used as an extra affordance on top of the selection
// border color.
func (r *Renderer) RenderSelectionBox(buf *CellBuffer, shape *model.Shape) {
	if r == nil || buf == nil || shape == nil {
		return
	}
	x0, y0, w, h := shape.Bounds()
	for x := x0 - 1; x <= x0+w; x++ {
		buf.Set(x, y0-1, Cell{Rune: '·', FGColor: ColorSelectionHandle})
		buf.Set(x, y0+h, Cell{Rune: '·', FGColor: ColorSelectionHandle})
	}
	for y := y0 - 1; y <= y0+h; y++ {
		buf.Set(x0-1, y, Cell{Rune: '·', FGColor: ColorSelectionHandle})
		buf.Set(x0+w, y, Cell{Rune: '·', FGColor: ColorSelectionHandle})
	}
}

// renderBody draws the fill, content and border of a shape at its own position.
func (r *Renderer) renderBody(buf *CellBuffer, shape *model.Shape, selected bool) {
	if shape.Type == model.ShapeFreehand {
		// A freehand drawing has no border, fill or text: its body IS its
		// cells. Shadows and exports get the drawing through this same path.
		r.renderFreehandBody(buf, shape, selected)
		return
	}
	if shape.Width <= 0 || shape.Height <= 0 {
		return
	}
	borderFG := shape.FGColor
	if selected {
		borderFG = ColorSelected
	}
	contentFG := shape.FGColor
	if contentFG == "" && selected {
		contentFG = ColorSelected
	}

	r.renderFill(buf, shape)
	r.renderContent(buf, shape, contentFG)
	r.renderBorder(buf, shape, borderFG)
}

// renderFreehandBody draws a freehand drawing object: every cell it carries at
// its offset from the shape's position. A cell keeps its own colors; one with
// no color of its falls back to the shape's, so the inspector's color rows
// reach cells drawn with the terminal default. A selected drawing is
// highlighted in the selection colour, like every other shape's border.
func (r *Renderer) renderFreehandBody(buf *CellBuffer, shape *model.Shape, selected bool) {
	fg, bg := shape.FGColor, shape.BGColor
	if selected {
		fg = ColorSelected
	}
	for _, c := range shape.Freehand {
		cfg, cbg := c.FG, c.BG
		if cfg == "" {
			cfg = fg
		}
		if cbg == "" {
			cbg = bg
		}
		rn := c.Rune
		if rn == 0 {
			rn = BlankRune
		}
		buf.Set(shape.X+c.DX, shape.Y+c.DY, Cell{Rune: rn, FGColor: cfg, BGColor: cbg})
	}
}

// renderFill paints the interior of the shape with its fill character and
// background color. For non-rectangular shapes (diamond, circle, ellipse,
// parallelogram) the fill is clipped to the drawn outline, so the bounding
// box corners are never painted.
func (r *Renderer) renderFill(buf *CellBuffer, shape *model.Shape) {
	x0, y0, w, h := shape.Bounds()
	if w <= 0 || h <= 0 {
		return
	}
	fill := shape.FillChar
	if fill == 0 || fill == BlankRune {
		fill = BlankRune
	}
	clipped := isClippedOutline(shape.Type)
	if clipped {
		// Slanted outlines shift the interior per row — a parallelogram spans
		// w+h-1 columns — so the fill walks a padded box and keeps only cells
		// inside the drawn outline; the outline is drawn afterwards over them.
		pad := h
		for y := y0; y < y0+h; y++ {
			for x := x0 - pad; x < x0+w+pad; x++ {
				if !shape.InteriorContains(x, y) {
					continue
				}
				buf.Set(x, y, Cell{
					Rune:    fill,
					FGColor: shape.FGColor,
					BGColor: shape.BGColor,
				})
			}
		}
		return
	}
	ix, iy, iw, ih := interiorOf(shape)
	if iw <= 0 || ih <= 0 {
		return
	}
	for y := iy; y < iy+ih; y++ {
		for x := ix; x < ix+iw; x++ {
			buf.Set(x, y, Cell{
				Rune:    fill,
				FGColor: shape.FGColor,
				BGColor: shape.BGColor,
			})
		}
	}
}

// isClippedOutline reports whether a shape's outline leaves the corners of its
// bounding box empty, so its fill has to follow the drawn geometry instead of
// painting the whole box.
func isClippedOutline(t model.ShapeType) bool {
	switch t {
	case model.ShapeDiamond, model.ShapeCircle, model.ShapeEllipse,
		model.ShapeParallelogram, model.ShapeCylinder,
		model.ShapeHexagon, model.ShapeTrapezoid:
		return true
	}
	return false
}

// renderBorder draws the border characters of the shape.
func (r *Renderer) renderBorder(buf *CellBuffer, shape *model.Shape, fg string) {
	if shape.BorderStyle == model.BorderNone {
		return
	}

	// Advanced shapes have their own outline; one that is too small to show its
	// geometry falls through to the rectangular border below.
	switch shape.Type {
	case model.ShapeDiamond, model.ShapeCircle, model.ShapeEllipse,
		model.ShapeParallelogram, model.ShapeSubroutine, model.ShapeCylinder,
		model.ShapeHexagon, model.ShapeTrapezoid:
		if r.renderAdvancedShape(buf, shape, fg) {
			return
		}
	}

	// Default: rectangular border
	x0, y0, w, h := shape.Bounds()
	bc := model.BorderChars(shape.BorderStyle)
	tl, tr, bl, br, horiz, vert := bc[0], bc[1], bc[2], bc[3], bc[4], bc[5]

	// Border cells keep the shape's background so a filled box has no holes.
	put := func(x, y int, rn rune) {
		buf.Set(x, y, Cell{Rune: rn, FGColor: fg, BGColor: shape.BGColor})
	}

	if w >= 1 {
		put(x0, y0, tl)
	}
	if w >= 2 {
		put(x0+w-1, y0, tr)
	}
	if h >= 2 {
		put(x0, y0+h-1, bl)
	}
	if h >= 2 && w >= 2 {
		put(x0+w-1, y0+h-1, br)
	}
	// Horizontal edges.
	if w > 2 {
		for x := x0 + 1; x < x0+w-1; x++ {
			put(x, y0, horiz)
			put(x, y0+h-1, horiz)
		}
	}
	// Vertical edges.
	if h > 2 {
		for y := y0 + 1; y < y0+h-1; y++ {
			put(x0, y, vert)
			put(x0+w-1, y, vert)
		}
	}
}

// renderContent draws the shape's text lines inside the shape, honouring the
// shape's text alignment and clipping to its interior (see internal/textrender).
// The content block is centred vertically within the interior; the offset is
// recomputed on every call, so the text re-centres as lines are added or
// removed while typing.
func (r *Renderer) renderContent(buf *CellBuffer, shape *model.Shape, fg string) {
	if len(shape.Content) == 0 {
		return
	}
	ix, iy, iw, ih := interiorOf(shape)
	if iw <= 0 || ih <= 0 {
		return
	}
	lines := interiorLines(shape)
	top := ContentTopOffset(shape, len(lines))
	for i, line := range lines {
		if top+i >= ih {
			break
		}
		for j, rn := range []rune(line) {
			x := ix + j
			if x >= ix+iw {
				break
			}
			buf.Set(x, iy+top+i, Cell{Rune: rn, FGColor: fg, BGColor: shape.BGColor})
		}
	}
}

// ContentTopOffset returns how many interior rows the content block is pushed
// down so it sits centred vertically: (interiorHeight - lineCount) / 2, never
// negative (overflowing content starts at the top and is clipped below).
func ContentTopOffset(shape *model.Shape, lineCount int) int {
	_, _, _, ih := interiorOf(shape)
	top := (ih - lineCount) / 2
	if top < 0 {
		top = 0
	}
	return top
}

// ContentTop returns the world Y of the first row the shape's content block
// occupies, applying the same vertical centring as renderContent. Callers that
// draw something positioned against the text (the editing caret, for example)
// use it so they stay aligned with the rendered content.
func ContentTop(shape *model.Shape) int {
	return shape.InnerY() + ContentTopOffset(shape, len(shape.Content))
}

// ContentCell returns the world coordinates of the cell a caret at content
// line/col belongs to, applying both offsets renderContent applies to the text
// itself: the horizontal alignment pad (centred and right-aligned content does
// not start at the interior's left edge) and the vertical centring. It reports
// false when the position falls outside the shape's interior, so callers can
// simply not draw the caret.
func ContentCell(shape *model.Shape, line, col int) (x, y int, ok bool) {
	if shape == nil {
		return 0, 0, false
	}
	lines := interiorLines(shape)
	if line < 0 || line >= len(lines) {
		return 0, 0, false
	}
	ix, iy, iw, ih := interiorOf(shape)
	if iw <= 0 || ih <= 0 {
		return 0, 0, false
	}
	top := ContentTopOffset(shape, len(lines))
	if top+line >= ih {
		// The content block is clipped below the interior, so its last rows —
		// and therefore the caret on them — are not on screen.
		return 0, 0, false
	}
	if col < 0 {
		col = 0
	}
	// The caret cannot sit past the interior's right edge: content wider than
	// the interior is truncated to fit, so the last visible cell is the last
	// interior column.
	if col > iw-1 {
		col = iw - 1
	}
	// contentLeftOffset wants the content's own text, not the aligned line:
	// InteriorLines has already padded it to the interior width.
	content := shape.Content[line]
	return ix + contentLeftOffset(shape, content) + col, iy + top + line, true
}

// contentLeftOffset returns how many interior columns a content line is pushed
// right by the shape's alignment. It mirrors textrender.Align, which is what
// renderContent draws, so a caret positioned with it lands on the text rather
// than on the alignment padding.
func contentLeftOffset(shape *model.Shape, line string) int {
	iw := shape.InnerWidth() - 2*shape.ContentInset()
	if iw <= 0 {
		return 0
	}
	pad := iw - runewidth.StringWidth(textrender.Truncate(line, iw))
	if pad <= 0 {
		return 0
	}
	switch shape.TextAlign {
	case model.AlignCenter:
		return pad / 2
	case model.AlignRight:
		return pad
	default:
		return 0
	}
}

// interiorLines returns the shape's content lines padded and truncated to the
// shape's text area, which shapes with slanted edges narrow further than their
// border.
func interiorLines(shape *model.Shape) []string {
	return textrender.InteriorLinesInset(shape, shape.ContentInset())
}

// interiorOf returns the interior rectangle of a shape using the model's own
// border-thickness rules, so fills and text stay aligned with the border.
// Shapes whose outline slants inwards (hexagon, trapezoid) give up ContentInset
// columns on each side, so text stays inside the drawn outline.
func interiorOf(shape *model.Shape) (x, y, w, h int) {
	x, y, w, h = shape.InnerX(), shape.InnerY(), shape.InnerWidth(), shape.InnerHeight()
	if inset := shape.ContentInset(); inset > 0 {
		x += inset
		w -= 2 * inset
		if w < 0 {
			w = 0
		}
	}
	return x, y, w, h
}

// drawOrder returns shape indices sorted by ZIndex, stable for equal values.
func drawOrder(doc *model.Document) []int {
	idx := make([]int, len(doc.Shapes))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		return doc.Shapes[idx[a]].ZIndex < doc.Shapes[idx[b]].ZIndex
	})
	return idx
}
