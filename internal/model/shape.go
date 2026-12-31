package model

import "github.com/google/uuid"

// ConnectionPoint defines where a connector can attach to a shape.
type ConnectionPoint struct {
	Side    Side `json:"side"`
	OffsetX int  `json:"offsetX"`
	OffsetY int  `json:"offsetY"`
}

// Shape is a drawable object on the canvas.
type Shape struct {
	ID          string            `json:"id"`
	Type        ShapeType         `json:"type"`
	X           int               `json:"x"`
	Y           int               `json:"y"`
	Width       int               `json:"width"`
	Height      int               `json:"height"`
	Content     []string          `json:"content"`
	TextAlign   TextAlign         `json:"textAlign"`
	BorderStyle BorderStyle       `json:"border"`
	FillChar    rune              `json:"fillChar"`
	FGColor     string            `json:"fg,omitempty"`
	BGColor     string            `json:"bg,omitempty"`
	Shadow      bool              `json:"shadow"`
	Connections []ConnectionPoint `json:"connections"`
	GroupID     string            `json:"group,omitempty"`
	Locked      bool              `json:"locked"`
	Hidden      bool              `json:"hidden"`
	// PassThrough marks a shape connectors may be routed through rather than
	// around. A container — the box an architecture diagram draws around a
	// group of services — is decoration rather than a physical object: treating
	// it as an obstacle would send every link between two of its members on a
	// detour around the outside of the group.
	PassThrough bool `json:"passThrough,omitempty"`
	ZIndex      int  `json:"zIndex"`
	// Source records the text a FIGlet banner was generated from, so a banner
	// can be re-edited (double-click in select mode). Empty for other shapes.
	Source string `json:"source,omitempty"`
	// Freehand holds the cells of a ShapeFreehand drawing: a pencil stroke
	// picked up by the lasso becomes a drawing object, its cells living on the
	// shape instead of the canvas layer so selection, moving, grouping and
	// deleting treat it like any other object. Each cell is an offset from the
	// shape's top-left corner, so moving the shape carries the whole drawing.
	Freehand []FreehandCell `json:"freehand,omitempty"`
}

// FreehandCell is one cell of a ShapeFreehand drawing: a rune and colors at an
// offset from the shape's top-left corner. Empty color strings mean "inherit
// the shape's (or the terminal's) default", exactly like the canvas layer's
// CellData.
type FreehandCell struct {
	DX   int    `json:"dx"`
	DY   int    `json:"dy"`
	Rune rune   `json:"r"`
	FG   string `json:"fg,omitempty"`
	BG   string `json:"bg,omitempty"`
}

// NewShape creates a new shape with a generated UUID.
func NewShape(st ShapeType, x, y, w, h int) *Shape {
	return &Shape{
		ID:          uuid.New().String(),
		Type:        st,
		X:           x,
		Y:           y,
		Width:       w,
		Height:      h,
		BorderStyle: BorderSingle,
		FillChar:    ' ',
		// New shapes default to centered text; the enum order stays as-is for
		// JSON stability, the default is set explicitly here.
		TextAlign: AlignCenter,
	}
}

// Clone returns a deep copy of the shape.
func (s *Shape) Clone() *Shape {
	c := *s
	if s.Content != nil {
		c.Content = make([]string, len(s.Content))
		copy(c.Content, s.Content)
	}
	if s.Connections != nil {
		c.Connections = make([]ConnectionPoint, len(s.Connections))
		copy(c.Connections, s.Connections)
	}
	if s.Freehand != nil {
		// FreehandCell is a value type (only strings and numbers), so a flat
		// copy deep-copies the drawing's cells.
		c.Freehand = make([]FreehandCell, len(s.Freehand))
		copy(c.Freehand, s.Freehand)
	}
	return &c
}

// FreehandChar returns the character a freehand drawing is drawn with: the rune
// of its first cell, falling back to FillChar for a drawing that holds no
// cells. It is the value the inspector's draw-char row edits.
func (s *Shape) FreehandChar() rune {
	if len(s.Freehand) > 0 && s.Freehand[0].Rune != 0 {
		return s.Freehand[0].Rune
	}
	return s.FillChar
}

