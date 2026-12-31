package tools

import (
	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// MinResizeSize is the smallest a shape may be resized to. Two cells is the
// minimum that still draws four distinct border corners.
const MinResizeSize = 2

// connectorDragKind identifies what part of a connector is being dragged.
type connectorDragKind int

const (
	connDragNone     connectorDragKind = iota
	connDragEndpoint                   // re-attach an endpoint to another connection point
	connDragWaypoint                   // re-route through a dragged corner
)

// SelectTool selects, moves, resizes, groups, and deletes shapes, and selects,
// re-attaches, re-routes, and deletes connectors.
type SelectTool struct {
	doc         *model.Document
	selectedIDs []string // ordered list of selected shape IDs
	// selectedConnectorIDs is the ordered list of selected connector IDs. A
	// lasso can collect several of them at once (see finishDragSelect), while
	// the grab handles — endpoints and corners — the connector inspector and
	// the status line act on the FIRST one only, the primary: reshaping a
	// whole marquee of lines at once has no meaningful gesture yet.
	selectedConnectorIDs []string
	focusMode            bool

	// lassoed reports whether the current selection was made by a marquee
	// (drag-select) gesture: finishDragSelect raises it, and every other way
	// the selection changes — a click on a shape, a shift+click toggle, a
	// connector press, the setters the hand-off and the paste go through,
	// Esc — clears it. The app draws the animated marching-ants box around
	// lasso selections only (see armMarchingAnts in cmd/tdraw); a plain
	// click highlights its selection without one.
	lassoed bool

	dragging bool
	lastX    int
	lastY    int
	moved    bool

	// drag-select rectangle (in world coords)
	selecting bool
	selStartX int
	selStartY int
	selEndX   int
	selEndY   int

	// resize drag state (bottom-right corner handle)
	resizing     bool
	resizeID     string
	resizeStartX int
	resizeStartY int
	resizeStartW int
	resizeStartH int

	// connector selection and dragging
	selectedConnector string
	connDrag          connectorDragKind
	connDragID        string
	connDragEndpoint  int // 0 = from, 1 = to (for connDragEndpoint)
	connDragWP        int // index of the waypoint being moved
	connDragSnapX     int // preview snap position for endpoint drags
	connDragSnapY     int
	connDragSnapOK    bool
	connDragCurX      int // raw cursor position during endpoint drags
	connDragCurY      int

	// fcv is the canvas whose freehand layer the lasso picks up: cells inside
	// a drag-select rectangle become one drawing object (see drawing.go). The
	// application binds it with SetCanvas; nil means strokes stay on the canvas.
	fcv *canvas.Canvas
}

// NewSelectTool creates a select tool.
func NewSelectTool() *SelectTool {
	return &SelectTool{}
}

// Name returns the display name of the tool.
func (t *SelectTool) Name() string { return "Select" }

// Key returns the single-key shortcut for this tool.
func (t *SelectTool) Key() string { return "v" }

// CursorShape returns the cursor character for this tool.
func (t *SelectTool) CursorShape() rune { return '*' }

// Activate makes the tool active.
func (t *SelectTool) Activate(doc *model.Document) {
	t.doc = doc
	t.dragging = false
	t.selecting = false
}

// Deactivate drops any in-progress drag but keeps the selection.
func (t *SelectTool) Deactivate(doc *model.Document) {
	t.doc = doc
	t.dragging = false
	t.selecting = false
}

// HandleKey processes a key press.
func (t *SelectTool) HandleKey(key string, doc *model.Document) Tool {
	t.doc = doc
	switch key {
	case "delete", "backspace":
		t.deleteSelected()
	case "escape":
		t.selectedConnectorIDs = nil
		t.selectedIDs = nil
		t.lassoed = false
	// Real terminals report Shift+letter for printable keys as the shifted
	// rune itself ("G"), not "shift+g", so both forms are accepted.
	case "shift+g", "G":
		t.groupSelected(doc)
	case "shift+u", "U":
		t.ungroupSelected(doc)
	case "f", "shift+f", "F":
		t.toggleFocusMode(doc)
	case "]":
		t.BringToFront(doc)
	case "[":
		t.SendToBack(doc)
	case "b":
		t.cycleBorderSelected(doc)
	case "h":
		t.toggleShadowSelected(doc)
	case "a":
		t.cycleArrowsSelected(doc)
	case "left":
		t.nudgeSelected(doc, -1, 0)
	case "right":
		t.nudgeSelected(doc, 1, 0)
	case "up":
		t.nudgeSelected(doc, 0, -1)
	case "down":
		t.nudgeSelected(doc, 0, 1)
	}
	return nil
}

// HandleMouse processes a mouse event.
func (t *SelectTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.doc = doc
	switch evt.Type {
	case MousePress:
		if evt.Button != 0 {
			return nil
		}
		t.dragging = false
		t.moved = false
		t.selecting = false
		t.resizing = false
		t.connDrag = connDragNone

		// Modified click (Shift, or Alt): a click exactly on a connection
		// point marker removes that point — and the connectors attached to
		// it — instead of toggling anything; anywhere else it toggles the
		// shape in or out of the selection.
		if isShiftClick(evt) {
			if id, idx, ok := pointMarkerAt(doc, evt.X, evt.Y); ok {
				doc.RemoveConnectionPoint(id, idx)
				return nil
			}
			s := HitTest(doc, evt.X, evt.Y)
			if s != nil {
				t.toggleSelected(s.ID)
				// The toggle is a click-made selection change: the lasso's box
				// does not survive it.
				t.lassoed = false
			}
			return nil
		}

		// A click on the resize handle of the selected shape resizes instead of
		// moving. The handle is drawn at the bottom-right corner.
		if s := t.Selected(doc); s != nil && onResizeHandle(s, evt.X, evt.Y) {
			t.resizing = true
			t.resizeID = s.ID
			t.resizeStartX, t.resizeStartY = evt.X, evt.Y
			t.resizeStartW, t.resizeStartH = s.Width, s.Height
			return nil
		}

		// An endpoint of the selected connector takes priority over shapes:
		// endpoints sit on shape borders, so the shape hit test would
		// otherwise swallow the grab. Dragging it re-attaches the endpoint.
		// A corner of the drawn route takes the same priority — every corner
		// is a grab handle while the connector is selected, even where a
		// shape covers the bend — and dragging it reshapes the route.
		if sel := t.GetConnector(doc); sel != nil {
			if ep, ok := endpointAt(doc, sel, evt.X, evt.Y); ok {
				t.connDrag = connDragEndpoint
				t.connDragID = sel.ID
				t.connDragEndpoint = ep
				t.connDragSnapX, t.connDragSnapY = evt.X, evt.Y
				t.connDragSnapOK = true
				t.connDragCurX, t.connDragCurY = evt.X, evt.Y
				return nil
			}
			if g, ok := cornerAt(doc, sel, evt.X, evt.Y); ok {
				t.beginCornerDrag(doc, sel, g)
				return nil
			}
		}

		s := HitTest(doc, evt.X, evt.Y)
		if s == nil {
			// No shape: try connector interactions before falling back to a
			// drag-select rectangle.
			if t.handleConnectorPress(evt, doc) {
				return nil
			}
			// Start drag-select rectangle. The previous selection — and with it
			// its lasso origin — is dropped here; a marquee that completes over
			// shapes raises the flag again (see finishDragSelect).
			t.selectedIDs = nil
			t.selectedConnectorIDs = nil
			t.lassoed = false
			t.selecting = true
			t.selStartX, t.selStartY = evt.X, evt.Y
			t.selEndX, t.selEndY = evt.X, evt.Y
			return nil
		}

		// Clicking a shape selects it — expanding to the whole group when it is a
		// member of one, so clicking any group member selects every member (as in
		// Visio and Monodraw). An already-selected shape keeps the selection so a
		// click-and-drag moves the whole selection, but a group that is only
		// PARTLY selected is completed first: the group is the object, and a
		// half-selected one would otherwise move on its own and draw a box around
		// less than what it is.
		if !t.isSelected(s.ID) {
			t.selectedIDs = t.selectionFor(doc, s)
			t.selectedConnectorIDs = nil
			// A click-made selection never carries the lasso's animated box.
			t.lassoed = false
		} else {
			before := len(t.selectedIDs)
			t.selectedIDs = t.expandToGroups(doc, t.selectedIDs)
			// A click that completes a PARTLY selected group changes the
			// selection, and with it the box's lasso origin; a click that
			// leaves an intact selection untouched — the click-and-drag-to-move
			// case — keeps the lasso's box marching.
			if len(t.selectedIDs) != before {
				t.lassoed = false
			}
		}
		t.dragging = true
		t.lastX, t.lastY = evt.X, evt.Y

	case MouseMove:
		if t.selecting {
			t.selEndX, t.selEndY = evt.X, evt.Y
			return nil
		}
		if t.connDrag != connDragNone && doc != nil {
			t.updateConnectorDrag(evt.X, evt.Y, doc)
			t.moved = true
			return nil
		}
		if t.resizing && doc != nil {
			s := doc.GetShape(t.resizeID)
			if s == nil {
				t.resizing = false
				return nil
			}
			w := t.resizeStartW + (evt.X - t.resizeStartX)
			h := t.resizeStartH + (evt.Y - t.resizeStartY)
			if w < MinResizeSize {
				w = MinResizeSize
			}
			if h < MinResizeSize {
				h = MinResizeSize
			}
			s.ResizeTo(w, h)
			doc.Dirty = true
			t.moved = true
			return nil
		}
		if !t.dragging || len(t.selectedIDs) == 0 || doc == nil {
			return nil
		}
		dx, dy := evt.X-t.lastX, evt.Y-t.lastY
		if dx == 0 && dy == 0 {
			return nil
		}
		t.moveSelection(doc, dx, dy)
		t.lastX, t.lastY = evt.X, evt.Y
		t.moved = true

	case MouseRelease:
		if t.selecting {
			t.selEndX, t.selEndY = evt.X, evt.Y
			t.finishDragSelect(doc)
		}
		if t.connDrag != connDragNone {
			t.finishConnectorDrag(doc)
		}
		t.dragging = false
		t.selecting = false
		t.resizing = false
		t.connDrag = connDragNone
	}
	return nil
}

// handleConnectorPress tries a connector interaction at the event position:
// dragging an endpoint of an already-selected connector, moving a waypoint of
// it, or selecting the connector under the pointer. The corners of a selected
// connector's drawn route never reach here — the press handler grabs them with
// priority over the shape hit test (see cornerAt) — so the waypoint check
// below only serves grabs a couple of cells off a stored waypoint's cell. A
// single click on the bare line only selects the connector; a DOUBLE-click on
// it adds a waypoint at the click position and starts dragging that new corner
// immediately. It reports whether one matched.
func (t *SelectTool) handleConnectorPress(evt MouseEvent, doc *model.Document) bool {
	if doc == nil {
		return false
	}
	x, y := evt.X, evt.Y
	sel := t.GetConnector(doc)
	if sel != nil {
		// Endpoint of the selected connector?
		if ep, ok := endpointAt(doc, sel, x, y); ok {
			t.connDrag = connDragEndpoint
			t.connDragID = sel.ID
			t.connDragEndpoint = ep
			t.connDragSnapX, t.connDragSnapY = x, y
			t.connDragSnapOK = true
			t.connDragCurX, t.connDragCurY = x, y
			return true
		}
		// A waypoint of the selected connector?
		if wi := waypointAt(sel, x, y); wi >= 0 {
			t.connDrag = connDragWaypoint
			t.connDragID = sel.ID
			t.connDragWP = wi
			return true
		}
	}
	// Select any connector whose path passes near (x, y). A click on one line
	// replaces the selection — a lasso's set of lines included — because the
	// handles that follow the click act on a single connector.
	if id := connectorAt(doc, x, y); id != "" {
		t.selectedIDs = nil
		t.selectedConnectorIDs = []string{id}
		// A click-made selection: the lasso's box does not survive it.
		t.lassoed = false
		sel := doc.GetConnector(id)
		if sel != nil {
			// If the press was on an endpoint, start re-attaching immediately.
			if ep, ok := endpointAt(doc, sel, x, y); ok {
				t.connDrag = connDragEndpoint
				t.connDragID = id
				t.connDragEndpoint = ep
				t.connDragSnapX, t.connDragSnapY = x, y
				t.connDragSnapOK = true
				t.connDragCurX, t.connDragCurY = x, y
				return true
			}
			if wi := waypointAt(sel, x, y); wi >= 0 {
				t.connDrag = connDragWaypoint
				t.connDragID = id
				t.connDragWP = wi
				return true
			}
			// A press on the bare line selects the connector and nothing
			// more; only a double-click adds a waypoint. Creating one on
			// every single press made the line "split" under the pointer
			// and the new corner swallowed the next grab.
			if evt.Double {
				sel.Waypoints = append(sel.Waypoints, model.Point{X: x, Y: y})
				t.connDrag = connDragWaypoint
				t.connDragID = id
				t.connDragWP = len(sel.Waypoints) - 1
				doc.Dirty = true
			}
		}
		return true
	}
	return false
}

// updateConnectorDrag tracks an in-progress connector drag.
func (t *SelectTool) updateConnectorDrag(x, y int, doc *model.Document) {
	sel := doc.GetConnector(t.connDragID)
	if sel == nil {
		t.connDrag = connDragNone
		return
	}
	switch t.connDrag {
	case connDragEndpoint:
		// Track the raw cursor so the live preview route can follow it when
		// no snap target is available.
		t.connDragCurX, t.connDragCurY = x, y
		// Preview the connection point the endpoint would snap to.
		id, point := nearestConnectionPointTo(doc, x, y, connectorSnapRadius)
		s := doc.GetShape(id)
		if id == "" || s == nil {
			t.connDragSnapOK = false
			t.connDragSnapX, t.connDragSnapY = x, y
			break
		}
		t.connDragSnapX, t.connDragSnapY = s.ConnectionPointWorldPos(point)
		t.connDragSnapOK = true
	case connDragWaypoint:
		// The dragged corner always exists: waypoint drags name an existing
		// index, a double-click on the bare line appends the new waypoint up
		// front (see handleConnectorPress), and a corner drag captures a
		// computed bend into the list on the press (see beginCornerDrag).
		// Motions only move it.
		for len(sel.Waypoints) <= t.connDragWP {
			sel.Waypoints = append(sel.Waypoints, model.Point{})
		}
		sel.Waypoints[t.connDragWP] = model.Point{X: x, Y: y}
		doc.Dirty = true
	}
}

// finishConnectorDrag commits an in-progress connector drag.
func (t *SelectTool) finishConnectorDrag(doc *model.Document) {
	sel := doc.GetConnector(t.connDragID)
	if sel == nil {
		return
	}
	switch t.connDrag {
	case connDragEndpoint:
		if t.connDragSnapOK {
			shapeID, point := nearestConnectionPointTo(doc, t.connDragSnapX, t.connDragSnapY, connectorSnapRadius)
			if shapeID != "" {
				if t.connDragEndpoint == 0 {
					sel.FromShape, sel.FromPoint = shapeID, point
				} else {
					sel.ToShape, sel.ToPoint = shapeID, point
				}
				// The manual route no longer applies once endpoints move.
				sel.Waypoints = nil
				doc.Dirty = true
			}
		}
	case connDragWaypoint:
		// Waypoints were updated live during the drag; drop trailing
		// duplicates if the drag created extra empty entries.
		wps := sel.Waypoints[:0]
		for _, wp := range sel.Waypoints {
			if wp.X != 0 || wp.Y != 0 || len(wps) == 0 {
				wps = append(wps, wp)
			}
		}
		sel.Waypoints = wps
		doc.Dirty = true
	}
}

// connectorSnapRadius is how close a dropped endpoint must be to a connection
// point to re-attach (Manhattan distance).
const connectorSnapRadius = 3

// GetConnector returns the PRIMARY selected connector — the first of the
// selection — or nil. Everything that acts on one connector at a time (the grab
// handles, the inspector, the arrow cycle) goes through it, so a marquee that
// collected several lines still has a single connector to reshape.
func (t *SelectTool) GetConnector(doc *model.Document) *model.Connector {
	if doc == nil || len(t.selectedConnectorIDs) == 0 {
		return nil
	}
	return doc.GetConnector(t.selectedConnectorIDs[0])
}

// SelectedConnectorID returns the primary selected connector's ID, or "".
func (t *SelectTool) SelectedConnectorID() string {
	if len(t.selectedConnectorIDs) == 0 {
		return ""
	}
	return t.selectedConnectorIDs[0]
}

// SelectedConnectorIDs returns every selected connector's ID, in selection
// order. The first entry is the primary; see GetConnector.
func (t *SelectTool) SelectedConnectorIDs() []string { return t.selectedConnectorIDs }

// SetSelectedConnector selects a connector by ID ("" clears the connector
// selection). A single connector replaces the whole selection, and selecting one
// clears the shape selection: the two gestures have always been exclusive, and
// the handles that follow a single-connector selection assume it.
func (t *SelectTool) SetSelectedConnector(id string) {
	if id == "" {
		t.selectedConnectorIDs = nil
		return
	}
	t.SetSelectedConnectorIDs([]string{id})
	t.selectedIDs = nil
}

// Lassoed reports whether the current selection was made by a marquee
// (drag-select) gesture rather than a click, a setter or a paste. The app
// draws the animated marching-ants box around lasso selections only; see the
// lassoed field.
func (t *SelectTool) Lassoed() bool { return t.lassoed }

// SetSelectedConnectorIDs replaces the connector selection with ids (an empty
// slice clears it), leaving the shape selection alone. Pasting uses it to hand
// the copies of a lassoed set of connectors to the select tool at once. Like
// SetSelectedIDs the slice is copied: the caller keeps ownership of it.
func (t *SelectTool) SetSelectedConnectorIDs(ids []string) {
	if len(ids) == 0 {
		t.selectedConnectorIDs = nil
		return
	}
	out := make([]string, len(ids))
	copy(out, ids)
	t.selectedConnectorIDs = out
	// A selection set through a setter — the connector hand-off, the paste —
	// is not a lasso: it carries no animated box.
	t.lassoed = false
}

// IsConnectorDragging reports whether a connector part is being dragged.
func (t *SelectTool) IsConnectorDragging() bool { return t.connDrag != connDragNone }

// ConnectorDragPreview returns the snap target of an endpoint drag, for
// highlighting during the drag.
func (t *SelectTool) ConnectorDragPreview() (x, y int, ok bool) {
	if t.connDrag != connDragEndpoint {
		return 0, 0, false
	}
	return t.connDragSnapX, t.connDragSnapY, t.connDragSnapOK
}

// ConnectorDragPreviewPath returns the live route to draw during an endpoint
// drag: a path from the fixed endpoint's connection point (the anchor) to the
// snapped connection point when one is available, or to the raw cursor
// position otherwise. It returns nil when no endpoint drag is in progress or
// the anchor shape is missing. The returned points are in world coordinates;
// any waypoints on the connector are ignored, since they no longer describe
// the route once an endpoint has moved.
func (t *SelectTool) ConnectorDragPreviewPath(doc *model.Document) []connector.Pt {
	if t.connDrag != connDragEndpoint || doc == nil {
		return nil
	}
	conn := doc.GetConnector(t.connDragID)
	if conn == nil {
		return nil
	}
	// The anchor is the endpoint that is NOT being dragged.
	anchorShapeID, anchorPoint := conn.ToShape, conn.ToPoint
	if t.connDragEndpoint == 1 {
		anchorShapeID, anchorPoint = conn.FromShape, conn.FromPoint
	}
	anchor := doc.GetShape(anchorShapeID)
	if anchor == nil {
		return nil
	}
	ax, ay := anchor.ConnectionPointWorldPos(anchorPoint)
	from := connector.Pt{X: ax, Y: ay}
	anchorDir := exitDirOf(anchor, anchorPoint)
	style := routeStyleOf(conn.Router)
	obstacles := obstaclesOf(doc)

	// Snapped: route to the connection point the endpoint would re-attach to,
	// so the preview matches the committed line's shape.
	if t.connDragSnapOK {
		if id, point := nearestConnectionPointTo(doc, t.connDragSnapX, t.connDragSnapY, connectorSnapRadius); id != "" {
			if s := doc.GetShape(id); s != nil {
				sx, sy := s.ConnectionPointWorldPos(point)
				to := connector.Pt{X: sx, Y: sy}
				return connector.RouteDirs(from, to, anchorDir, exitDirOf(s, point), obstacles, style)
			}
		}
	}
	// No snap target: follow the raw cursor.
	to := connector.Pt{X: t.connDragCurX, Y: t.connDragCurY}
	return connector.RouteDirs(from, to, anchorDir, arrivalDir(from, to), obstacles, style)
}

// deleteSelectedConnectors removes every selected connector from the document
// and clears the connector selection. A lasso that collected several lines
// deletes all of them: the selection is what the delete key acts on.
func (t *SelectTool) deleteSelectedConnectors(doc *model.Document) {
	if doc == nil {
		return
	}
	for _, id := range t.selectedConnectorIDs {
		doc.RemoveConnector(id)
	}
	t.selectedConnectorIDs = nil
}

// endpointAt reports which endpoint (0 = from, 1 = to) of conn is at (x, y).
func endpointAt(doc *model.Document, conn *model.Connector, x, y int) (int, bool) {
	if s := doc.GetShape(conn.FromShape); s != nil {
		px, py := s.ConnectionPointWorldPos(conn.FromPoint)
		if manhattan(px-x, py-y) <= 1 {
			return 0, true
		}
	}
	if s := doc.GetShape(conn.ToShape); s != nil {
		px, py := s.ConnectionPointWorldPos(conn.ToPoint)
		if manhattan(px-x, py-y) <= 1 {
			return 1, true
		}
	}
	return 0, false
}

// waypointAt returns the index of the waypoint of conn nearest to (x, y), or
// -1 when none is close enough.
func waypointAt(conn *model.Connector, x, y int) int {
	best, bestD := -1, connectorSnapRadius+1
	for i, wp := range conn.Waypoints {
		if d := manhattan(wp.X-x, wp.Y-y); d <= bestD {
			best, bestD = i, d
		}
	}
	return best
}

// cornerGrab describes a press on a corner of a connector's drawn route: the
// cell being dragged and how the drag reaches the connector's waypoint list.
type cornerGrab struct {
	// cell is the corner cell being dragged.
	cell connector.Pt
	// wp is the index of the stored waypoint that IS the corner, or -1 when
	// the corner is a router-computed bend that must be captured first (see
	// capture and at).
	wp int
	// capture lists the router-computed corners BEFORE cell along the route,
	// in route order, that must become waypoints for the drag to keep the
	// legs leading to cell in their shape once RouteVia re-anchors through
	// them; at is the waypoint index the first of them is inserted at. Both
	// are unused when wp >= 0.
	capture []connector.Pt
	at      int
}

// cornerAt identifies the grabbable corner of conn's drawn route at (x, y):
// the corner of the computed path nearest the press, within one cell — the
// same tolerance a selection click uses on the line. Corners are computed
// from the DRAWN route, so auto-routed connectors are reshaped too, not only
// the ones that already carry waypoints. A corner that coincides with a
// stored waypoint is reported by its index; a computed bend is reported with
// the corners that must be captured alongside it (see cornerGrab).
func cornerAt(doc *model.Document, conn *model.Connector, x, y int) (cornerGrab, bool) {
	path := render.ConnectorPath(conn, doc)
	indices := render.ConnectorCornerIndices(path)
	if len(indices) == 0 {
		return cornerGrab{}, false
	}
	best, bestD := -1, 2
	for _, i := range indices {
		if d := manhattan(path[i].X-x, path[i].Y-y); d <= bestD {
			best, bestD = i, d
		}
	}
	if best < 0 {
		return cornerGrab{}, false
	}
	corner := path[best]
	// A corner that is a stored waypoint drags that waypoint.
	for i, wp := range conn.Waypoints {
		if wp.X == corner.X && wp.Y == corner.Y {
			return cornerGrab{cell: corner, wp: i}, true
		}
	}
	// A computed bend: work out what the capture must store. The bend itself
	// goes in at the position its route order gives it — after every stored
	// waypoint the route passes before it — together with the computed
	// corners before it, so the legs leading to the bend keep their shape
	// instead of being re-routed around it.
	stored := func(p connector.Pt) bool {
		for _, wp := range conn.Waypoints {
			if wp.X == p.X && wp.Y == p.Y {
				return true
			}
		}
		return false
	}
	at := 0
	for i := 0; i < best && at < len(conn.Waypoints); i++ {
		if conn.Waypoints[at].X == path[i].X && conn.Waypoints[at].Y == path[i].Y {
			at++
		}
	}
	var capture []connector.Pt
	for _, i := range indices {
		if i >= best {
			break
		}
		if p := path[i]; !stored(p) {
			capture = append(capture, p)
		}
	}
	return cornerGrab{cell: corner, wp: -1, capture: capture, at: at}, true
}

// beginCornerDrag starts dragging a corner of the selected connector's drawn
// route. A corner that is already a stored waypoint is dragged by index; a
// router-computed bend is captured first — the bend, and the computed corners
// before it along the route so the legs leading to it keep their shape, are
// inserted into the waypoint list — and the drag then moves the stored corner
// like any waypoint drag. The capture happens on the press so the app's
// press-to-release transaction covers the insertions: one undo restores the
// route untouched. Auto-routed connectors keep Verbatim false — the capture
// stores waypoints, and the route is recomputed through them on every render
// and every load (ConnectorPath routes through Connector.Waypoints), so save
// and load stay consistent.
func (t *SelectTool) beginCornerDrag(doc *model.Document, sel *model.Connector, g cornerGrab) {
	t.connDragID = sel.ID
	if g.wp < 0 {
		wps := make([]model.Point, 0, len(sel.Waypoints)+len(g.capture)+1)
		wps = append(wps, sel.Waypoints[:g.at]...)
		for _, p := range g.capture {
			wps = append(wps, model.Point{X: p.X, Y: p.Y})
		}
		wps = append(wps, model.Point{X: g.cell.X, Y: g.cell.Y})
		wps = append(wps, sel.Waypoints[g.at:]...)
		sel.Waypoints = wps
		g.wp = g.at + len(g.capture)
		doc.Dirty = true
	}
	t.connDrag = connDragWaypoint
	t.connDragWP = g.wp
}

// connectorAt returns the ID of a connector whose routed path passes within
// one cell of (x, y), or "".
func connectorAt(doc *model.Document, x, y int) string {
	for i := range doc.Connectors {
		conn := &doc.Connectors[i]
		path := render.ConnectorPath(conn, doc)
		if nearConnectorPath(path, x, y) {
			return conn.ID
		}
	}
	return ""
}

// nearestConnectionPointTo returns the connection point nearest to (x, y)
// within maxDist (Manhattan), or ("", 0) when none is close.
func nearestConnectionPointTo(doc *model.Document, x, y int, maxDist int) (string, int) {
	bestID, bestPoint, bestD := "", 0, maxDist+1
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		for j := range s.Connections {
			px, py := s.ConnectionPointWorldPos(j)
			if d := manhattan(px-x, py-y); d < bestD {
				bestID, bestPoint, bestD = s.ID, j, d
			}
		}
	}
	return bestID, bestPoint
}

