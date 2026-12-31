package model

import (
	"sort"

	"github.com/google/uuid"
)

// Document is the top-level container for all drawing data.
type Document struct {
	Shapes     []Shape             `json:"shapes"`
	Connectors []Connector         `json:"connectors"`
	Groups     map[string][]string `json:"groups"`
	Width      int                 `json:"width"`
	Height     int                 `json:"height"`
	Filename   string              `json:"filename,omitempty"`
	Dirty      bool                `json:"-"`
}

// NewDocument creates a new empty document with default canvas size.
func NewDocument() *Document {
	return &Document{
		Shapes:     make([]Shape, 0),
		Connectors: make([]Connector, 0),
		Groups:     make(map[string][]string),
		Width:      200,
		Height:     100,
	}
}

// Clone returns a deep copy of the document.
func (d *Document) Clone() *Document {
	c := &Document{
		Shapes:     make([]Shape, len(d.Shapes)),
		Connectors: make([]Connector, len(d.Connectors)),
		Groups:     make(map[string][]string, len(d.Groups)),
		Width:      d.Width,
		Height:     d.Height,
		Filename:   d.Filename,
		Dirty:      d.Dirty,
	}
	for i, s := range d.Shapes {
		c.Shapes[i] = *s.Clone()
	}
	for i, cn := range d.Connectors {
		c.Connectors[i] = *cn.Clone()
	}
	for k, v := range d.Groups {
		g := make([]string, len(v))
		copy(g, v)
		c.Groups[k] = g
	}
	return c
}

// AddShape adds a shape to the document.
func (d *Document) AddShape(s *Shape) {
	s.EnsureDefaultConnections()
	d.Shapes = append(d.Shapes, *s)
	d.Dirty = true
}

// RemoveShape removes a shape, all connectors referencing it, and its
// membership in any group.
func (d *Document) RemoveShape(id string) {
	// Rebuild filtered slices instead of splicing inside a range loop: the
	// range index keeps advancing over a shrinking slice, which runs off the
	// end when more than one element matches.
	shapes := make([]Shape, 0, len(d.Shapes))
	for _, s := range d.Shapes {
		if s.ID != id {
			shapes = append(shapes, s)
		}
	}
	d.Shapes = shapes

	// Remove connectors referencing this shape
	conns := make([]Connector, 0, len(d.Connectors))
	for _, c := range d.Connectors {
		if c.FromShape != id && c.ToShape != id {
			conns = append(conns, c)
		}
	}
	d.Connectors = conns

	// Remove from groups
	for gid, members := range d.Groups {
		kept := make([]string, 0, len(members))
		for _, mid := range members {
			if mid != id {
				kept = append(kept, mid)
			}
		}
		d.Groups[gid] = kept
	}
	d.Dirty = true
}

// GetShape returns a pointer to the shape with the given ID, or nil.
func (d *Document) GetShape(id string) *Shape {
	for i := range d.Shapes {
		if d.Shapes[i].ID == id {
			return &d.Shapes[i]
		}
	}
	return nil
}

// AddConnector adds a connector to the document.
func (d *Document) AddConnector(c *Connector) {
	d.Connectors = append(d.Connectors, *c)
	d.Dirty = true
}

// RemoveConnector removes a connector by ID.
func (d *Document) RemoveConnector(id string) {
	conns := make([]Connector, 0, len(d.Connectors))
	for _, c := range d.Connectors {
		if c.ID != id {
			conns = append(conns, c)
		}
	}
	d.Connectors = conns
	d.Dirty = true
}

// GetConnector returns a pointer to the connector with the given ID, or nil.
func (d *Document) GetConnector(id string) *Connector {
	for i := range d.Connectors {
		if d.Connectors[i].ID == id {
			return &d.Connectors[i]
		}
	}
	return nil
}

// GroupShapes groups the given shape IDs under a new group.
func (d *Document) GroupShapes(ids []string) string {
	gid := uuid.New().String()
	// A document that did not come from NewDocument (a JSON file without a
	// "groups" field unmarshals to a nil map) must still accept grouping:
	// assigning to a nil map panics.
	if d.Groups == nil {
		d.Groups = make(map[string][]string)
	}
	members := make([]string, len(ids))
	copy(members, ids)
	sort.Strings(members)
	d.Groups[gid] = members
	for _, sid := range ids {
		if s := d.GetShape(sid); s != nil {
			s.GroupID = gid
		}
	}
	d.Dirty = true
	return gid
}

