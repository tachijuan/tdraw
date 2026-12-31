package render

import (
	"strings"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
	"github.com/mattn/go-runewidth"
)

// Colors used by connector rendering. Values are ANSI 256-color indices.
const (
	// ColorConnector is the default line color of a connector in the extended
	// (non-ASCII) drawing mode. Plain-ASCII mode gives connectors no color of
	// their own: they fall back to the color the shapes themselves render in
	// when they carry no FGColor — see defaultConnectorColor.
	ColorConnector = "33"
	// ColorConnectionPoint marks an available connection point in the extended
	// drawing mode; plain-ASCII mode marks them in the shape's own color.
	ColorConnectionPoint = "245"
)

// Glyphs drawn by the connector renderer.
const (
	// RuneConnectionPoint marks a connection point that can be grabbed.
	RuneConnectionPoint = '·'
	// RuneConnectionPointActive marks the connection point under the pointer.
	RuneConnectionPointActive = '*'
)

// connectionPointRune returns the grabbable-point marker, pure ASCII when the
// ASCII-only drawing mode is active.
func connectionPointRune() rune {
	if model.ASCIIOnly() {
		return 'o'
	}
	return RuneConnectionPoint
}

// arrowHead returns the arrow glyph pointing along d.
func arrowHead(d connector.Dir) rune {
	if model.ASCIIOnly() {
		switch d {
		case connector.DirRight:
			return '>'
		case connector.DirLeft:
			return '<'
		case connector.DirDown:
			return 'v'
		case connector.DirUp:
			return '^'
		default:
			return '>'
		}
	}
	switch d {
	case connector.DirRight:
		return '▶'
	case connector.DirLeft:
		return '◀'
	case connector.DirDown:
		return '▼'
	case connector.DirUp:
		return '▲'
	default:
		return '>'
	}
}

// RenderConnector draws a single connector between the shapes it references.
//
// A connector whose endpoint shape is missing (or whose connection point index
// is out of range) is skipped rather than drawn to a guessed position.
//
// The endpoint shapes' outlines are computed so the connector can composite
// cleanly against them: a route that ends on a shape's border merges a tee
// into the border instead of overwriting it, and an arrowhead sits on the line
// cell just outside the border rather than on the shape itself.
func (r *Renderer) RenderConnector(buf *CellBuffer, conn *model.Connector, doc *model.Document) {
	r.renderConnectorRoute(buf, conn, doc, true, routePassAll)
}

// routePass selects the part of a connector's route renderConnectorRoute
// paints. A batch draw goes through in three passes — every connector's line
// cells, then every connector's arrowheads, then the labels — so no later
// line can paint over an earlier connector's arrowhead and no route can erode
// a label drawn earlier.
type routePass int

const (
	// routePassAll draws the line cells and the arrowheads together.
	routePassAll routePass = iota
	// routePassLines draws only the line cells.
	routePassLines
	// routePassHeads draws only the arrowheads.
	routePassHeads
)

// renderConnectorRoute draws one connector's route, restricted to the part
// routePass selects, and — when withLabel is true and the pass is
// routePassAll — its label on top of it.
func (r *Renderer) renderConnectorRoute(buf *CellBuffer, conn *model.Connector, doc *model.Document, withLabel bool, pass routePass) {
	if r == nil || buf == nil || conn == nil || doc == nil {
		return
	}
	path := ConnectorPath(conn, doc)
	if path == nil {
		return
	}
	fg := connectorColor(doc, conn)
	cells, diag := expandPath(path)
	if len(cells) == 0 {
		return
	}
	if len(cells) == 1 {
		// A degenerate route: mark the single cell instead of drawing arrows
		// around a line of zero length.
		if pass != routePassHeads {
			buf.Set(cells[0].X, cells[0].Y, Cell{Rune: '·', FGColor: fg})
		}
		return
	}
	fromOutline := r.shapeOutlineGlyphs(doc.GetShape(conn.FromShape))
	toOutline := r.shapeOutlineGlyphs(doc.GetShape(conn.ToShape))
	if pass != routePassHeads {
		r.drawRouteLines(buf, cells, diag, conn.Style, fg, fromOutline, toOutline)
	}
	if pass != routePassLines {
		r.drawRouteHeads(buf, cells, conn.ArrowStart, conn.ArrowEnd, fg, fromOutline, toOutline)
	}
	if withLabel && conn.Label != "" {
		r.renderConnectorLabel(buf, path, conn.Label, fg)
	}
}

// connectorColor returns the colour a connector draws in: the colour of its
// source shape when it has one, empty otherwise. An empty colour defers to
// defaultConnectorColor, the drawing mode's default, which the route and
// label painters resolve before painting a cell.
func connectorColor(doc *model.Document, conn *model.Connector) string {
	if fromShape := doc.GetShape(conn.FromShape); fromShape != nil && fromShape.FGColor != "" {
		return fromShape.FGColor
	}
	return ""
}

// defaultConnectorColor returns the colour a connector draws in when its
// endpoint shapes carry no foreground colour of their own.
//
// In plain-ASCII mode a connector must match the diagram items it links: a
// shape drawn without an FGColor carries no colour at all (renderBody passes
// the empty FGColor straight into the cell, leaving it at the terminal
// default), so a connector between such shapes draws in that same default
// instead of a colour of its own. The extended mode keeps the connector's own
// default, the blue of ColorConnector.
func defaultConnectorColor() string {
	if model.ASCIIOnly() {
		return ""
	}
	return ColorConnector
}

