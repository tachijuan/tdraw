package render

import (
	"strings"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
	"github.com/mattn/go-runewidth"
)

// Colors used by connector rendering. Values are ANSI 256-color indices.
const (
	// ColorConnector is the default line color of a connector.
	ColorConnector = "33"
	// ColorConnectionPoint marks an available connection point.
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
func (r *Renderer) RenderConnector(buf *CellBuffer, conn *model.Connector, doc *model.Document) {
	if r == nil || buf == nil || conn == nil || doc == nil {
		return
	}
	path := ConnectorPath(conn, doc)
	if path == nil {
		return
	}
	fg := ""
	if fromShape := doc.GetShape(conn.FromShape); fromShape != nil && fromShape.FGColor != "" {
		fg = fromShape.FGColor
	}
	r.RenderConnectorPath(buf, path, conn.Style, conn.ArrowStart, conn.ArrowEnd, fg)
	if conn.Label != "" {
		r.renderConnectorLabel(buf, path, conn.Label, fg)
	}
}

// labelRows is the number of blank rows left between a connector and its label.
const labelRows = 1

// renderConnectorLabel draws a connector's label centred over the middle of its
// route, on the rows just above the line.
//
// The label is drawn over whatever else is there: a connector has no space of
// its own to put text in, and a diagram that labels its links needs the text
// more than it needs an empty row. Placing it above the line keeps the line
// readable, which matters for a sequence diagram where the arrow is the point.
func (r *Renderer) renderConnectorLabel(buf *CellBuffer, path []connector.Pt, label, fg string) {
	cells, _ := expandPath(path)
	if len(cells) < 2 {
		return
	}
	if fg == "" {
		fg = ColorConnector
	}
	mid := cells[len(cells)/2]
	lines := strings.Split(label, "\n")
	// The last line sits just above the connector and the rest stack upwards,
	// so a multi-line label still reads top to bottom.
	for i, line := range lines {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			continue
		}
		y := mid.Y - labelRows - (len(lines) - 1 - i)
		startX := mid.X - runewidth.StringWidth(line)/2
		for j, rn := range []rune(line) {
			buf.Set(startX+j, y, Cell{Rune: rn, FGColor: fg})
		}
	}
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

	return connector.RouteVia(
		connector.Pt{X: fx, Y: fy},
		waypoints,
		connector.Pt{X: tx, Y: ty},
		fromDir, toDir,
		obstaclesOf(doc),
		routeStyleOf(conn.Router),
	)
}

// RenderConnectorPath draws an already-computed route.
//
// The path is drawn cell by cell: orthogonal cells pick the box-drawing glyph
// matching their neighbours, diagonal cells draw "/" or "\". Dashed and dotted
// styles blank out part of the line; the two endpoints are always kept so an
// arrowhead stays attached to the shape it points at.
func (r *Renderer) RenderConnectorPath(buf *CellBuffer, path []connector.Pt, style model.ConnectorStyle, arrowStart, arrowEnd bool, fg string) {
	if r == nil || buf == nil || len(path) < 2 {
		return
	}
	if fg == "" {
		fg = ColorConnector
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
	onPath := make(map[connector.Pt]bool, len(cells))
	for _, p := range cells {
		onPath[p] = true
	}

	last := len(cells) - 1
	for i, p := range cells {
		// Dashed and dotted lines skip cells, but the two ends always stay so
		// the line stays attached to its shapes and its arrowheads.
		if i != 0 && i != last && !keepCell(i, last, style) {
			continue
		}
		buf.Set(p.X, p.Y, Cell{Rune: connectorGlyph(p, onPath, diag[p]), FGColor: fg})
	}

	if arrowEnd {
		// The head points the way the connector is travelling.
		r.drawArrowHead(buf, cells[last], connector.Pt{X: cells[last].X - cells[last-1].X, Y: cells[last].Y - cells[last-1].Y}, fg)
	}
	if arrowStart {
		// The head at the start points back out of the line.
		r.drawArrowHead(buf, cells[0], connector.Pt{X: cells[0].X - cells[1].X, Y: cells[0].Y - cells[1].Y}, fg)
	}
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
		if rn, isDiag := diagonalGlyph(dx, dy); isDiag {
			diag[a] = rn
			diag[b] = rn
		}
		x, y := a.X, a.Y
		for x != b.X || y != b.Y {
			x += sign(dx)
			y += sign(dy)
			cells = append(cells, connector.Pt{X: x, Y: y})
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
// or a pure-ASCII equivalent when ASCII-only mode is active.
func junctionGlyph(up, down, left, right bool) rune {
	if model.ASCIIOnly() {
		return asciiJunctionGlyph(up, down, left, right)
	}
	switch {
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
	case up && down && right:
		return '├'
	case up && down && left:
		return '┤'
	case left && right && down:
		return '┬'
	case left && right && up:
		return '┴'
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
func (r *Renderer) RenderConnectionPoints(buf *CellBuffer, shape *model.Shape, hover int) {
	if r == nil || buf == nil || shape == nil || shape.Hidden {
		return
	}
	for i := range shape.Connections {
		x, y := shape.ConnectionPointWorldPos(i)
		if i == hover {
			buf.Set(x, y, Cell{Rune: RuneConnectionPointActive, FGColor: ColorSelected})
			continue
		}
		buf.Set(x, y, Cell{Rune: connectionPointRune(), FGColor: ColorConnectionPoint})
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
