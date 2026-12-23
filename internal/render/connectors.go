package render

import (
	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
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

// arrowHead returns the arrow glyph pointing along d.
func arrowHead(d connector.Dir) rune {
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

// RenderConnectors draws every connector of the document on top of the shapes.
//
// Routes are computed from the current shape positions, so a connector
// follows its shapes as soon as they move: nothing is cached between frames.
func (r *Renderer) RenderConnectors(buf *CellBuffer, doc *model.Document) {
	if r == nil || buf == nil || doc == nil {
		return
	}
	for i := range doc.Connectors {
		r.RenderConnector(buf, &doc.Connectors[i], doc)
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
	fromShape := doc.GetShape(conn.FromShape)
	toShape := doc.GetShape(conn.ToShape)
	if fromShape == nil || toShape == nil {
		return
	}

	fx, fy := fromShape.ConnectionPointWorldPos(conn.FromPoint)
	tx, ty := toShape.ConnectionPointWorldPos(conn.ToPoint)
	fromDir := exitDir(fromShape, conn.FromPoint)
	toDir := exitDir(toShape, conn.ToPoint)

	path := connector.RouteDirs(
		connector.Pt{fx, fy},
		connector.Pt{tx, ty},
		fromDir, toDir,
		obstaclesOf(doc),
		routeStyleOf(conn.Style),
	)
	fg := ""
	if fromShape.FGColor != "" {
		fg = fromShape.FGColor
	}
	r.RenderConnectorPath(buf, path, conn.Style, conn.ArrowStart, conn.ArrowEnd, fg)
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

	onPath := make(map[connector.Pt]bool, len(path))
	for _, p := range path {
		onPath[p] = true
	}

	// Diagonal steps are drawn with a slash instead of a box glyph.
	diag := make(map[connector.Pt]rune, len(path))
	for _, seg := range connector.Segments(path) {
		if rn, ok := diagonalGlyph(seg); ok {
			diag[seg.From] = rn
		}
	}

	for i, p := range path {
		if !keepSegment(i, len(path), style) && i != 0 && i != len(path)-1 {
			continue
		}
		buf.Set(p.X, p.Y, Cell{Rune: connectorGlyph(p, onPath, diag[p]), FGColor: fg})
	}

	if arrowEnd {
		r.drawArrowHead(buf, path[len(path)-1], connector.Pt{path[len(path)-2].X - path[len(path)-1].X, path[len(path)-2].Y - path[len(path)-1].Y}, fg)
	}
	if arrowStart {
		r.drawArrowHead(buf, path[0], connector.Pt{path[1].X - path[0].X, path[1].Y - path[0].Y}, fg)
	}
}

// drawArrowHead replaces the cell at p with an arrowhead pointing along d.
func (r *Renderer) drawArrowHead(buf *CellBuffer, p, d connector.Pt, fg string) {
	var dir connector.Dir
	switch {
	case d.X > 0:
		dir = connector.DirRight
	case d.X < 0:
		dir = connector.DirLeft
	case d.Y > 0:
		dir = connector.DirDown
	case d.Y < 0:
		dir = connector.DirUp
	default:
		return
	}
	buf.Set(p.X, p.Y, Cell{Rune: arrowHead(dir), FGColor: fg})
}

// keepSegment reports whether the i-th cell of a line of n cells is drawn for
// the given style. Dashed lines alternate, dotted lines keep one cell in three.
func keepSegment(i, n int, style model.ConnectorStyle) bool {
	switch style {
	case model.ConnectorDashed:
		return i%2 == 0
	case model.ConnectorDotted:
		return i%3 == 0
	default:
		return true
	}
}

// diagonalGlyph returns the slash for a diagonal segment, and false when the
// segment is not diagonal.
func diagonalGlyph(seg connector.Seg) (rune, bool) {
	dx := seg.To.X - seg.From.X
	dy := seg.To.Y - seg.From.Y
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
	up := onPath[connector.Pt{p.X, p.Y - 1}]
	down := onPath[connector.Pt{p.X, p.Y + 1}]
	left := onPath[connector.Pt{p.X - 1, p.Y}]
	right := onPath[connector.Pt{p.X + 1, p.Y}]
	return junctionGlyph(up, down, left, right)
}

// junctionGlyph maps the set of neighbouring path cells to a box-drawing rune.
func junctionGlyph(up, down, left, right bool) rune {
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
	case up || down || left || right:
		return '·'
	default:
		return '·'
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
		buf.Set(x, y, Cell{Rune: RuneConnectionPoint, FGColor: ColorConnectionPoint})
	}
}

// obstaclesOf returns the routing obstacles of a document: the bounds of every
// visible shape.
func obstaclesOf(doc *model.Document) []connector.Rect {
	out := make([]connector.Rect, 0, len(doc.Shapes))
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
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

// routeStyleOf maps a connector line style onto a routing style. Dashed and
// dotted lines are still routed orthogonally; only an explicitly styled
// connector can ask for a staircase.
func routeStyleOf(s model.ConnectorStyle) connector.RouteStyle {
	if s == model.ConnectorDotted {
		return connector.RouteStaircase
	}
	return connector.RouteOrthogonal
}