// shapeOutlineGlyphs renders a shape's border on its own and returns every cell
// it paints, keyed by world coordinate. RenderConnector uses the map to tell a
// shape's border apart from empty space when a route reaches the shape, so the
// border glyph can be merged into a junction instead of being overwritten.
//
// renderBorder paints at the shape's world coordinates, so the throwaway buffer
// is indexed by world coordinates too (Set clips whatever falls outside); it is
// sized past the shape's far edge by the border's full height because a
// parallelogram's slanted sides reach h-1 columns past its bounding box.
func (r *Renderer) shapeOutlineGlyphs(shape *model.Shape) map[connector.Pt]rune {
	if r == nil || shape == nil || shape.Hidden || shape.BorderStyle == model.BorderNone {
		return nil
	}
	x0, y0, w, h := shape.Bounds()
	if w <= 0 || h <= 0 {
		return nil
	}
	bw := x0 + w + h + 2
	bh := y0 + h + h + 2
	if bw < 1 {
		bw = 1
	}
	if bh < 1 {
		bh = 1
	}
	buf := NewCellBuffer(bw, bh)
	r.renderBorder(buf, shape, "")
	out := make(map[connector.Pt]rune)
	for y := 0; y < buf.Height; y++ {
		for x := 0; x < buf.Width; x++ {
			c, _ := buf.Get(x, y)
			if c.Blank() {
				continue
			}
			out[connector.Pt{X: x, Y: y}] = c.Rune
		}
	}
	return out
}

// labelRows is the number of blank rows left between a connector and its label.
const labelRows = 1

// RenderConnectorLabel draws a connector's label on top of its already-painted
// route. The selection highlight repaints the route in the selection colour
// after the batch render's label pass, which erases the label cells sitting on
// the line; the highlight puts the label back with this, so a labelled
// connector keeps showing its text while it is selected and the moment a label
// edit is applied. An empty label draws nothing; an empty fg resolves to the
// connector's default colour, and a colour (the selection's, for example)
// tints the text.
func (r *Renderer) RenderConnectorLabel(buf *CellBuffer, path []connector.Pt, label, fg string) {
	if r == nil || buf == nil || label == "" {
		return
	}
	r.renderConnectorLabel(buf, path, label, fg)
}

// renderConnectorLabel draws a connector's label.
//
// A single-line label sits INLINE on the route: the longest straight horizontal
// run of the line is broken around the text (one blank cell on each side, the
// way mermaid-ascii labels its edges), so the label reads as part of the
// connector rather than as floating text. A multi-line label, or a route with
// no horizontal run long enough to hold the text, falls back to stacking the
// label above the middle of the route.
func (r *Renderer) renderConnectorLabel(buf *CellBuffer, path []connector.Pt, label, fg string) {
	cells, _ := expandPath(path)
	if len(cells) < 2 {
		return
	}
	if fg == "" {
		fg = defaultConnectorColor()
	}
	lines := strings.Split(label, "\n")
	if len(lines) == 1 {
		text := strings.TrimRight(lines[0], " \t")
		if strings.TrimSpace(text) != "" && placeLabelInline(buf, cells, text, fg) {
			return
		}
	}
	// Fallback: the label stacks beside the connector, centred on its middle,
	// on a row that is free of other drawing — the row above the route when it
	// is, else the rows below and further out. A row only counts as free when
	// no cell of the text carries another connector's or a shape's glyph; the
	// route's own cells are free, so a label sitting on its own line reads as
	// part of it.
	mid := cells[len(cells)/2]
	y := fallbackRow(buf, cells, mid, lines)
	onPath := make(map[connector.Pt]bool, len(cells))
	for _, p := range cells {
		onPath[p] = true
	}
	for i, line := range lines {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		yy := y - (len(lines) - 1 - i)
		startX := mid.X - runewidth.StringWidth(line)/2
		lw := runewidth.StringWidth(line)
		// A blank cell on each side of the text where the cell is free or
		// carries this connector's own line, the way an inline label breaks
		// its line — without erasing a neighbour's glyph.
		for _, x := range [2]int{startX - 1, startX + lw} {
			if c, ok := buf.Get(x, yy); ok && (c.Blank() || onPath[connector.Pt{X: x, Y: yy}]) {
				blankCell(buf, connector.Pt{X: x, Y: yy})
			}
		}
		for j, rn := range []rune(line) {
			buf.Set(startX+j, yy, Cell{Rune: rn, FGColor: fg})
		}
	}
}

// fallbackRow returns the row the stacked label's last line sits on: the first
// candidate row, scanning outwards from the route (above first, then below),
// whose text cells are all free. It returns the row above the route when no
// candidate is free, so the label still lands next to its own connector.
//
// A row already carrying this label's own text counts as free: the label can
// be placed twice in one frame — the batch render's label pass and the
// selection highlight's repaint over the route it just erased — and treating
// the first placement as an obstacle would walk the second one to another row
// and leave a duplicate behind.
func fallbackRow(buf *CellBuffer, cells []connector.Pt, mid connector.Pt, lines []string) int {
	own := make(map[connector.Pt]bool, len(cells))
	for _, p := range cells {
		own[p] = true
	}
	// spans[k] is the row offset of one label line above the anchor row, the
	// cell span its text occupies there, and the text itself.
	type span struct {
		dy, x0, x1 int
		text       []rune
	}
	var spans []span
	for i, line := range lines {
		t := strings.TrimRight(line, " \t")
		if strings.TrimSpace(t) == "" {
			continue
		}
		w := runewidth.StringWidth(t)
		spans = append(spans, span{-(len(lines) - 1 - i), mid.X - w/2, mid.X - w/2 + w - 1, []rune(t)})
	}
	if len(spans) == 0 {
		return mid.Y - labelRows
	}
	free := func(y int) bool {
		for _, s := range spans {
			row := y + s.dy
			if row < 0 || row >= buf.Height {
				return false
			}
			for x := s.x0; x <= s.x1; x++ {
				c, ok := buf.Get(x, row)
				if ok && !c.Blank() && !own[connector.Pt{X: x, Y: row}] {
					if i := x - s.x0; i >= 0 && i < len(s.text) && c.Rune == s.text[i] {
						// This label's own text from an earlier placement in
						// the same frame: not an obstacle, overwrite it.
						continue
					}
					return false
				}
			}
		}
		return true
	}
	// Scan a couple of rows out on each side of the route; further out the
	// label drifts away from the connector it belongs to (and can land inside
	// an unrelated shape's empty interior), so the row above the route stays
	// the last resort.
	for d := 1; d <= labelRows+1; d++ {
		for _, y := range [2]int{mid.Y - labelRows - (d - 1), mid.Y + labelRows + (d - 1)} {
			if free(y) {
				return y
			}
		}
	}
	return mid.Y - labelRows
}