// nearestConnectionPointDistTo is nearestConnectionPointTo with the distance
// returned as well, for callers that need to verify the snap succeeded.
func nearestConnectionPointDistTo(doc *model.Document, x, y int, maxDist int) (string, int, int) {
	bestID, bestPoint, bestD := "", 0, maxDist+1
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		for j := range s.Connections {
			px, py := s.ConnectionPointWorldPos(j)
			if d := manhattan(px-x, py-y); d < bestD {
				bestID, bestPoint, bestD = s.ID, j, d
			}
		}
	}
	return bestID, bestPoint, bestD
}

// nearConnectorPath reports whether (x, y) lies on or adjacent to any segment
// of the routed path.
func nearConnectorPath(path []connector.Pt, x, y int) bool {
	for _, seg := range connector.Segments(path) {
		if nearSegment(seg.From, seg.To, x, y) {
			return true
		}
	}
	return false
}

// nearSegment reports whether (px, py) is within one cell of segment a-b.
// Every cell of the segment is walked and its 3x3 neighbourhood checked, so
// clicking one cell off a straight line still grabs it.
func nearSegment(a, b connector.Pt, px, py int) bool {
	x, y := a.X, a.Y
	for {
		if manhattan(x-px, y-py) <= 1 {
			return true
		}
		if x == b.X && y == b.Y {
			return false
		}
		// Step one cell towards b along the dominant axis; segments are
		// axis-aligned or 45-degree diagonals.
		if x != b.X {
			if x < b.X {
				x++
			} else {
				x--
			}
		}
		if y != b.Y {
			if y < b.Y {
				y++
			} else {
				y--
			}
		}
	}
}

