package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"github.com/juan/tdraw/internal/model"
)

// pasteOffset is how far a pasted copy lands from the object it was copied
// from: two cells right and two down. The copy has to sit clear of the
// original — two shapes stacked there would be mistaken for one another — while
// staying close enough to keep the paste next to the context it came from.
// Pasting at the pointer would be equally valid but needs a cursor position the
// keyboard-only flow does not have.
const pasteOffset = 2

// clipSelection is the in-process clipboard: a deep copy of everything ctrl+c
// picked up, ready for ctrl+v. It lives on the app model rather than in the
// system clipboard so a paste works in any terminal (over ssh, in a pipe, on a
// machine with no clipboard at all) and so the copied objects keep their exact
// geometry, colors and freehand cells instead of whatever a text clipboard
// could carry. It is deliberately NOT persisted: closing tdraw empties it.
//
// A lasso selects the shapes of a drawing and the connectors between them
// together, so a copy made from the UI usually holds BOTH: the connectors are
// pasted re-anchored to the copies of the shapes they link (see pasteConnector),
// which is what makes the pasted diagram the same picture as the original. A
// copy of a lone connector holds just the connector, and its endpoints keep
// pointing at the shapes it was drawn between.
type clipSelection struct {
	shapes     []model.Shape
	connectors []model.Connector
}

// empty reports whether there is nothing to paste.
func (c *clipSelection) empty() bool {
	return c == nil || (len(c.shapes) == 0 && len(c.connectors) == 0)
}

// objectCount words a shape count for a status line.
func objectCount(n int) string {
	if n == 1 {
		return "1 object"
	}
	return fmt.Sprintf("%d objects", n)
}

// connectorCount words a connector count for a status line.
func connectorCount(n int) string {
	if n == 1 {
		return "1 connector"
	}
	return fmt.Sprintf("%d connectors", n)
}

// copySelection snapshots the current selection into the clipboard and returns
// the status message describing what was copied. Copying with nothing selected
// CLEARS the clipboard: a ctrl+c that quietly kept the previous contents would
// paste something the user never asked for, and the status line says why
// nothing was copied.
func (m *appModel) copySelection() string {
	var shapes []model.Shape
	for _, id := range m.sel.SelectedIDs() {
		// Clone: the clipboard must survive the source being moved, resized,
		// recolored or deleted before the paste happens.
		if s := m.doc.GetShape(id); s != nil {
			shapes = append(shapes, *s.Clone())
		}
	}
	// The connectors of the selection are copied alongside the shapes: a lasso
	// grabs a drawing and its links as one selection, and a copy that dropped
	// the lines would paste a broken diagram.
	var connectors []model.Connector
	for _, id := range m.sel.SelectedConnectorIDs() {
		if c := m.doc.GetConnector(id); c != nil {
			connectors = append(connectors, *c.Clone())
		}
	}
	if len(shapes) == 0 && len(connectors) == 0 {
		m.clip = nil
		return "Clipboard cleared: nothing selected"
	}
	m.clip = &clipSelection{shapes: shapes, connectors: connectors}
	switch {
	case len(shapes) > 0 && len(connectors) > 0:
		return objectCount(len(shapes)) + " and " + connectorCount(len(connectors)) + " copied"
	case len(shapes) > 0:
		return objectCount(len(shapes)) + " copied"
	default:
		return connectorCount(len(connectors)) + " copied"
	}
}