// placeLabelInline centres text on the longest straight horizontal run of a
// route and breaks the line around it, returning false when no run is at least
// two cells longer than the text (the caller then falls back to placing the
// label off the line).
//
// A run is a maximal stretch of consecutive path cells that are straight
// horizontal: their left and right neighbours are on the route and neither of
// their vertical neighbours is. Corner, attachment and arrowhead cells are
// therefore never part of a run. The text is centred on the run's own extent,
// whichever direction the route travels along it.
func placeLabelInline(buf *CellBuffer, cells []connector.Pt, text, fg string) bool {
	onPath := make(map[connector.Pt]bool, len(cells))
	for _, p := range cells {
		onPath[p] = true
	}
	lw := runewidth.StringWidth(text)

	// Find the longest straight run; ties go to the run nearest the route's
	// middle, which is where a reader looks for the label. bestX is the run's
	// left-most cell: a route travelling right-to-left starts its runs at the
	// right, and centring on the first cell would push the text past the run.
	bestStart, bestLen, bestX := -1, 0, 0
	mid := len(cells) / 2
	for i := 0; i < len(cells); {
		p := cells[i]
		straight := onPath[connector.Pt{X: p.X - 1, Y: p.Y}] &&
			onPath[connector.Pt{X: p.X + 1, Y: p.Y}] &&
			!onPath[connector.Pt{X: p.X, Y: p.Y - 1}] &&
			!onPath[connector.Pt{X: p.X, Y: p.Y + 1}]
		if !straight {
			i++
			continue
		}
		start := i
		minX := p.X
		for i < len(cells) && cells[i].Y == p.Y &&
			onPath[connector.Pt{X: cells[i].X - 1, Y: p.Y}] &&
			onPath[connector.Pt{X: cells[i].X + 1, Y: p.Y}] &&
			!onPath[connector.Pt{X: cells[i].X, Y: p.Y - 1}] &&
			!onPath[connector.Pt{X: cells[i].X, Y: p.Y + 1}] {
			if cells[i].X < minX {
				minX = cells[i].X
			}
			i++
		}
		runLen := i - start
		nearer := (runLen > bestLen) ||
			(runLen == bestLen && abs(mid-(start+runLen/2)) < abs(mid-(bestStart+bestLen/2)))
		if nearer && runLen >= lw+2 {
			bestStart, bestLen, bestX = start, runLen, minX
		}
	}
	if bestStart < 0 {
		return false
	}

	y := cells[bestStart].Y
	startX := bestX + (bestLen-lw)/2
	// Break the line one cell on each side of the text, then draw the text.
	buf.Set(startX-1, y, Cell{Rune: BlankRune})
	buf.Set(startX+lw, y, Cell{Rune: BlankRune})
	for j, rn := range []rune(text) {
		buf.Set(startX+j, y, Cell{Rune: rn, FGColor: fg})
	}
	return true
}

// ConnectorPath computes the routed cell path of a connector, honouring any
// user-dragged waypoints. It returns nil when an endpoint shape is missing.
// The renderer and the select tool share it so hit-testing matches drawing.
func ConnectorPath(conn *model.Connector, doc *model.Document) []connector.Pt {
	if conn == nil || doc == nil {
		return nil
	}
	fromShape := doc.GetShape(conn.FromShape)
	toShape := doc.GetShape(conn.ToShape)
	if fromShape == nil || toShape == nil {
		return nil
	}

	fx, fy := fromShape.ConnectionPointWorldPos(conn.FromPoint)
	tx, ty := toShape.ConnectionPointWorldPos(conn.ToPoint)
	fromDir := exitDir(fromShape, conn.FromPoint)
	toDir := exitDir(toShape, conn.ToPoint)

	waypoints := make([]connector.Pt, 0, len(conn.Waypoints))
	for _, wp := range conn.Waypoints {
		waypoints = append(waypoints, connector.Pt{X: wp.X, Y: wp.Y})
	}

	// Verbatim connectors (mermaid import) carry a layout engine's final
	// orthogonal route: draw it through the waypoints as-is instead of
	// re-routing around obstacles, which fragments the computed geometry.
	if conn.Verbatim && len(waypoints) > 0 {
		path := make([]connector.Pt, 0, len(waypoints)+2)
		path = append(path, connector.Pt{X: fx, Y: fy})
		path = append(path, waypoints...)
		path = append(path, connector.Pt{X: tx, Y: ty})
		path = dedupeAdjacent(path)
		// The waypoints are absolute coordinates, but the connection points
		// beside them are not: a shape that moved or was resized after the
		// import — a partial lasso drag leaves the connectors touching it
		// behind — shears the legs next to its ports off the lane corners,
		// and the cell walker draws such a jump as its two endpoints only,
		// breaking the line in mid-air. Recompute the route through the same
		// waypoints whenever a leg sheared, so every segment lands on its
		// connection point; a route whose legs are all still orthogonal keeps
		// its verbatim geometry untouched.
		if legSheared(path) {
			return connector.RouteVia(path[0], path[1:len(path)-1], path[len(path)-1],
				fromDir, toDir, obstaclesOf(doc), routeStyleOf(conn.Router))
		}
		return path
	}

	return connector.RouteVia(
		connector.Pt{X: fx, Y: fy},
		waypoints,
		connector.Pt{X: tx, Y: ty},
		fromDir, toDir,
		obstaclesOf(doc),
		routeStyleOf(conn.Router),
	)
}

