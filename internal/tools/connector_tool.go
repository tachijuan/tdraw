package tools

import (
	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
)

// ConnectorSnapRadius is how far the pointer may be from a connection point
// for the connector tool to grab it, measured in cells (Manhattan distance).
const ConnectorSnapRadius = 2

// ConnectorTool draws connectors between the connection points of two shapes.
//
// Pressing the button on (or near) a connection point starts a connector, and
// releasing it on another connection point finishes it. A press inside a shape
// body that is not near a point snaps to that shape's closest point, so a click
// anywhere on a box is enough to start a line.
//
// A shift+click (Alt+click works too) on or near a shape places an ad-hoc
// connection point exactly where the outline is nearest the click and starts a
// connector from it immediately, so one gesture adds the point and draws the
// line. In select mode a shift+click on an existing point marker removes it.
type ConnectorTool struct {
	drawing bool

	fromShapeID string
	fromPoint   int

	curX, curY int

	hoverShapeID string
	hoverPoint   int

	style      model.ConnectorStyle
	router     model.ConnectorRouter
	arrowEnd   bool
	arrowStart bool

	created   *model.Connector
	lastError string
}

// NewConnectorTool creates a connector tool that draws solid, end-arrowed
// orthogonal lines.
func NewConnectorTool() *ConnectorTool {
	return &ConnectorTool{
		style:    model.ConnectorSolid,
		router:   model.RouterOrthogonal,
		arrowEnd: true,
	}
}

// Name returns the display name of the tool.
func (t *ConnectorTool) Name() string { return "Connector" }

// Key returns the single-key shortcut for this tool.
func (t *ConnectorTool) Key() string { return "c" }

// CursorShape returns the cursor character for this tool.
func (t *ConnectorTool) CursorShape() rune { return '┼' }

// Activate makes the tool active.
func (t *ConnectorTool) Activate(doc *model.Document) { t.reset() }

// Deactivate cancels an in-progress connector.
func (t *ConnectorTool) Deactivate(doc *model.Document) { t.reset() }

// HandleKey processes a key press: "escape" cancels, "d" cycles the line style,
// "s" switches between orthogonal and staircase routing and "a" toggles the
// arrow head.
func (t *ConnectorTool) HandleKey(key string, doc *model.Document) Tool {
	switch key {
	case "escape", "esc":
		t.Cancel()
	case "d":
		t.CycleStyle()
	case "s":
		t.CycleRouter()
	case "a":
		t.arrowEnd = !t.arrowEnd
		if !t.arrowEnd && !t.arrowStart {
			// Never leave the line without any arrow head.
			t.arrowStart = true
		}
	}
	return nil
}

// HandleMouse starts, previews and finishes connectors.
func (t *ConnectorTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.trackHover(evt, doc)
	if evt.Button != 0 {
		return nil
	}
	switch evt.Type {
	case MousePress:
		if doc == nil {
			return nil
		}
		t.reset()
		// A modified press places an ad-hoc connection point on the shape's
		// outline nearest the click and starts the connector from it right
		// away, so one gesture adds the point and draws the line. Releasing
		// on another point finishes the connector as usual; a plain click on
		// the new point is rejected by finish as a same-point connector.
		if evt.Shift || evt.Alt {
			id, idx, ok := t.addPointAt(doc, evt.X, evt.Y)
			if !ok {
				t.lastError = "shift+click on a shape to add a connection point"
				return nil
			}
			t.drawing = true
			t.fromShapeID = id
			t.fromPoint = idx
			t.curX, t.curY = evt.X, evt.Y
			return nil
		}
		id, idx, ok := t.targetPoint(doc, evt.X, evt.Y)
		if !ok {
			t.lastError = "click a connection point (the dot on a shape edge)"
			return nil
		}
		t.drawing = true
		t.fromShapeID = id
		t.fromPoint = idx
		t.curX, t.curY = evt.X, evt.Y
	case MouseMove:
		if t.drawing {
			t.curX, t.curY = evt.X, evt.Y
		}
	case MouseRelease:
		if !t.drawing {
			return nil
		}
		t.curX, t.curY = evt.X, evt.Y
		t.finish(doc)
	}
	return nil
}

// IsDrawing reports whether a connector is being dragged.
func (t *ConnectorTool) IsDrawing() bool { return t.drawing }