// UngroupShapes removes the group with the given ID.
func (d *Document) UngroupShapes(gid string) {
	members, ok := d.Groups[gid]
	if !ok {
		return
	}
	for _, sid := range members {
		if s := d.GetShape(sid); s != nil {
			s.GroupID = ""
		}
	}
	delete(d.Groups, gid)
	d.Dirty = true
}

// MoveShape moves a shape by (dx, dy). If the shape is in a group, moves all group members.
func (d *Document) MoveShape(id string, dx, dy int) {
	s := d.GetShape(id)
	if s == nil || s.Locked {
		return
	}
	if s.GroupID != "" {
		if members, ok := d.Groups[s.GroupID]; ok {
			for _, mid := range members {
				if ms := d.GetShape(mid); ms != nil && !ms.Locked {
					ms.X += dx
					ms.Y += dy
				}
			}
			d.Dirty = true
			return
		}
		// The GroupID references a group the document does not know (a stale
		// reference from a foreign or hand-edited file). Move the shape itself
		// so dragging a grouped shape is never silently swallowed.
	}
	s.X += dx
	s.Y += dy
	d.Dirty = true
}

// TranslateConnectorWaypoints shifts the waypoints of every connector whose
// two endpoints are both in the moved set by (dx, dy), processing each
// connector exactly once — a connector between two moved shapes must never be
// shifted twice (e.g. once per moved endpoint). Each connector is treated on
// its own, so a directly selected connector follows the move by the same rule
// as one covered by a lasso.
//
// A connector with exactly ONE endpoint moved keeps its waypoints where they
// are: its route is redrawn from the moved endpoint's new connection point
// through the remaining waypoints. An automatically routed connector already
// does this — its route is recomputed on every render — and a verbatim
// (mermaid-imported) one gets the same treatment at draw time:
// render.ConnectorPath notices the legs beside the moved connection point have
// sheared off the lane corners its waypoints still mark, and recomputes the
// route through those waypoints, so the line stays attached to both shapes.
// Only the both-endpoints-moved case translates, because there the whole
// route — waypoints included — describes geometry between two shapes that
// moved together and must keep it.
func (d *Document) TranslateConnectorWaypoints(moved map[string]bool, dx, dy int) {
	shifted := false
	for i := range d.Connectors {
		c := &d.Connectors[i]
		if !moved[c.FromShape] || !moved[c.ToShape] {
			continue
		}
		for j := range c.Waypoints {
			c.Waypoints[j].X += dx
			c.Waypoints[j].Y += dy
		}
		shifted = true
	}
	if shifted {
		d.Dirty = true
	}
}

// ContentBounds returns the bounding box of all shapes in the document.
func (d *Document) ContentBounds() (minX, minY, maxX, maxY int) {
	if len(d.Shapes) == 0 {
		return 0, 0, 0, 0
	}
	minX, minY = d.Shapes[0].X, d.Shapes[0].Y
	maxX, maxY = d.Shapes[0].X+d.Shapes[0].Width, d.Shapes[0].Y+d.Shapes[0].Height
	for _, s := range d.Shapes[1:] {
		if s.X < minX {
			minX = s.X
		}
		if s.Y < minY {
			minY = s.Y
		}
		if s.X+s.Width > maxX {
			maxX = s.X + s.Width
		}
		if s.Y+s.Height > maxY {
			maxY = s.Y + s.Height
		}
	}
	return
}

// ExpandToFit ensures the document is large enough to contain all shapes.
func (d *Document) ExpandToFit() {
	minX, minY, maxX, maxY := d.ContentBounds()
	if minX < 0 {
		for i := range d.Shapes {
			d.Shapes[i].X -= minX
		}
	}
	if minY < 0 {
		for i := range d.Shapes {
			d.Shapes[i].Y -= minY
		}
	}
	if maxX > d.Width {
		d.Width = maxX + 10
	}
	if maxY > d.Height {
		d.Height = maxY + 10
	}
}

// ShapesInGroup returns all shapes belonging to the given group.
func (d *Document) ShapesInGroup(gid string) []*Shape {
	members, ok := d.Groups[gid]
	if !ok {
		return nil
	}
	var result []*Shape
	for _, mid := range members {
		if s := d.GetShape(mid); s != nil {
			result = append(result, s)
		}
	}
	return result
}