// ConnectorCornerIndices returns the indices of the corner points of a
// computed route: the interior path entries where the route changes direction,
// in route order. The two endpoints (the connection points) are never corners —
// they carry their own handles — so a straight run between two ports has none.
// The select tool hit-tests them as the grabbable corners of a selected
// connector's drawn route; they are exactly the cells drawRouteLines marks as
// corners, which is what keeps a grab on screen a grab on the route.
func ConnectorCornerIndices(path []connector.Pt) []int {
	if len(path) < 3 {
		return nil
	}
	var out []int
	for i := 1; i < len(path)-1; i++ {
		a, b, c := path[i-1], path[i], path[i+1]
		if stepDir(b.X-a.X, b.Y-a.Y) != stepDir(c.X-b.X, c.Y-b.Y) {
			out = append(out, i)
		}
	}
	return out
}

// ConnectorCorners returns the corner POINTS of a computed route, the same
// cells ConnectorCornerIndices identifies, in route order.
func ConnectorCorners(path []connector.Pt) []connector.Pt {
	idx := ConnectorCornerIndices(path)
	out := make([]connector.Pt, 0, len(idx))
	for _, i := range idx {
		out = append(out, path[i])
	}
	return out
}

// stepDir returns the signed direction of a step, per axis; two steps that
// travel in the same direction produce equal results.
func stepDir(dx, dy int) connector.Pt {
	return connector.Pt{X: sign(dx), Y: sign(dy)}
}

// legSheared reports whether any consecutive pair of points of a route is a
// jump: a step that is neither axis-aligned nor a 45-degree diagonal. The cell
// walker (expandPath) draws such a step as its two endpoints only and skips
// the cells in between, leaving the line broken — the shear a shape leaves
// behind at its connection points when it moves away from a stale waypoint.
func legSheared(path []connector.Pt) bool {
	for i := 0; i+1 < len(path); i++ {
		dx := path[i+1].X - path[i].X
		dy := path[i+1].Y - path[i].Y
		if dx != 0 && dy != 0 && abs(dx) != abs(dy) {
			return true
		}
	}
	return false
}

// RenderConnectorPath draws an already-computed route.
//
// The path is drawn cell by cell: orthogonal cells pick the box-drawing glyph
// matching their neighbours, diagonal cells draw "/" or "\". Dashed and dotted
// styles blank out part of the line; the two endpoints are always kept so an
// arrowhead stays attached to the shape it points at.
//
// Without shape outlines the route cannot know where a shape's border is, so
// cells are simply drawn over whatever is there; RenderConnector passes the
// endpoint outlines and gets the composited result (tees at borders, arrowheads
// on the line).
func (r *Renderer) RenderConnectorPath(buf *CellBuffer, path []connector.Pt, style model.ConnectorStyle, arrowStart, arrowEnd bool, fg string) {
	r.drawRoute(buf, path, style, arrowStart, arrowEnd, fg, nil, nil)
}

// RenderConnectorPathBetween draws an already-computed route composited
// against the borders of its endpoint shapes, exactly like RenderConnector
// does: callers that have the shapes at hand (the selection highlight, for
// example) get clean tees where the route meets a border and arrowheads on the
// line, instead of a route drawn over the shape. Either shape may be nil.
func (r *Renderer) RenderConnectorPathBetween(buf *CellBuffer, path []connector.Pt, style model.ConnectorStyle, arrowStart, arrowEnd bool, fg string, fromShape, toShape *model.Shape) {
	r.drawRoute(buf, path, style, arrowStart, arrowEnd, fg,
		r.shapeOutlineGlyphs(fromShape), r.shapeOutlineGlyphs(toShape))
}

// drawRoute draws a computed route cell by cell.
//
// fromOutline and toOutline map the endpoint shapes' border cells to the glyph
// drawn there (nil when unknown). A cell of the route that lands on a border
// merges with the border glyph instead of overwriting it, so a line meeting a
// box edge becomes a clean tee (┬ ┴ ├ ┤ ...) and two connectors crossing become
// a cross (┼) rather than one erasing the other. An arrowhead whose route ends
// on a border is drawn on the line cell just outside the border, never on the
// shape itself.
func (r *Renderer) drawRoute(buf *CellBuffer, path []connector.Pt, style model.ConnectorStyle, arrowStart, arrowEnd bool, fg string, fromOutline, toOutline map[connector.Pt]rune) {
	if r == nil || buf == nil || len(path) < 2 {
		return
	}
	if fg == "" {
		fg = defaultConnectorColor()
	}

	// A route is a list of corner points, so it has to be walked cell by cell
	// before anything can be drawn.
	cells, diag := expandPath(path)
	if len(cells) == 0 {
		return
	}
	if len(cells) == 1 {
		// A degenerate route: mark the single cell instead of drawing arrows
		// around a line of zero length.
		buf.Set(cells[0].X, cells[0].Y, Cell{Rune: '·', FGColor: fg})
		return
	}
	r.drawRouteLines(buf, cells, diag, style, fg, fromOutline, toOutline)
	r.drawRouteHeads(buf, cells, arrowStart, arrowEnd, fg, fromOutline, toOutline)
}