// PreviewPath returns the route of the connector being dragged, or nil when no
// drag is in progress. The returned points are in world coordinates.
func (t *ConnectorTool) PreviewPath(doc *model.Document) []connector.Pt {
	if !t.drawing || doc == nil {
		return nil
	}
	from := doc.GetShape(t.fromShapeID)
	if from == nil {
		return nil
	}
	fx, fy := from.ConnectionPointWorldPos(t.fromPoint)
	to := connector.Pt{X: t.curX, Y: t.curY}
	return connector.RouteDirs(
		connector.Pt{X: fx, Y: fy},
		to,
		exitDirOf(from, t.fromPoint),
		arrivalDir(connector.Pt{X: fx, Y: fy}, to),
		obstaclesOf(doc),
		routeStyleOf(t.router),
	)
}

// TakeCreated returns the connector created by the last drag and clears it, so
// a caller can inspect it exactly once.
func (t *ConnectorTool) TakeCreated() *model.Connector {
	c := t.created
	t.created = nil
	return c
}

// Cancel drops the connector being dragged.
func (t *ConnectorTool) Cancel() {
	t.drawing = false
	t.fromShapeID = ""
	t.fromPoint = 0
	t.lastError = ""
}

// Hover returns the connection point under the pointer and whether there is
// one. The application uses it to highlight grabbable points.
func (t *ConnectorTool) Hover() (shapeID string, point int, ok bool) {
	if t.hoverShapeID == "" {
		return "", 0, false
	}
	return t.hoverShapeID, t.hoverPoint, true
}

// Style returns the line style new connectors use.
func (t *ConnectorTool) Style() model.ConnectorStyle { return t.style }

// SetStyle sets the line style of new connectors.
func (t *ConnectorTool) SetStyle(s model.ConnectorStyle) { t.style = s }

// CycleStyle rotates the line style and returns the new value.
func (t *ConnectorTool) CycleStyle() model.ConnectorStyle {
	switch t.style {
	case model.ConnectorSolid:
		t.style = model.ConnectorDashed
	case model.ConnectorDashed:
		t.style = model.ConnectorDotted
	default:
		t.style = model.ConnectorSolid
	}
	return t.style
}

// Router returns the routing style new connectors use.
func (t *ConnectorTool) Router() model.ConnectorRouter { return t.router }

// SetRouter sets the routing style of new connectors.
func (t *ConnectorTool) SetRouter(r model.ConnectorRouter) { t.router = r }

// CycleRouter switches between orthogonal and staircase routing.
func (t *ConnectorTool) CycleRouter() model.ConnectorRouter {
	if t.router == model.RouterOrthogonal {
		t.router = model.RouterStaircase
	} else {
		t.router = model.RouterOrthogonal
	}
	return t.router
}

// Arrows returns the arrow heads new connectors get.
func (t *ConnectorTool) Arrows() (start, end bool) { return t.arrowStart, t.arrowEnd }

// SetArrows sets the arrow heads of new connectors.
func (t *ConnectorTool) SetArrows(start, end bool) {
	t.arrowStart, t.arrowEnd = start, end
}

// LastError returns the message of the most recent failed operation.
func (t *ConnectorTool) LastError() string { return t.lastError }

// finish completes the drag: a connection point under the release position
// creates the connector, anything else cancels it.
func (t *ConnectorTool) finish(doc *model.Document) {
	fromShape, fromPoint := t.fromShapeID, t.fromPoint
	t.drawing = false
	if doc == nil {
		t.fromShapeID = ""
		return
	}
	toShape, toPoint, ok := t.targetPoint(doc, t.curX, t.curY)
	if !ok {
		t.lastError = "release on a connection point to finish the connector"
		t.fromShapeID = ""
		return
	}
	if toShape == fromShape && toPoint == fromPoint {
		t.lastError = "a connector needs two different connection points"
		t.fromShapeID = ""
		return
	}
	c := model.NewConnector(fromShape, fromPoint, toShape, toPoint)
	c.Style = t.style
	c.Router = t.router
	c.ArrowEnd = t.arrowEnd
	c.ArrowStart = t.arrowStart
	doc.AddConnector(c)
	t.created = c
	t.fromShapeID = ""
	t.lastError = ""
}