// SelectedID returns the first selected shape's ID, or "".
func (t *SelectTool) SelectedID() string {
	if len(t.selectedIDs) == 0 {
		return ""
	}
	return t.selectedIDs[0]
}

// SetSelected selects a shape by ID ("" clears the selection).
func (t *SelectTool) SetSelected(id string) {
	if id == "" {
		t.selectedIDs = nil
	} else {
		t.selectedIDs = []string{id}
	}
	t.lassoed = false
}

// SelectedIDs returns all selected shape IDs.
func (t *SelectTool) SelectedIDs() []string { return t.selectedIDs }

// SetSelectedIDs replaces the shape selection with ids (an empty slice clears
// it). Pasting uses it to hand the whole pasted group to the select tool at
// once, so dragging any member moves the copy. The list is copied: the caller
// keeps ownership of its slice.
func (t *SelectTool) SetSelectedIDs(ids []string) {
	if len(ids) == 0 {
		t.selectedIDs = nil
		return
	}
	out := make([]string, len(ids))
	copy(out, ids)
	t.selectedIDs = out
	// The paste goes through here: a pasted group keeps the plain selection
	// highlight, not the lasso's animated box (see the lassoed field).
	t.lassoed = false
}

// SelectionBounds returns the world-space bounding box of all currently
// selected shapes as inclusive corners (x0, y0) top-left and (x1, y1)
// bottom-right. Shapes that no longer exist or are hidden are skipped. It
// reports false when the document is unknown or no selected shape remains,
// so callers can simply not draw a box around the selection.
func (t *SelectTool) SelectionBounds(doc *model.Document) (x0, y0, x1, y1 int, ok bool) {
	if doc == nil {
		doc = t.doc
	}
	if doc == nil {
		return 0, 0, 0, 0, false
	}
	for _, id := range t.selectedIDs {
		s := doc.GetShape(id)
		if s == nil || s.Hidden {
			continue
		}
		sx0, sy0 := s.X, s.Y
		sx1, sy1 := s.X+s.Width-1, s.Y+s.Height-1
		if !ok {
			x0, y0, x1, y1 = sx0, sy0, sx1, sy1
			ok = true
			continue
		}
		if sx0 < x0 {
			x0 = sx0
		}
		if sy0 < y0 {
			y0 = sy0
		}
		if sx1 > x1 {
			x1 = sx1
		}
		if sy1 > y1 {
			y1 = sy1
		}
	}
	return
}