// drawRouteLines draws the line cells of an expanded route.
func (r *Renderer) drawRouteLines(buf *CellBuffer, cells []connector.Pt, diag map[connector.Pt]rune, style model.ConnectorStyle, fg string, fromOutline, toOutline map[connector.Pt]rune) {
	if fg == "" {
		fg = defaultConnectorColor()
	}
	onPath := make(map[connector.Pt]bool, len(cells))
	for _, p := range cells {
		onPath[p] = true
	}

	last := len(cells) - 1
	// corners marks the cells where the route turns. A dashed or dotted line
	// keeps them even when the pattern would drop them: a corner dropped from
	// a dashed line splits it in two, leaving each leg pointing at empty space.
	corners := make(map[connector.Pt]bool)
	for i := 1; i+1 < len(cells); i++ {
		a, b, c := cells[i-1], cells[i], cells[i+1]
		d1 := connector.Pt{X: sign(b.X - a.X), Y: sign(b.Y - a.Y)}
		d2 := connector.Pt{X: sign(c.X - b.X), Y: sign(c.Y - b.Y)}
		if d1 != d2 {
			corners[b] = true
		}
	}
	for i, p := range cells {
		// A terminal cell that lands on one of the shape's slanted outline
		// cells keeps the shape's glyph: no line glyph merges into a slash,
		// and overwriting it would break the outline the route attaches to.
		if (i == 0 && isSlash(fromOutline[p])) || (i == last && isSlash(toOutline[p])) {
			continue
		}
		// Dashed and dotted lines skip cells, but the two ends, every corner
		// and every cell that already carries a line — another connector
		// crossing this one, or a shape border — stay, so the line stays
		// attached to its shapes, its turns survive and a crossing merges into
		// a clean junction instead of a hole the line points at.
		if i != 0 && i != last && !keepCell(i, last, style) && !corners[p] {
			existing, ok := buf.Get(p.X, p.Y)
			if !ok || existing.Blank() {
				continue
			}
			if _, mergeable := glyphArms(existing.Rune); !mergeable {
				continue
			}
		}
		setLineCell(buf, p, connectorGlyph(p, onPath, diag[p]), armsOf(p, onPath), fg)
	}
}

// drawRouteHeads draws the arrowheads of an expanded route. RenderConnectors
// runs it for every connector only after every line cell is down, so a head is
// never painted over by a line drawn later.
func (r *Renderer) drawRouteHeads(buf *CellBuffer, cells []connector.Pt, arrowStart, arrowEnd bool, fg string, fromOutline, toOutline map[connector.Pt]rune) {
	if fg == "" {
		fg = defaultConnectorColor()
	}
	if arrowEnd {
		// The head points the way the connector is travelling, at the border it
		// arrives at; see arrowHeadAt for where it is drawn.
		if p, blank, hasBlank, d, ok := arrowHeadAt(cells, false, toOutline); ok {
			if hasBlank {
				blankCell(buf, blank)
			}
			r.drawArrowHead(buf, p, d, fg)
		}
	}
	if arrowStart {
		// The head at the start points back at the source shape; see
		// arrowHeadAt for where it is drawn.
		if p, blank, hasBlank, d, ok := arrowHeadAt(cells, true, fromOutline); ok {
			if hasBlank {
				blankCell(buf, blank)
			}
			r.drawArrowHead(buf, p, d, fg)
		}
	}
}

// isSlash reports whether rn is one of the two slanted outline glyphs. A line
// glyph cannot merge into a slash, so a route touching one must not overwrite
// it, and an arrowhead sitting right against it reads as standing on the slant.
func isSlash(rn rune) bool { return rn == '/' || rn == '\\' }

// blankCell empties a cell, keeping whatever background colour it carries.
func blankCell(buf *CellBuffer, p connector.Pt) {
	if c, ok := buf.Get(p.X, p.Y); ok {
		buf.Set(p.X, p.Y, Cell{Rune: BlankRune, BGColor: c.BGColor})
	}
}

// arrowHeadAt decides where the arrowhead at one end of a route is drawn, the
// cell to blank to keep it clear of the shape, and the direction it points in.
// atStart picks the route's first cell, otherwise its last; outline maps the
// endpoint shape's border cells to the glyphs drawn there (nil when unknown).
// The returned direction always points from the line towards the shape.
//
// A route that ends on the shape's border puts its head one cell back onto the
// line, so the border glyph (merged into a tee) survives and the head still
// points at the border. A head that would sit right against a slanted border
// cell — the "/" or "\" of a hexagon, trapezoid or diamond, which no line
// glyph merges into — steps one more cell back and blanks the cell between, on
// a horizontal approach where the head would otherwise read as sitting on the
// shape's slant instead of on the run approaching it. A route that ends one
// cell short of the shape (the way a spread bottom or right port sits) earns
// the same clearance when the cell beyond its end is a slant.
func arrowHeadAt(cells []connector.Pt, atStart bool, outline map[connector.Pt]rune) (connector.Pt, connector.Pt, bool, connector.Pt, bool) {
	i := 0
	step := 1
	if !atStart {
		i = len(cells) - 1
		step = -1
	}
	term, next := cells[i], cells[i+step]
	toward := connector.Pt{X: term.X - next.X, Y: term.Y - next.Y}
	horizontal := term.Y == next.Y

	if g := outline[term]; g != 0 {
		// The route ends on the border: the head steps onto the line.
		head, blank := next, connector.Pt{}
		hasBlank := false
		if horizontal && isSlash(g) && i+2*step >= 0 && i+2*step < len(cells) {
			// Stand clear of the slant: one more cell back, blanking the cell
			// between the head and the shape.
			head, blank, hasBlank = cells[i+2*step], next, true
		}
		return head, blank, hasBlank, toward, true
	}
	// The route ends off the border. A slanted border cell right beyond the
	// end still earns the head the same clearance.
	if horizontal {
		if g := outline[connector.Pt{X: term.X + toward.X, Y: term.Y + toward.Y}]; isSlash(g) {
			return next, term, true, toward, true
		}
	}
	return term, connector.Pt{}, false, toward, true
}