// addPointAt places an ad-hoc connection point on the outline of the topmost
// shape within reach of (x, y) and returns its shape and index. The position
// snaps onto the shape's drawn border (see Shape.SnapConnectionPoint), so a
// click a cell or two off an edge still lands the point on the outline. When
// the snapped position coincides with an existing point, that point is
// returned instead and nothing is appended, so repeated shift+clicks on the
// same spot do not stack duplicates. It reports false when no shape is within
// ConnectorSnapRadius of the click.
func (t *ConnectorTool) addPointAt(doc *model.Document, x, y int) (string, int, bool) {
	if doc == nil {
		return "", 0, false
	}
	var target *model.Shape
	bestZ := 0
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		if _, ok := s.SnapConnectionPoint(x, y, ConnectorSnapRadius); !ok {
			continue
		}
		if target == nil || s.ZIndex >= bestZ {
			target, bestZ = s, s.ZIndex
		}
	}
	if target == nil {
		return "", 0, false
	}
	cp, _ := target.SnapConnectionPoint(x, y, ConnectorSnapRadius)
	// Reuse an existing point at the snapped position instead of appending a
	// duplicate: the click then simply grabs the point already there.
	sx, sy := target.X+cp.OffsetX, target.Y+cp.OffsetY
	for j := range target.Connections {
		if px, py := target.ConnectionPointWorldPos(j); px == sx && py == sy {
			return target.ID, j, true
		}
	}
	target.Connections = append(target.Connections, cp)
	doc.Dirty = true
	return target.ID, len(target.Connections) - 1, true
}

// targetPoint returns the connection point to grab at (x, y): the nearest one
// within ConnectorSnapRadius, or failing that the closest point of the shape
// under the pointer.
func (t *ConnectorTool) targetPoint(doc *model.Document, x, y int) (string, int, bool) {
	if doc == nil {
		return "", 0, false
	}
	if id, idx, ok := nearestConnectionPoint(doc, x, y); ok {
		return id, idx, true
	}
	if s := HitTest(doc, x, y); s != nil {
		return s.ID, closestPointOf(s, x, y), true
	}
	return "", 0, false
}

// trackHover records the connection point under the pointer, if any.
func (t *ConnectorTool) trackHover(evt MouseEvent, doc *model.Document) {
	if doc == nil {
		return
	}
	id, idx, ok := nearestConnectionPoint(doc, evt.X, evt.Y)
	if !ok {
		t.hoverShapeID, t.hoverPoint = "", 0
		return
	}
	t.hoverShapeID, t.hoverPoint = id, idx
}

func (t *ConnectorTool) reset() {
	t.drawing = false
	t.fromShapeID = ""
	t.fromPoint = 0
	t.created = nil
	t.lastError = ""
}

// nearestConnectionPoint returns the connection point closest to (x, y) that is
// within ConnectorSnapRadius cells. Ties go to the shape with the higher
// ZIndex and, among equal ZIndex values, to the shape added last.
func nearestConnectionPoint(doc *model.Document, x, y int) (string, int, bool) {
	if doc == nil {
		return "", 0, false
	}
	bestID := ""
	bestIdx := -1
	bestDist := -1
	bestZ := 0
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		// Hidden shapes have no visible connection points to grab.
		if s.Hidden || len(s.Connections) == 0 {
			continue
		}
		for j := range s.Connections {
			cx, cy := s.ConnectionPointWorldPos(j)
			d := manhattan(cx-x, cy-y)
			if d > ConnectorSnapRadius {
				continue
			}
			if bestID == "" || d < bestDist || (d == bestDist && s.ZIndex >= bestZ) {
				bestID, bestIdx, bestDist, bestZ = s.ID, j, d, s.ZIndex
			}
		}
	}
	return bestID, bestIdx, bestID != ""
}

// closestPointOf returns the index of the connection point of s nearest to
// (x, y), whatever the distance.
func closestPointOf(s *model.Shape, x, y int) int {
	bestIdx, bestDist := 0, -1
	for j := range s.Connections {
		cx, cy := s.ConnectionPointWorldPos(j)
		d := manhattan(cx-x, cy-y)
		if bestDist < 0 || d < bestDist {
			bestIdx, bestDist = j, d
		}
	}
	return bestIdx
}

func manhattan(dx, dy int) int {
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return dx + dy
}

// exitDirOf returns the direction a connector leaves the given connection
// point of a shape in.
func exitDirOf(s *model.Shape, idx int) connector.Dir {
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

// arrivalDir returns the direction a connector travelling from `from` to `to`
// is moving in when it reaches `to`.
func arrivalDir(from, to connector.Pt) connector.Dir {
	dx, dy := to.X-from.X, to.Y-from.Y
	if dx == 0 && dy == 0 {
		return connector.DirRight
	}
	if absDX(dx) >= absDX(dy) {
		if dx >= 0 {
			return connector.DirRight
		}
		return connector.DirLeft
	}
	if dy >= 0 {
		return connector.DirDown
	}
	return connector.DirUp
}

func absDX(v int) int {
	if v < 0 {
		return -v
	}
	return v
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

// routeStyleOf maps a connector router onto a routing style.
func routeStyleOf(r model.ConnectorRouter) connector.RouteStyle {
	if r == model.RouterStaircase {
		return connector.RouteStaircase
	}
	return connector.RouteOrthogonal
}