// Selected returns the first selected shape from the given document.
func (t *SelectTool) Selected(doc *model.Document) *model.Shape {
	if doc == nil {
		doc = t.doc
	}
	if doc == nil || len(t.selectedIDs) == 0 {
		return nil
	}
	return doc.GetShape(t.selectedIDs[0])
}

// IsDragging reports whether a shape is currently being dragged.
func (t *SelectTool) IsDragging() bool { return t.dragging }

// IsResizing reports whether the selected shape is being resized.
func (t *SelectTool) IsResizing() bool { return t.resizing }

// IsSelecting reports whether a drag-select rectangle is in progress.
func (t *SelectTool) IsSelecting() bool { return t.selecting }

// SelectionRect returns the drag-select rectangle (min/max world coords).
func (t *SelectTool) SelectionRect() (x0, y0, x1, y1 int) {
	if !t.selecting {
		return 0, 0, 0, 0
	}
	x0, x1 = t.selStartX, t.selEndX
	y0, y1 = t.selStartY, t.selEndY
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	return
}

// FocusMode reports whether focus mode is active.
func (t *SelectTool) FocusMode() bool { return t.focusMode }

// DeleteSelected removes the selected shapes from the document.
func (t *SelectTool) DeleteSelected() { t.deleteSelected() }