// armsOf returns the set of orthogonal neighbours of p that the route occupies:
// the arms this connector actually brings to the cell. A route's terminal cell
// has a single arm (the stub pointing at its shape), which is why merges use
// this rather than the axis the cell's glyph implies — a line ending on a
// border must merge a tee, not a cross.
func armsOf(p connector.Pt, onPath map[connector.Pt]bool) armMask {
	var arms armMask
	if onPath[connector.Pt{X: p.X, Y: p.Y - 1}] {
		arms |= armUp
	}
	if onPath[connector.Pt{X: p.X, Y: p.Y + 1}] {
		arms |= armDown
	}
	if onPath[connector.Pt{X: p.X - 1, Y: p.Y}] {
		arms |= armLeft
	}
	if onPath[connector.Pt{X: p.X + 1, Y: p.Y}] {
		arms |= armRight
	}
	return arms
}

// setLineCell draws one connector cell, merging with a line glyph that is
// already there — another connector crossing this one, or a shape border the
// route touches — so shared cells become clean junctions instead of overwrites.
// arms is the set of neighbours this connector brings to the cell. A fill's
// background colour survives under the line.
func setLineCell(buf *CellBuffer, p connector.Pt, rn rune, arms armMask, fg string) {
	cell := Cell{Rune: rn, FGColor: fg}
	if existing, ok := buf.Get(p.X, p.Y); ok && !existing.Blank() {
		if merged, ok := mergeLineGlyphs(existing.Rune, arms); ok {
			cell.Rune = merged
		}
		if existing.Rune == BlankRune && existing.BGColor != "" {
			cell.BGColor = existing.BGColor
		}
	}
	buf.Set(p.X, p.Y, cell)
}

// expandPath walks a route one cell at a time and returns every cell it covers.
//
// The second result maps the cells of a diagonal step to the slash that draws
// them. A segment that is neither axis-aligned nor diagonal (which a well formed
// route never produces) is drawn as a straight jump, so a malformed route
// degrades instead of looping forever.
func expandPath(path []connector.Pt) ([]connector.Pt, map[connector.Pt]rune) {
	if len(path) == 0 {
		return nil, nil
	}
	cells := []connector.Pt{path[0]}
	diag := make(map[connector.Pt]rune)
	for i := 0; i+1 < len(path); i++ {
		a, b := path[i], path[i+1]
		if a == b {
			continue
		}
		dx, dy := b.X-a.X, b.Y-a.Y
		if dx != 0 && dy != 0 && abs(dx) != abs(dy) {
			cells = append(cells, b)
			continue
		}
		// The glyph follows the step, not the segment: a long 45-degree run is
		// drawn one diagonal cell at a time, and every one of those cells must
		// carry the slash — marking only the segment's endpoints (or nothing,
		// for a segment longer than one cell) leaves the cells in between
		// without a glyph and draws them as stray dots.
		sdx, sdy := sign(dx), sign(dy)
		rn, isDiag := diagonalGlyph(sdx, sdy)
		if isDiag {
			diag[a] = rn
		}
		x, y := a.X, a.Y
		for x != b.X || y != b.Y {
			x += sdx
			y += sdy
			p := connector.Pt{X: x, Y: y}
			cells = append(cells, p)
			if isDiag {
				diag[p] = rn
			}
		}
	}
	return cells, diag
}

// sign returns -1, 0 or 1.
func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

// drawArrowHead replaces the cell at p with an arrowhead pointing along d.
func (r *Renderer) drawArrowHead(buf *CellBuffer, p, d connector.Pt, fg string) {
	dir, ok := dirOf(d)
	if !ok {
		return
	}
	buf.Set(p.X, p.Y, Cell{Rune: arrowHead(dir), FGColor: fg})
}

// dirOf returns the direction a delta points in, and false when it is zero in
// both axes (which has no direction to draw).
func dirOf(d connector.Pt) (connector.Dir, bool) {
	switch {
	case d.X > 0:
		return connector.DirRight, true
	case d.X < 0:
		return connector.DirLeft, true
	case d.Y > 0:
		return connector.DirDown, true
	case d.Y < 0:
		return connector.DirUp, true
	default:
		return 0, false
	}
}

// RouteArrowHead returns the cell the arrowhead at one end of a route is drawn
// on, matching what drawRoute paints: the line cell adjacent to the shape's
// border when the route ends on the border, one further out when the border is
// a slant the head must stand clear of, and the route's own end cell otherwise.
// shape may be nil, in which case the end cell is returned. It reports false
// when the route is too short or its end has no direction.
//
// The path is expanded to cells first, exactly like drawRoute does: a route's
// last segment can span several cells, and the head sits next to the terminal
// CELL, not next to the corner the segment starts at.
func (r *Renderer) RouteArrowHead(path []connector.Pt, atStart bool, shape *model.Shape) (connector.Pt, bool) {
	if len(path) < 2 {
		return connector.Pt{}, false
	}
	var outline map[connector.Pt]rune
	if shape != nil {
		outline = r.shapeOutlineGlyphs(shape)
	}
	cells, _ := expandPath(path)
	if len(cells) < 2 {
		return connector.Pt{}, false
	}
	p, _, _, d, _ := arrowHeadAt(cells, atStart, outline)
	if _, ok := dirOf(d); !ok {
		return connector.Pt{}, false
	}
	return p, true
}

// ArrowHeadRune returns the arrowhead glyph for one end of a route: the head at
// the start points back out of the line, the head at the end points along the
// way the connector travels. It returns 0 when the route is shorter than two
// cells or its end has no direction, so callers can fall back to their own
// marker. Callers use it to draw an arrow over a handle glyph, which keeps the
// arrow state of a connector visible where its endpoints are marked.
func ArrowHeadRune(path []connector.Pt, atStart bool) rune {
	if len(path) < 2 {
		return 0
	}
	var d connector.Pt
	if atStart {
		d = connector.Pt{X: path[0].X - path[1].X, Y: path[0].Y - path[1].Y}
	} else {
		last := len(path) - 1
		d = connector.Pt{X: path[last].X - path[last-1].X, Y: path[last].Y - path[last-1].Y}
	}
	dir, ok := dirOf(d)
	if !ok {
		return 0
	}
	return arrowHead(dir)
}