// SetFreehandChar redraws every cell of a freehand drawing with char, keeping
// each cell's offsets and colors. FillChar tracks the change so a drawing never
// reports two different characters for itself.
func (s *Shape) SetFreehandChar(char rune) {
	for i := range s.Freehand {
		s.Freehand[i].Rune = char
	}
	s.FillChar = char
}

// Bounds returns the bounding rectangle of the shape.
func (s *Shape) Bounds() (x, y, w, h int) {
	return s.X, s.Y, s.Width, s.Height
}

// ContainsPoint returns true if (px, py) is inside the shape's bounding box.
func (s *Shape) ContainsPoint(px, py int) bool {
	return px >= s.X && px < s.X+s.Width &&
		py >= s.Y && py < s.Y+s.Height
}

// InteriorContains reports whether (px, py) lies inside the shape's visible
// outline. For rectangular shapes it is the bounding box; for diamonds,
// circles/ellipses, parallelograms and the mermaid shapes it follows the drawn
// geometry, so fills and hit tests do not leak into the corners of the bounding
// box.
func (s *Shape) InteriorContains(px, py int) bool {
	switch s.Type {
	case ShapeDiamond:
		return diamondContains(s, px, py)
	case ShapeCircle, ShapeEllipse:
		return ellipseContains(s, px, py)
	case ShapeParallelogram:
		return parallelogramContains(s, px, py)
	case ShapeCylinder, ShapeHexagon, ShapeTrapezoid:
		// Straight-sided shapes whose top and/or bottom row is narrower than
		// the rest: the outline follows RowLeftInset row by row.
		if rowInsetContains(s, px, py) {
			return true
		}
		// Allow connection points on the right and bottom edges.
		return s.isOnEdgeForConnection(px, py)
	case ShapeSubroutine:
		// The double bars are decoration inside a box, so the whole bounding
		// box is interior.
		return s.ContainsPoint(px, py) || s.isOnEdgeForConnection(px, py)
	default:
		return s.ContainsPoint(px, py) || s.isOnEdgeForConnection(px, py)
	}
}

// isOnEdgeForConnection returns true if (px, py) is exactly at a connection
// point position on the right or bottom edge of the bounding box. This allows
// connection points to pass InteriorContains without accepting points that are
// completely outside the bounding box.
func (s *Shape) isOnEdgeForConnection(px, py int) bool {
	// Check the four default connection points.
	_, _, w, h := s.Bounds()
	mid := h / 2
	inset := s.RowLeftInset(mid)

	// Right connection point at (w - inset, mid)
	if px == s.X+w-inset && py == s.Y+mid {
		return true
	}
	// Bottom connection point at (w/2, h)
	if px == s.X+w/2 && py == s.Y+h {
		return true
	}
	return false
}

// RowLeftInset returns how many columns the shape's left edge is inset from the
// left of its bounding box on the given row, where row 0 is the shape's top
// row. It is 0 for every shape with straight vertical sides.
//
// The renderer and InteriorContains both derive their geometry from this, so a
// fill, a hit test and a connection point always agree with the outline that is
// drawn. Shapes are left-right symmetric, so the right edge is inset by the same
// amount: RowRightInset is the mirror of this.
func (s *Shape) RowLeftInset(row int) int {
	if s.Width < 3 || row < 0 {
		return 0
	}
	switch s.Type {
	case ShapeSubroutine:
		// The vertical bars are one cell inside the bounding box.
		return 1
	case ShapeCylinder:
		// Only the rounded caps narrow the shape; the sides are straight.
		if s.Height >= 2 && (row == 0 || row == s.Height-1) {
			return 1
		}
		return 0
	case ShapeHexagon:
		return rowSlant(s.Width, s.Height, row, true)
	case ShapeTrapezoid:
		return rowSlant(s.Width, s.Height, row, false)
	}
	return 0
}

// RowRightInset returns the right edge's inset, mirroring RowLeftInset.
func (s *Shape) RowRightInset(row int) int { return s.RowLeftInset(row) }