// selectionFor returns the IDs a plain click on s should select. When s is a
// member of a group the document knows about, every member of that group is
// selected — clicking any member selects the whole group. When s is ungrouped
// (or its GroupID is stale, referencing a group the document does not know),
// only s is selected.
func (t *SelectTool) selectionFor(doc *model.Document, s *model.Shape) []string {
	if doc != nil && s.GroupID != "" {
		if members := doc.ShapesInGroup(s.GroupID); len(members) > 0 {
			ids := make([]string, len(members))
			for i, m := range members {
				ids[i] = m.ID
			}
			return ids
		}
	}
	return []string{s.ID}
}

// expandToGroups widens ids so that every group any of them belongs to is
// selected whole: a marquee that clips one member of a group selects all of its
// members, exactly as a click on that member does (selectionFor). Shapes that
// are already in the list are not duplicated, and the order the shapes arrived
// in is kept, with each group's other members appended after them.
func (t *SelectTool) expandToGroups(doc *model.Document, ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	add := func(id string) {
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, id := range ids {
		add(id)
		if doc == nil {
			continue
		}
		s := doc.GetShape(id)
		if s == nil {
			continue
		}
		for _, member := range t.selectionFor(doc, s) {
			add(member)
		}
	}
	return out
}

func (t *SelectTool) isSelected(id string) bool {
	for _, sid := range t.selectedIDs {
		if sid == id {
			return true
		}
	}
	return false
}

func (t *SelectTool) toggleSelected(id string) {
	if t.isSelected(id) {
		for i, sid := range t.selectedIDs {
			if sid == id {
				t.selectedIDs = append(t.selectedIDs[:i], t.selectedIDs[i+1:]...)
				break
			}
		}
	} else {
		t.selectedIDs = append(t.selectedIDs, id)
	}
}

func (t *SelectTool) groupSelected(doc *model.Document) {
	if len(t.selectedIDs) < 2 {
		return
	}
	doc.GroupShapes(t.selectedIDs)
}

func (t *SelectTool) ungroupSelected(doc *model.Document) {
	if len(t.selectedIDs) == 0 {
		return
	}
	s := doc.GetShape(t.selectedIDs[0])
	if s == nil || s.GroupID == "" {
		return
	}
	doc.UngroupShapes(s.GroupID)
}

// reindexZ moves every selected shape clear of all other shapes in the
// document, above (front) or below (back) everything else. The new ZIndex is
// derived from the extremes over ALL shapes, so the relative order among the
// selected shapes themselves is preserved by the renderer's stable sort and no
// unselected shape's stacking changes.
func (t *SelectTool) reindexZ(doc *model.Document, front bool) {
	if doc == nil || len(t.selectedIDs) == 0 {
		return
	}
	extreme := 0
	if len(doc.Shapes) > 0 {
		extreme = doc.Shapes[0].ZIndex
		for i := range doc.Shapes {
			z := doc.Shapes[i].ZIndex
			if front && z > extreme {
				extreme = z
			} else if !front && z < extreme {
				extreme = z
			}
		}
	}
	target := extreme
	if front {
		target++
	} else {
		target--
	}
	for _, id := range t.selectedIDs {
		s := doc.GetShape(id)
		if s == nil {
			continue
		}
		s.ZIndex = target
	}
	doc.Dirty = true
}

// BringToFront moves every selected shape above all others.
func (t *SelectTool) BringToFront(doc *model.Document) { t.reindexZ(doc, true) }

// SendToBack moves every selected shape below all others.
func (t *SelectTool) SendToBack(doc *model.Document) { t.reindexZ(doc, false) }

// cycleBorderSelected advances the border style of every selected shape one
// step through the border-style cycle. With no selection it does nothing.
func (t *SelectTool) cycleBorderSelected(doc *model.Document) {
	if doc == nil || len(t.selectedIDs) == 0 {
		return
	}
	for _, id := range t.selectedIDs {
		s := doc.GetShape(id)
		if s == nil {
			continue
		}
		s.BorderStyle = nextBorderStyle(s.BorderStyle)
	}
	doc.Dirty = true
}

// cycleArrowsSelected advances the arrow heads of the selected connector one
// step through all four arrow states: no arrows → end arrow → start arrow →
// arrows on both ends → no arrows. With no connector selected it does nothing.
func (t *SelectTool) cycleArrowsSelected(doc *model.Document) {
	if doc == nil {
		return
	}
	conn := t.GetConnector(doc)
	if conn == nil {
		return
	}
	switch {
	case !conn.ArrowStart && !conn.ArrowEnd:
		conn.ArrowEnd = true // none → end
	case !conn.ArrowStart && conn.ArrowEnd:
		conn.ArrowEnd = false // end → start
		conn.ArrowStart = true
	case conn.ArrowStart && !conn.ArrowEnd:
		conn.ArrowEnd = true // start → both
	default:
		conn.ArrowStart, conn.ArrowEnd = false, false // both → none
	}
	doc.Dirty = true
}

// toggleShadowSelected flips the shadow flag of every selected shape. With no
// selection it does nothing.
func (t *SelectTool) toggleShadowSelected(doc *model.Document) {
	if doc == nil || len(t.selectedIDs) == 0 {
		return
	}
	for _, id := range t.selectedIDs {
		s := doc.GetShape(id)
		if s == nil {
			continue
		}
		s.Shadow = !s.Shadow
	}
	doc.Dirty = true
}

func (t *SelectTool) toggleFocusMode(doc *model.Document) {
	t.focusMode = !t.focusMode
	if doc == nil {
		return
	}
	if t.focusMode {
		// Hide all shapes except selected
		selectedSet := make(map[string]bool)
		for _, id := range t.selectedIDs {
			selectedSet[id] = true
			// Also show group members
			if s := doc.GetShape(id); s != nil && s.GroupID != "" {
				for _, member := range doc.ShapesInGroup(s.GroupID) {
					selectedSet[member.ID] = true
				}
			}
		}
		for i := range doc.Shapes {
			doc.Shapes[i].Hidden = !selectedSet[doc.Shapes[i].ID]
		}
	} else {
		// Show all shapes
		for i := range doc.Shapes {
			doc.Shapes[i].Hidden = false
		}
	}
}

func (t *SelectTool) nudgeSelected(doc *model.Document, dx, dy int) {
	t.moveSelection(doc, dx, dy)
}

// moveSelection shifts every selected shape by (dx, dy), each exactly once.
// Document.MoveShape already moves all members of a grouped shape's group, so
// iterating the raw selection would move grouped shapes twice — once per
// selected member of the same group. Each group is therefore moved only
// through its first selected member; ungrouped shapes move individually.
//
// After the shapes move, every connector whose two endpoints both moved has
// its waypoints translated by the same delta (see
// Document.TranslateConnectorWaypoints). Verbatim (mermaid-imported)
// connectors are routed through their absolute waypoints as-is, so without
// this their routes — and the labels placed along them — shear away from the
// shapes they link the moment the selection is dragged.
//
// A connector with only ONE endpoint in the moved set (a partial lasso, a
// locked shape left behind) keeps its waypoints: its route must adapt to one
// shape having moved relative to the other, and render.ConnectorPath
// re-anchors the legs that sheared off the moved connection point when it
// computes the route (see its verbatim shear repair).
func (t *SelectTool) moveSelection(doc *model.Document, dx, dy int) {
	if doc == nil {
		return
	}
	// Record where every shape starts so the connector pass knows which shapes
	// ACTUALLY moved: MoveShape skips locked shapes and drags unselected group
	// members along with a selected one, and only real movement counts.
	type pos struct{ x, y int }
	before := make(map[string]pos, len(doc.Shapes))
	for _, s := range doc.Shapes {
		before[s.ID] = pos{s.X, s.Y}
	}
	movedGroups := make(map[string]bool)
	for _, id := range t.selectedIDs {
		s := doc.GetShape(id)
		if s == nil {
			continue
		}
		if s.GroupID != "" {
			if movedGroups[s.GroupID] {
				continue
			}
			movedGroups[s.GroupID] = true
		}
		doc.MoveShape(id, dx, dy)
	}
	moved := make(map[string]bool, len(doc.Shapes))
	for _, s := range doc.Shapes {
		if p, ok := before[s.ID]; ok && (p.x != s.X || p.y != s.Y) {
			moved[s.ID] = true
		}
	}
	doc.TranslateConnectorWaypoints(moved, dx, dy)
}

// deleteSelected removes the whole selection: every selected shape and every
// selected connector. The two sets are removed together because a lasso builds
// one selection out of a drawing and its links, and deleting what the marquee
// grabbed has to take all of it. Removing a shape already takes the connectors
// anchored to it with it, so the connector pass afterwards only clears what is
// left — RemoveConnector is a no-op on an ID that is no longer in the document.
func (t *SelectTool) deleteSelected() {
	doc := t.doc
	if doc == nil {
		return
	}
	for _, id := range t.selectedIDs {
		doc.RemoveShape(id)
	}
	t.selectedIDs = nil
	t.lassoed = false
	t.dragging = false
	t.deleteSelectedConnectors(doc)
}

func (t *SelectTool) finishDragSelect(doc *model.Document) {
	if doc == nil {
		return
	}
	x0, y0, x1, y1 := t.SelectionRect()
	t.selectedIDs = nil
	t.selectedConnectorIDs = nil
	// A shape is selected when its bounds INTERSECT the rectangle, not merely
	// when its center is inside it: a marquee that clips a corner of a shape
	// still grabs it, as in every other drawing tool. Shapes are collected in
	// document order, so the selection is deterministic.
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		sx0, sy0 := s.X, s.Y
		sx1, sy1 := s.X+s.Width-1, s.Y+s.Height-1
		if sx0 <= x1 && sx1 >= x0 && sy0 <= y1 && sy1 >= y0 {
			t.selectedIDs = append(t.selectedIDs, s.ID)
		}
	}
	// Freehand marks inside the rectangle are picked up like any other object:
	// the enclosed cells become one drawing object and join the selection (see
	// drawing.go). A nil canvas or an empty rectangle collects nothing.
	if s := CollectFreehandDrawing(t.fcv, x0, y0, x1, y1); s != nil {
		doc.AddShape(s)
		t.selectedIDs = append(t.selectedIDs, s.ID)
	}
	// A marquee that clips one member of a group takes the whole group, the same
	// expansion a plain click performs (see selectionFor): the group is the
	// object being grabbed, so every member highlights, moves and is copied with
	// it. Without this a marquee over a single pasted member selected only that
	// member and left its siblings unhighlighted.
	t.selectedIDs = t.expandToGroups(doc, t.selectedIDs)
	// The connectors inside the rectangle join the selection: a lasso is how a
	// drawing AND its links are copied and moved as one object, and leaving the
	// lines behind is what made copying a small diagram drop them. Their routes
	// are read from the document, so an auto-routed line is judged on the cells
	// actually drawn (see connectorsInRect).
	t.selectedConnectorIDs = connectorsInRect(doc, x0, y0, x1, y1)
	// This is the one gesture that raises the lasso flag: the app animates the
	// bounding box around marquee selections alone. A marquee that grabbed
	// nothing raises nothing — an empty selection draws no box to animate.
	t.lassoed = len(t.selectedIDs) > 0
}