// keepCell reports whether the i-th cell of a line ending at cell "last" is
// drawn for the given style. Dashed lines alternate, dotted lines keep one cell
// in three.
func keepCell(i, last int, style model.ConnectorStyle) bool {
	switch style {
	case model.ConnectorDashed:
		return i%2 == 0
	case model.ConnectorDotted:
		return i%3 == 0
	default:
		return true
	}
}

// diagonalGlyph returns the slash for a single-cell diagonal step, and false
// when the step is not diagonal.
func diagonalGlyph(dx, dy int) (rune, bool) {
	if abs(dx) != 1 || abs(dy) != 1 {
		return 0, false
	}
	if (dx > 0) == (dy > 0) {
		return '\\', true
	}
	return '/', true
}

// connectorGlyph picks the glyph for the cell at p. Diagonal cells win over
// orthogonal ones; an isolated cell is drawn as a dot.
func connectorGlyph(p connector.Pt, onPath map[connector.Pt]bool, diagonal rune) rune {
	if diagonal != 0 {
		return diagonal
	}
	up := onPath[connector.Pt{X: p.X, Y: p.Y - 1}]
	down := onPath[connector.Pt{X: p.X, Y: p.Y + 1}]
	left := onPath[connector.Pt{X: p.X - 1, Y: p.Y}]
	right := onPath[connector.Pt{X: p.X + 1, Y: p.Y}]
	return junctionGlyph(up, down, left, right)
}

// junctionGlyph maps the set of neighbouring path cells to a box-drawing rune,
// or a pure-ASCII equivalent when ASCII-only mode is active. The three-arm and
// four-arm cases must be tested before the two-arm ones: a cell with three
// neighbours is a tee, not a straight line that happens to have an extra arm.
func junctionGlyph(up, down, left, right bool) rune {
	if model.ASCIIOnly() {
		return asciiJunctionGlyph(up, down, left, right)
	}
	switch {
	case up && down && left && right:
		return '┼'
	case up && down && right:
		return '├'
	case up && down && left:
		return '┤'
	case left && right && down:
		return '┬'
	case left && right && up:
		return '┴'
	case up && down:
		return '│'
	case left && right:
		return '─'
	case up && right:
		return '└'
	case up && left:
		return '┘'
	case down && right:
		return '┌'
	case down && left:
		return '┐'
	// A line that ends here (the anchor of a connector, or a cell a dashed
	// style dropped its neighbour from) keeps the axis it runs along.
	case left, right:
		return '─'
	case up, down:
		return '│'
	default:
		// An isolated cell: a connector of a single cell.
		return '·'
	}
}

// asciiJunctionGlyph is the pure-ASCII counterpart of junctionGlyph: '-' for
// horizontal runs, '|' for vertical runs, '+' for every corner or junction.
func asciiJunctionGlyph(up, down, left, right bool) rune {
	n := 0
	if up {
		n++
	}
	if down {
		n++
	}
	if left {
		n++
	}
	if right {
		n++
	}
	switch {
	case n <= 1:
		if left || right {
			return '-'
		}
		if up || down {
			return '|'
		}
		return '.'
	case n == 2:
		if (up && down) || (left && right) {
			if up && down {
				return '|'
			}
			return '-'
		}
		return '+'
	default:
		return '+'
	}
}

// RenderConnectionPoints marks the connection points of a shape so the user can
// see where a connector can be attached. The point whose index matches hover is
// drawn as the active point; pass -1 when nothing is hovered.
//
// In plain-ASCII mode the available points draw in the shape's own colour —
// its FGColor when it carries one, the shapes' uncoloured default otherwise —
// so they match the connectors drawn from them, exactly like the shape itself.
// The extended mode keeps the dedicated point colour. The hovered point keeps
// the selection colour in both modes.
func (r *Renderer) RenderConnectionPoints(buf *CellBuffer, shape *model.Shape, hover int) {
	if r == nil || buf == nil || shape == nil || shape.Hidden {
		return
	}
	fg := ColorConnectionPoint
	if model.ASCIIOnly() {
		fg = shape.FGColor
	}
	for i := range shape.Connections {
		x, y := shape.ConnectionPointWorldPos(i)
		if i == hover {
			buf.Set(x, y, Cell{Rune: RuneConnectionPointActive, FGColor: ColorSelected})
			continue
		}
		buf.Set(x, y, Cell{Rune: connectionPointRune(), FGColor: fg})
	}
}

// obstaclesOf returns the routing obstacles of a document: the bounds of every
// visible shape that connectors have to go around. A container marked
// PassThrough is left out, so a link between two of its members is not forced
// outside the group it belongs to.
func obstaclesOf(doc *model.Document) []connector.Rect {
	out := make([]connector.Rect, 0, len(doc.Shapes))
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden || s.PassThrough {
			continue
		}
		out = append(out, connector.Rect{X: s.X, Y: s.Y, W: s.Width, H: s.Height})
	}
	return out
}

// exitDir returns the direction a connector leaves the given connection point
// of a shape in. Points without an explicit side default to "away from the
// centre of the shape".
func exitDir(s *model.Shape, idx int) connector.Dir {
	if idx >= 0 && idx < len(s.Connections) {
		return connector.DirFromSide(int(s.Connections[idx].Side))
	}
	switch idx {
	case 0:
		return connector.DirUp
	case 1:
		return connector.DirRight
	case 2:
		return connector.DirDown
	case 3:
		return connector.DirLeft
	default:
		return connector.DirRight
	}
}