// ContentInset returns how many columns each side of a shape's text area gives
// up so text cannot overlap an outline that slants inwards. It is 0 for every
// shape with straight sides.
func (s *Shape) ContentInset() int {
	switch s.Type {
	case ShapeHexagon, ShapeTrapezoid:
	default:
		return 0
	}
	// The narrowest row the text can be drawn on is the first interior one, so
	// that row's inset keeps every line inside the outline.
	inset := s.RowLeftInset(1)
	if inset <= 0 {
		return 0
	}
	// Leave at least one interior column for the text itself.
	if max := (s.InnerWidth() - 1) / 2; inset > max {
		inset = max
	}
	if inset < 0 {
		inset = 0
	}
	return inset
}

// slantInset is the horizontal offset of the narrow edge of a shape whose sides
// slant: a quarter of its width, at least one cell, and never more than the
// shape's height or width can show.
func slantInset(w, h int) int {
	inset := w / 4
	if inset < 1 {
		inset = 1
	}
	if inset > w-2 {
		inset = w - 2
	}
	if h > 0 && inset > h-1 {
		inset = h - 1
	}
	if inset < 0 {
		inset = 0
	}
	return inset
}

// rowSlant returns the left-edge inset of row in a shape whose sides slant
// between a narrow edge and a wide one. symmetric selects a hexagon (narrow at
// both the top and the bottom row, widest in the middle); otherwise the result
// is a trapezoid (narrow at the top, widest at the bottom).
//
// The inset is truncated rather than rounded, so the wide end of the slant lands
// exactly on the bounding box instead of stopping a cell short of it.
func rowSlant(w, h, row int, symmetric bool) int {
	inset := slantInset(w, h)
	if h <= 1 || inset == 0 {
		return 0
	}
	if symmetric {
		// Hexagon: narrow at top and bottom, widest in the middle.
		// Row 0 and row h-1 have max inset, row h/2 has 0 inset.
		//
		// The slant runs from a tip row to the middle row — only (h-1)/2 rows —
		// so the inset is capped at that many cells. Above the cap the drawn
		// edge would move more than one column per row, and a slant drawn as a
		// single "/" or "\" per row chains corner to corner only at one column
		// per row: past it the outline breaks into gaps instead of reading as
		// one shape.
		if max := (h - 1) / 2; inset > max {
			inset = max
		}
		d := 2*row - (h - 1)
		if d < 0 {
			d = -d
		}
		return inset * d / (h - 1)
	}
	// Trapezoid: narrow at top (row 0), wide at bottom (row h-1).
	// Row 0 has max inset, row h-1 has 0 inset.
	return inset * (h - 1 - row) / (h - 1)
}

// rowInsetContains matches the renderers that draw a box whose rows are inset
// by RowLeftInset: the interior is that row's span, not the bounding box.
func rowInsetContains(s *Shape, px, py int) bool {
	x0, y0, w, h := s.Bounds()
	if px < x0 || px >= x0+w {
		return false
	}
	if py < y0 || py >= y0+h {
		return false
	}
	inset := s.RowLeftInset(py - y0)
	return px >= x0+inset && px < x0+w-inset
}

// diamondContains matches renderDiamondOutline's row geometry: the half-width
// shrinks linearly from the centre row to zero at the tips.
func diamondContains(s *Shape, px, py int) bool {
	x0, y0, w, h := s.Bounds()
	if py < y0 || py >= y0+h {
		return false
	}
	row := py - y0
	cx := x0 + (w-1)/2
	maxHalf := (w - 1) / 2
	d := 2*row - (h - 1)
	if d < 0 {
		d = -d
	}
	half := 0
	if h > 1 {
		half = (maxHalf*(h-1-d) + (h-1)/2) / (h - 1)
	} else {
		half = maxHalf
	}
	return px >= cx-half && px <= cx+half
}

// ellipseContains matches renderEllipseOutline's row geometry.
func ellipseContains(s *Shape, px, py int) bool {
	x0, y0, w, h := s.Bounds()
	if py < y0 || py >= y0+h {
		return false
	}
	row := py - y0
	cx := x0 + (w-1)/2
	halfW := float64(w-1) / 2
	ny := (2*float64(row) - float64(h-1)) / maxF(1, float64(h-1))
	v := 1 - ny*ny
	if v < 0 {
		v = 0
	}
	half := int(roundF(halfW * sqrtF(v)))
	return px >= cx-half && px <= cx+half
}