// connectorsInRect returns the IDs of the connectors whose drawn route lies
// mostly inside the rectangle (x0,y0)-(x1,y1), in document order so the
// selection is deterministic. A connector counts as inside when MORE THAN HALF
// of the cells of its route are inside the rectangle: that takes the whole line
// a marquee drawn around the shapes it links encloses, and a line that only
// dips outside along the way, while a line the marquee merely crosses keeps its
// own selection — sweeping a box over a busy diagram must not drag in every
// wire it happened to cut.
func connectorsInRect(doc *model.Document, x0, y0, x1, y1 int) []string {
	var out []string
	for i := range doc.Connectors {
		conn := &doc.Connectors[i]
		cells, inside := 0, 0
		for _, seg := range connector.Segments(render.ConnectorPath(conn, doc)) {
			for _, p := range segmentCells(seg.From, seg.To) {
				cells++
				if p.X >= x0 && p.X <= x1 && p.Y >= y0 && p.Y <= y1 {
					inside++
				}
			}
		}
		if cells > 0 && inside*2 > cells {
			out = append(out, conn.ID)
		}
	}
	return out
}

// segmentCells returns every cell of the segment a-b in route order. Segments
// of a connector route are axis-aligned or 45-degree diagonals, so stepping one
// cell at a time towards b covers them exactly; the step count is bounded so a
// degenerate segment cannot spin the loop.
func segmentCells(a, b connector.Pt) []connector.Pt {
	var out []connector.Pt
	x, y := a.X, a.Y
	for steps := 0; ; steps++ {
		out = append(out, connector.Pt{X: x, Y: y})
		if (x == b.X && y == b.Y) || steps > maxSegmentSteps {
			return out
		}
		if x != b.X {
			if x < b.X {
				x++
			} else {
				x--
			}
		}
		if y != b.Y {
			if y < b.Y {
				y++
			} else {
				y--
			}
		}
	}
}