// routeStyleOf maps a connector's router onto a routing style.
func routeStyleOf(rt model.ConnectorRouter) connector.RouteStyle {
	if rt == model.RouterStaircase {
		return connector.RouteStaircase
	}
	return connector.RouteOrthogonal
}

// armMask is the set of neighbouring cells a line glyph connects to.
type armMask uint8

const (
	armUp armMask = 1 << iota
	armDown
	armLeft
	armRight
)

// glyphArms maps every box-drawing line and junction glyph — in the single,
// double, heavy and rounded families — to the neighbours it connects, so two
// glyphs sharing a cell can be merged into the glyph that connects to all of
// their neighbours. Glyphs that are not lines (arrowheads, text, dots) are
// absent: those cells are overwritten instead.
func glyphArms(rn rune) (armMask, bool) {
	switch rn {
	// Straight lines.
	case '─', '━', '═', '-', '|':
		if rn == '|' {
			return armUp | armDown, true
		}
		return armLeft | armRight, true
	case '│', '┃', '║':
		return armUp | armDown, true
	// Corners, including the rounded family used by the cylinder caps.
	case '┌', '┏', '╔', '╭':
		return armDown | armRight, true
	case '┐', '┓', '╗', '╮':
		return armDown | armLeft, true
	case '└', '┗', '╚', '╰':
		return armUp | armRight, true
	case '┘', '┛', '╝', '╯':
		return armUp | armLeft, true
	// Tees.
	case '├', '┣', '╠':
		return armUp | armDown | armRight, true
	case '┤', '┫', '╣':
		return armUp | armDown | armLeft, true
	case '┬', '┳', '╦':
		return armLeft | armRight | armDown, true
	case '┴', '┻', '╩':
		return armLeft | armRight | armUp, true
	case '┼', '╋', '╬':
		return armUp | armDown | armLeft | armRight, true
	case '+':
		return armUp | armDown | armLeft | armRight, true
	}
	return 0, false
}

// isDouble reports whether rn belongs to the double-line family, isHeavy the
// heavy-line one: the merged glyph keeps the heavier of its two sources' looks.
func isDouble(rn rune) bool {
	switch rn {
	case '═', '║', '╔', '╗', '╚', '╝', '╠', '╣', '╦', '╩', '╬':
		return true
	}
	return false
}

func isHeavy(rn rune) bool {
	switch rn {
	case '━', '┃', '┏', '┓', '┗', '┛', '┣', '┫', '┳', '┻', '╋':
		return true
	}
	return false
}

// glyphForArms returns the box-drawing glyph connecting the given arms in the
// requested weight family, and false when no glyph covers the set.
func glyphForArms(arms armMask, double, heavy bool) (rune, bool) {
	if model.ASCIIOnly() {
		return asciiJunctionGlyph(arms&armUp != 0, arms&armDown != 0, arms&armLeft != 0, arms&armRight != 0), true
	}
	table := map[armMask]rune{
		armLeft | armRight:                   '─',
		armUp | armDown:                      '│',
		armDown | armRight:                   '┌',
		armDown | armLeft:                    '┐',
		armUp | armRight:                     '└',
		armUp | armLeft:                      '┘',
		armUp | armDown | armRight:           '├',
		armUp | armDown | armLeft:            '┤',
		armLeft | armRight | armDown:         '┬',
		armLeft | armRight | armUp:           '┴',
		armUp | armDown | armLeft | armRight: '┼',
	}
	if double {
		table[armLeft|armRight] = '═'
		table[armUp|armDown] = '║'
		table[armDown|armRight] = '╔'
		table[armDown|armLeft] = '╗'
		table[armUp|armRight] = '╚'
		table[armUp|armLeft] = '╝'
		table[armUp|armDown|armRight] = '╠'
		table[armUp|armDown|armLeft] = '╣'
		table[armLeft|armRight|armDown] = '╦'
		table[armLeft|armRight|armUp] = '╩'
		table[armUp|armDown|armLeft|armRight] = '╬'
	} else if heavy {
		table[armLeft|armRight] = '━'
		table[armUp|armDown] = '┃'
		table[armDown|armRight] = '┏'
		table[armDown|armLeft] = '┓'
		table[armUp|armRight] = '┗'
		table[armUp|armLeft] = '┛'
		table[armUp|armDown|armRight] = '┣'
		table[armUp|armDown|armLeft] = '┫'
		table[armLeft|armRight|armDown] = '┳'
		table[armLeft|armRight|armUp] = '┻'
		table[armUp|armDown|armLeft|armRight] = '╋'
	}
	rn, ok := table[arms]
	return rn, ok
}

// mergeLineGlyphs combines the arms of a glyph already in a cell with the arms
// a connector brings to it into the single glyph connecting to all of their
// neighbours: a route meeting a box border becomes a tee, two routes crossing
// become a cross. It reports false when the existing glyph is not a line glyph,
// leaving the caller to overwrite.
func mergeLineGlyphs(existing rune, arms armMask) (rune, bool) {
	eg, ok := glyphArms(existing)
	if !ok {
		return 0, false
	}
	double := isDouble(existing)
	heavy := !double && isHeavy(existing)
	return glyphForArms(eg|arms, double, heavy)
}

// dedupeAdjacent removes consecutive duplicate points from a path so a verbatim
// route whose endpoints coincide with a waypoint does not draw a zero-length
// segment.
func dedupeAdjacent(path []connector.Pt) []connector.Pt {
	if len(path) == 0 {
		return nil
	}
	out := make([]connector.Pt, 0, len(path))
	out = append(out, path[0])
	for _, p := range path[1:] {
		if p != out[len(out)-1] {
			out = append(out, p)
		}
	}
	return out
}