// pasteSelection adds a copy of the clipboard's contents to the document,
// offset by pasteOffset, and selects it: every pasted shape becomes one new
// group, so the copy can be dragged around as a single object straight away and
// Shift+U later dissolves that group alone, leaving the sources untouched. The
// whole paste is one transaction, so one ctrl+Z removes exactly it.
//
// It returns the status message and the command to run afterwards — always nil:
// the animated bounding box belongs to lasso (marquee) selections alone (see
// armMarchingAnts), and a paste is not a lasso. Even a copy of a lassoed group
// pastes as a click-made selection: it keeps the plain highlight, and re-lasso
// it if its box should march.
func (m *appModel) pasteSelection() (string, tea.Cmd) {
	if m.clip.empty() {
		return "Clipboard is empty", nil
	}
	m.beginTransaction()

	// Every shape is copied out with a fresh ID, translated by the offset.
	// Everything else — content, colors, border, freehand cells, connection
	// points, z-order — is the source's own: the paste keeps the parent
	// selection's attributes. The source GroupID is dropped here because
	// GroupShapes below hands the whole paste one new group; the original shapes
	// keep theirs either way.
	remap := make(map[string]string, len(m.clip.shapes))
	newIDs := make([]string, 0, len(m.clip.shapes))
	for i := range m.clip.shapes {
		s := m.clip.shapes[i].Clone()
		old := s.ID
		s.ID = uuid.New().String()
		s.X += pasteOffset
		s.Y += pasteOffset
		s.GroupID = ""
		m.doc.AddShape(s)
		remap[old] = s.ID
		newIDs = append(newIDs, s.ID)
	}

	// One group for the whole paste: that is what makes the copy a single
	// grouped object. Dragging any member moves all of them (MoveShape follows a
	// shape's group) and ungrouping dissolves only the pasted set.
	if len(newIDs) > 0 {
		m.doc.GroupShapes(newIDs)
	}

	var newConnIDs []string
	for i := range m.clip.connectors {
		newConnIDs = append(newConnIDs, m.pasteConnector(&m.clip.connectors[i], remap))
	}

	// Select the paste so it can be dragged immediately, the hand-off every
	// creation tool performs. Shapes win over the connectors: the pasted group is
	// the object the user just made. The copies of a lassoed set of connectors
	// join the selection with it, so deleting or reshaping the paste acts on the
	// whole copy; a paste that holds only connectors selects those.
	if len(newIDs) > 0 {
		m.sel.SetSelectedIDs(newIDs)
		m.sel.SetSelectedConnectorIDs(newConnIDs)
		m.tm.SetActive(m.sel.Key(), m.doc)
	} else {
		m.sel.SetSelectedConnectorIDs(newConnIDs)
	}

	m.commitTransaction()

	var msg string
	switch {
	case len(newIDs) > 0 && len(newConnIDs) > 0:
		msg = objectCount(len(newIDs)) + " and " + connectorCount(len(newConnIDs)) + " pasted"
	case len(newIDs) > 0:
		msg = objectCount(len(newIDs)) + " pasted"
	default:
		msg = connectorCount(len(newConnIDs)) + " pasted"
	}
	// The pasted selection keeps the plain highlight: the SetSelectedIDs above
	// dropped the lasso origin (see the lassoed field in internal/tools), so
	// there is no animated box to arm — a deliberate choice, documented on the
	// function: only marquee-created selections animate. Any animation chain
	// the SOURCE selection left running is stopped here rather than waiting
	// for its next tick: the paste replaced that selection, so there is
	// nothing left to animate around.
	m.antsPending = false
	return msg, nil
}

// pasteConnector adds a copy of src to the document with a fresh ID and returns
// it. Endpoints that reference a shape in the paste are re-anchored to the
// copies, whose connection points moved with them; an endpoint on a shape that
// was not copied keeps pointing at the original, so a connector selected on its
// own can still be duplicated between the shapes it links.
//
// Waypoints are translated by the offset only when BOTH endpoints were copied:
// that is the case where the whole link moved with its shapes and its route has
// to keep its shape — the same rule Document.TranslateConnectorWaypoints applies
// to a drag. With one endpoint left behind the route must adapt to the shapes
// having moved apart, which render.ConnectorPath does when it draws.
func (m *appModel) pasteConnector(src *model.Connector, remap map[string]string) string {
	c := src.Clone()
	c.ID = uuid.New().String()
	from, hadFrom := remap[c.FromShape]
	to, hadTo := remap[c.ToShape]
	if hadFrom {
		c.FromShape = from
	}
	if hadTo {
		c.ToShape = to
	}
	if hadFrom && hadTo {
		for i := range c.Waypoints {
			c.Waypoints[i].X += pasteOffset
			c.Waypoints[i].Y += pasteOffset
		}
	}
	m.doc.AddConnector(c)
	return c.ID
}