// parallelogramContains matches renderParallelogramOutline's geometry: the
// top edge is skewed right by h-1 cells relative to the bottom edge.
func parallelogramContains(s *Shape, px, py int) bool {
	x0, y0, w, h := s.Bounds()
	if py < y0 || py >= y0+h {
		return false
	}
	skew := h - 1
	if skew < 0 {
		skew = 0
	}
	// Shift of the left edge at this row: skew at the top, 0 at the bottom.
	shift := 0
	if h > 1 {
		shift = (skew*(y0+h-1-py) + (h-1)/2) / (h - 1)
	}
	left := x0 + shift
	return px >= left && px <= left+w-1
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func roundF(v float64) float64 {
	if v >= 0 {
		return float64(int(v + 0.5))
	}
	return float64(int(v - 0.5))
}

func sqrtF(v float64) float64 {
	if v <= 0 {
		return 0
	}
	// Newton's method; good enough for cell-sized geometry.
	x := v
	for i := 0; i < 20; i++ {
		x = (x + v/x) / 2
	}
	return x
}

// ConnectionPointWorldPos returns the world coordinates of a connection point.
func (s *Shape) ConnectionPointWorldPos(idx int) (int, int) {
	if idx < 0 || idx >= len(s.Connections) {
		// Default: center of each side
		switch idx {
		case 0: // top
			return s.X + s.Width/2, s.Y
		case 1: // right
			return s.X + s.Width, s.Y + s.Height/2
		case 2: // bottom
			return s.X + s.Width/2, s.Y + s.Height
		case 3: // left
			return s.X, s.Y + s.Height/2
		}
		return s.X, s.Y
	}
	cp := s.Connections[idx]
	// The offsets are absolute: OffsetX is measured from the shape's left edge
	// and OffsetY from its top edge. EnsureDefaultConnections stores the edge
	// coordinates the same way, and so does syncConnectionOffsets on resize.
	switch cp.Side {
	case SideTop:
		return s.X + cp.OffsetX, s.Y + cp.OffsetY
	case SideRight:
		return s.X + cp.OffsetX, s.Y + cp.OffsetY
	case SideBottom:
		return s.X + cp.OffsetX, s.Y + cp.OffsetY
	case SideLeft:
		return s.X + cp.OffsetX, s.Y + cp.OffsetY
	}
	return s.X, s.Y
}

// EnsureDefaultConnections adds the 4 default connection points if none exist.
func (s *Shape) EnsureDefaultConnections() {
	if len(s.Connections) == 0 {
		s.Connections = s.DefaultConnectionPoints()
	}
}

// DefaultConnectionPoints returns the four default connection points, one per
// side, at the middle of the shape's drawn edge. Shapes whose sides slant or
// curve (hexagon, trapezoid, cylinder) get their left and right points on the
// outline rather than on the bounding box, so a connector attaches to the shape
// it appears to touch.
func (s *Shape) DefaultConnectionPoints() []ConnectionPoint {
	_, _, w, h := s.Bounds()
	mid := h / 2
	inset := s.RowLeftInset(mid)
	return []ConnectionPoint{
		{Side: SideTop, OffsetX: w / 2, OffsetY: 0},
		{Side: SideRight, OffsetX: w - inset, OffsetY: mid},
		{Side: SideBottom, OffsetX: w / 2, OffsetY: h},
		{Side: SideLeft, OffsetX: inset, OffsetY: mid},
	}
}

// SnapConnectionPoint returns the connection point on the shape's drawn
// outline nearest to the world position (px, py), as offsets relative to the
// shape's top-left corner. The side is whichever edge of the bounding box is
// closest, and the offsets project the position onto that edge: the along-edge
// coordinate is kept (clamped into the edge's span) and the across-edge one is
// moved onto the outline, using RowLeftInset so a point on a slanted side sits
// on the border rather than inside the bounding box. It reports false when the
// position is farther than tolerance cells (Manhattan distance) from the
// bounding box, so callers can decide how close a click must be to count.
func (s *Shape) SnapConnectionPoint(px, py, tolerance int) (ConnectionPoint, bool) {
	_, _, w, h := s.Bounds()
	rx, ry := px-s.X, py-s.Y

	// Distance from the click to the bounding box: zero when inside it.
	dx, dy := 0, 0
	if rx < 0 {
		dx = -rx
	} else if rx > w-1 {
		dx = rx - (w - 1)
	}
	if ry < 0 {
		dy = -ry
	} else if ry > h-1 {
		dy = ry - (h - 1)
	}
	if dx+dy > tolerance {
		return ConnectionPoint{}, false
	}

	// The click clamped into the shape's rows and columns. The projection
	// keeps that coordinate along each edge and moves the other onto it; the
	// top and bottom spans shrink by the edge rows' insets so a point on a
	// hexagon's narrow top edge cannot land past the slanted corner.
	col := min(max(rx, 0), w-1)
	row := min(max(ry, 0), h-1)

	topInset := s.RowLeftInset(0)
	bottomInset := s.RowLeftInset(h - 1)
	candidates := []ConnectionPoint{
		{Side: SideTop, OffsetX: min(max(col, topInset), w-1-topInset), OffsetY: 0},
		{Side: SideRight, OffsetX: w - s.RowLeftInset(row), OffsetY: row},
		{Side: SideBottom, OffsetX: min(max(col, bottomInset), w-1-bottomInset), OffsetY: h},
		{Side: SideLeft, OffsetX: s.RowLeftInset(row), OffsetY: row},
	}
	best, bestDist := 0, -1
	for i, cp := range candidates {
		d := abs(cp.OffsetX-rx) + abs(cp.OffsetY-ry)
		if bestDist < 0 || d < bestDist {
			best, bestDist = i, d
		}
	}
	return candidates[best], true
}

// abs returns the absolute value of v.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// SidePointCount returns how many connection points the shape currently has
// on the given side.
func (s *Shape) SidePointCount(side Side) int {
	n := 0
	for _, cp := range s.Connections {
		if cp.Side == side {
			n++
		}
	}
	return n
}

// SidePointSpan returns the length of the given side in cells: the width for
// the top and bottom edges, the height for the left and right ones. It is the
// span connection-point offsets are spread along.
func (s *Shape) SidePointSpan(side Side) int {
	_, _, w, h := s.Bounds()
	if side == SideTop || side == SideBottom {
		return w
	}
	return h
}

// SpreadSideOffsets returns n offsets spread evenly along a side of span cells,
// in the range [1, span-1] — one cell clear of the corners. A single point sits
// at the middle of the side, matching DefaultConnectionPoints; more points are
// distributed evenly between the first and last interior cells. n is clamped to
// [0, span-1]: a side cannot hold more points than it has interior cells.
func SpreadSideOffsets(n, span int) []int {
	maxN := span - 1
	if maxN < 0 {
		maxN = 0
	}
	if n < 0 {
		n = 0
	}
	if n > maxN {
		n = maxN
	}
	if n == 0 {
		return nil
	}
	if n == 1 {
		return []int{span / 2}
	}
	out := make([]int, n)
	for i := range out {
		out[i] = 1 + i*(span-2)/(n-1)
	}
	return out
}

// SetSideConnectionCount sets the number of connection points on one side of
// the shape to n, spreading them evenly along that side. Points on the other
// sides are kept as they are, but the shape's point list is rebuilt around the
// changed side, so a surviving point's index in Connections can move.
//
// The returned map gives the old index to new index for every point that
// survived; indices of removed points (the tail of the side's previous points)
// are absent. Callers use it to renumber connector endpoints — see
// ReshapeConnections.
func (s *Shape) SetSideConnectionCount(side Side, n int) map[int]int {
	var old []int
	for i, cp := range s.Connections {
		if cp.Side == side {
			old = append(old, i)
		}
	}
	span := s.SidePointSpan(side)
	offsets := SpreadSideOffsets(n, span)
	n = len(offsets)

	_, _, w, h := s.Bounds()
	mapping := make(map[int]int, len(s.Connections))
	next := make([]ConnectionPoint, 0, len(s.Connections)+n)
	for i, cp := range s.Connections {
		if cp.Side == side {
			continue
		}
		mapping[i] = len(next)
		next = append(next, cp)
	}
	for j, off := range offsets {
		cp := ConnectionPoint{Side: side}
		switch side {
		case SideTop:
			cp.OffsetX, cp.OffsetY = off, 0
		case SideBottom:
			cp.OffsetX, cp.OffsetY = off, h
		case SideLeft:
			cp.OffsetX, cp.OffsetY = s.RowLeftInset(off), off
		case SideRight:
			cp.OffsetX, cp.OffsetY = w-s.RowLeftInset(off), off
		}
		// The j-th point that was already on this side keeps its identity and
		// follows the j-th spread slot; later slots are new points.
		if j < len(old) {
			mapping[old[j]] = len(next)
		}
		next = append(next, cp)
	}
	s.Connections = next
	if len(s.Connections) == 0 {
		s.Connections = nil
	}
	return mapping
}

// ReshapeConnections sets the number of connection points on one side of the
// shape and renumbers the connectors that reference its points: an endpoint on
// a surviving point follows that point to its new index, an endpoint on a
// removed point loses its connector, and the connector is dropped from the
// document. Endpoints that do not index into the point list at all (negative,
// relying on ConnectionPointWorldPos's default fallback) are left untouched.
// It returns the number of connectors removed.
func (d *Document) ReshapeConnections(shapeID string, side Side, n int) int {
	s := d.GetShape(shapeID)
	if s == nil {
		return 0
	}
	mapping := s.SetSideConnectionCount(side, n)
	kept := d.Connectors[:0]
	removed := 0
	for _, c := range d.Connectors {
		drop := false
		if c.FromShape == shapeID && c.FromPoint >= 0 {
			if np, ok := mapping[c.FromPoint]; ok {
				c.FromPoint = np
			} else {
				drop = true
			}
		}
		if !drop && c.ToShape == shapeID && c.ToPoint >= 0 {
			if np, ok := mapping[c.ToPoint]; ok {
				c.ToPoint = np
			} else {
				drop = true
			}
		}
		if drop {
			removed++
			continue
		}
		kept = append(kept, c)
	}
	d.Connectors = kept
	if removed > 0 {
		d.Dirty = true
	}
	return removed
}

// RemoveConnectionPoint removes the connection point at idx from a shape and
// renumbers the connectors that reference its points: an endpoint on a
// surviving point follows that point to its new index, and an endpoint on the
// removed point loses its connector, which is dropped from the document — the
// same drop logic ReshapeConnections applies to a reshaped side. Endpoints
// that do not index into the point list at all are left untouched. An
// out-of-range idx removes nothing. It returns the number of connectors
// removed.
func (d *Document) RemoveConnectionPoint(shapeID string, idx int) int {
	s := d.GetShape(shapeID)
	if s == nil || idx < 0 || idx >= len(s.Connections) {
		return 0
	}
	mapping := make(map[int]int, len(s.Connections))
	next := make([]ConnectionPoint, 0, len(s.Connections)-1)
	for i, cp := range s.Connections {
		if i == idx {
			continue
		}
		mapping[i] = len(next)
		next = append(next, cp)
	}
	s.Connections = next
	if len(s.Connections) == 0 {
		s.Connections = nil
	}
	d.Dirty = true
	kept := d.Connectors[:0]
	removed := 0
	for _, c := range d.Connectors {
		drop := false
		if c.FromShape == shapeID && c.FromPoint >= 0 {
			if np, ok := mapping[c.FromPoint]; ok {
				c.FromPoint = np
			} else {
				drop = true
			}
		}
		if !drop && c.ToShape == shapeID && c.ToPoint >= 0 {
			if np, ok := mapping[c.ToPoint]; ok {
				c.ToPoint = np
			} else {
				drop = true
			}
		}
		if drop {
			removed++
			continue
		}
		kept = append(kept, c)
	}
	d.Connectors = kept
	return removed
}