// maxSegmentSteps bounds the cell walk of one route segment. Real routes span at
// most a canvas diagonal, so the bound only guards a degenerate one.
const maxSegmentSteps = 10000

// isShiftClick reports whether the press was a modifying click that should
// toggle the shape in or out of the selection instead of replacing it.
// Terminals using SGR mouse reporting convey the Shift modifier in click
// events; Alt is accepted as an alternative modifier.
func isShiftClick(evt MouseEvent) bool {
	return evt.Shift || evt.Alt
}

// pointMarkerAt returns the shape and index of the connection point drawn at
// exactly (x, y), if any. Only an exact hit removes a point: the marker is a
// single cell, and a near miss must keep toggling the selection.
func pointMarkerAt(doc *model.Document, x, y int) (string, int, bool) {
	if doc == nil {
		return "", 0, false
	}
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		for j := range s.Connections {
			if px, py := s.ConnectionPointWorldPos(j); px == x && py == y {
				return s.ID, j, true
			}
		}
	}
	return "", 0, false
}

// onResizeHandle reports whether (x, y) is on the resize handle of s: the
// bottom-right corner cell, with a one-cell tolerance outside the shape so the
// handle is easy to grab.
func onResizeHandle(s *model.Shape, x, y int) bool {
	cx := s.X + s.Width - 1
	cy := s.Y + s.Height - 1
	return x >= cx && x <= cx+1 && y >= cy && y <= cy+1
}

// HitTest returns the topmost shape containing the point, or nil.
func HitTest(doc *model.Document, x, y int) *model.Shape {
	if doc == nil {
		return nil
	}
	var best *model.Shape
	bestZ := 0
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		if !s.ContainsPoint(x, y) {
			continue
		}
		if best == nil || s.ZIndex >= bestZ {
			best = s
			bestZ = s.ZIndex
		}
	}
	return best
}
