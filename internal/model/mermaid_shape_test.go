package model

import "testing"

// The mermaid shapes (subroutine, cylinder, hexagon, trapezoid) extend the
// shape model with node kinds Mermaid flowcharts need. These tests cover their
// creation, their hit-testing geometry and their connection points.

func TestMermaidShapeTypesHaveNames(t *testing.T) {
	cases := []struct {
		typ  ShapeType
		want string
	}{
		{ShapeSubroutine, "subroutine"},
		{ShapeCylinder, "cylinder"},
		{ShapeHexagon, "hexagon"},
		{ShapeTrapezoid, "trapezoid"},
	}
	for _, tc := range cases {
		if got := tc.typ.String(); got != tc.want {
			t.Errorf("ShapeType(%d).String() = %q, want %q", tc.typ, got, tc.want)
		}
		s := NewShape(tc.typ, 0, 0, 10, 5)
		if s.Type != tc.typ {
			t.Errorf("NewShape kept type %v, want %v", s.Type, tc.typ)
		}
		if s.ID == "" {
			t.Errorf("%v: new shape has no id", tc.want)
		}
	}
}

// TestShapeTypeValuesAreStable guards the JSON representation: the type is
// persisted as a number, so appending a shape type must not renumber the ones
// before it.
func TestShapeTypeValuesAreStable(t *testing.T) {
	cases := []struct {
		typ  ShapeType
		want int
	}{
		{ShapeRect, 0},
		{ShapeText, 1},
		{ShapeDiamond, 2},
		{ShapeCircle, 3},
		{ShapeEllipse, 4},
		{ShapeParallelogram, 5},
		{ShapeFreehand, 6},
		{ShapeSubroutine, 7},
		{ShapeCylinder, 8},
		{ShapeHexagon, 9},
		{ShapeTrapezoid, 10},
	}
	for _, tc := range cases {
		if int(tc.typ) != tc.want {
			t.Errorf("%v = %d, want %d", tc.typ, tc.typ, tc.want)
		}
	}
}

// TestMermaidInteriorContainsFollowsTheOutline verifies the hit test tracks the
// drawn geometry: the corners of a hexagon's or trapezoid's bounding box are
// outside the shape, its widest rows are inside, and a straight-sided box like
// the subroutine keeps its whole interior.
func TestMermaidInteriorContainsFollowsTheOutline(t *testing.T) {
	const w, h = 16, 6

	hex := NewShape(ShapeHexagon, 4, 2, w, h)
	// The top and bottom rows are the narrow ones: their corners are outside.
	for _, p := range [][2]int{{4, 2}, {19, 2}, {4, 7}, {19, 7}} {
		if hex.InteriorContains(p[0], p[1]) {
			t.Errorf("hexagon corner (%d,%d) should be outside the outline", p[0], p[1])
		}
	}
	// The centre of the shape is inside on every row.
	for row := 0; row < h; row++ {
		if !hex.InteriorContains(4+w/2, 2+row) {
			t.Errorf("hexagon centre of row %d is outside", row)
		}
	}
	// Points outside the bounding box are never inside.
	if hex.InteriorContains(3, 4) || hex.InteriorContains(20, 4) || hex.InteriorContains(4, 1) || hex.InteriorContains(4, 8) {
		t.Error("hexagon accepts a point outside its bounding box")
	}

	trap := NewShape(ShapeTrapezoid, 0, 0, w, h)
	// A trapezoid is narrow at the top and wide at the bottom: the top corners
	// are outside while the bottom ones are inside.
	if trap.InteriorContains(0, 0) {
		t.Error("trapezoid top-left corner should be outside the slanted edge")
	}
	if !trap.InteriorContains(0, h-1) {
		t.Error("trapezoid bottom-left corner should be on the wide edge")
	}
	if trap.InteriorContains(1, 0) {
		t.Error("trapezoid row 0 should start further in than column 1")
	}

	// The hexagon is symmetric: mirrored rows have the same inset.
	for row := 0; row < h; row++ {
		a, b := hex.RowLeftInset(row), hex.RowLeftInset(h-1-row)
		if a != b {
			t.Errorf("hexagon rows %d and %d have different insets (%d, %d)", row, h-1-row, a, b)
		}
	}
	// The top row is the narrowest and the middle rows the widest.
	top, mid := hex.RowLeftInset(0), hex.RowLeftInset(h/2)
	if top <= mid {
		t.Errorf("hexagon top inset %d should be wider than the middle inset %d", top, mid)
	}
	if mid != 0 {
		t.Errorf("hexagon middle inset = %d, want 0 (the widest row spans the box)", mid)
	}

	sub := NewShape(ShapeSubroutine, 0, 0, w, h)
	// A subroutine is a box: its whole bounding box is interior.
	if !sub.InteriorContains(0, 0) || !sub.InteriorContains(w-1, h-1) {
		t.Error("subroutine should keep its whole box as interior")
	}
	if sub.InteriorContains(w, h) {
		t.Error("subroutine accepts a point past its box")
	}

	cyl := NewShape(ShapeCylinder, 0, 0, w, h)
	if cyl.RowLeftInset(0) != 1 || cyl.RowLeftInset(h-1) != 1 {
		t.Error("cylinder caps should narrow their first and last row by one cell")
	}
	if cyl.RowLeftInset(h/2) != 0 {
		t.Error("cylinder sides should be straight")
	}
	if cyl.InteriorContains(0, 0) {
		t.Error("cylinder cap corner should be outside the rounded cap")
	}
	if !cyl.InteriorContains(0, h/2) {
		t.Error("cylinder side should be interior")
	}
}

// TestMermaidShapesIgnoreDegenerateSizes checks the geometry helpers do not run
// off tiny shapes, which the renderer falls back to a plain box for.
func TestMermaidShapesIgnoreDegenerateSizes(t *testing.T) {
	for _, typ := range []ShapeType{ShapeSubroutine, ShapeCylinder, ShapeHexagon, ShapeTrapezoid} {
		s := NewShape(typ, 0, 0, 2, 2)
		if got := s.RowLeftInset(0); got != 0 {
			t.Errorf("%v: 2-wide inset = %d, want 0", typ, got)
		}
		if got := s.ContentInset(); got != 0 {
			t.Errorf("%v: 2-wide content inset = %d, want 0", typ, got)
		}
		s.InteriorContains(0, 0)
		s.InteriorContains(1, 1)
	}
}

// TestMermaidContentInsetKeepsTextInside checks the text area of the slanted
// shapes is narrowed so text cannot overlap the outline.
func TestMermaidContentInsetKeepsTextInside(t *testing.T) {
	for _, typ := range []ShapeType{ShapeHexagon, ShapeTrapezoid} {
		s := NewShape(typ, 0, 0, 20, 7)
		inset := s.ContentInset()
		if inset <= 0 {
			t.Fatalf("%v: content inset = %d, want more than 0", typ, inset)
		}
		// Every interior row the text can be drawn on is at least this wide.
		for row := 1; row < s.Height-1; row++ {
			edge := s.RowLeftInset(row)
			if inset < edge {
				t.Errorf("%v: content inset %d is narrower than the row %d edge inset %d", typ, inset, row, edge)
			}
		}
		// The text area stays usable.
		if s.InnerWidth()-2*inset < 1 {
			t.Errorf("%v: text area collapsed to %d columns", typ, s.InnerWidth()-2*inset)
		}
	}
	// Straight-sided shapes keep the full interior.
	for _, typ := range []ShapeType{ShapeRect, ShapeText, ShapeDiamond, ShapeCylinder, ShapeSubroutine} {
		if got := NewShape(typ, 0, 0, 20, 7).ContentInset(); got != 0 {
			t.Errorf("%v: content inset = %d, want 0", typ, got)
		}
	}
}

// TestDefaultConnectionPointsLandOnTheOutline verifies every shape gets four
// connection points, and that the slanted shapes' side points sit on the drawn
// edge rather than on the empty corner of their bounding box.
func TestDefaultConnectionPointsLandOnTheOutline(t *testing.T) {
	for _, typ := range []ShapeType{ShapeSubroutine, ShapeCylinder, ShapeHexagon, ShapeTrapezoid} {
		s := NewShape(typ, 5, 5, 16, 6)
		s.EnsureDefaultConnections()
		if len(s.Connections) != 4 {
			t.Fatalf("%v: %d connection points, want 4", typ, len(s.Connections))
		}

		seen := map[Side]bool{}
		for _, cp := range s.Connections {
			seen[cp.Side] = true
			if !s.InteriorContains(s.X+cp.OffsetX, s.Y+cp.OffsetY) {
				t.Errorf("%v: %s connection point at offset (%d,%d) is not on the shape",
					typ, cp.Side, cp.OffsetX, cp.OffsetY)
			}
		}
		for _, side := range []Side{SideTop, SideRight, SideBottom, SideLeft} {
			if !seen[side] {
				t.Errorf("%v: no %s connection point", typ, side)
			}
		}
	}
}

// TestDefaultConnectionPointsMatchTheOldRectGeometry keeps the four default
// points of a plain box where they have always been.
func TestDefaultConnectionPointsMatchTheOldRectGeometry(t *testing.T) {
	s := NewShape(ShapeRect, 3, 4, 10, 6)
	s.EnsureDefaultConnections()
	want := []ConnectionPoint{
		{Side: SideTop, OffsetX: 5, OffsetY: 0},
		{Side: SideRight, OffsetX: 10, OffsetY: 3},
		{Side: SideBottom, OffsetX: 5, OffsetY: 6},
		{Side: SideLeft, OffsetX: 0, OffsetY: 3},
	}
	for i, w := range want {
		if s.Connections[i] != w {
			t.Errorf("connection %d = %+v, want %+v", i, s.Connections[i], w)
		}
	}
	// The world positions are the edge midpoints.
	for i, want := range [][2]int{{8, 4}, {13, 7}, {8, 10}, {3, 7}} {
		x, y := s.ConnectionPointWorldPos(i)
		if x != want[0] || y != want[1] {
			t.Errorf("point %d at (%d,%d), want (%d,%d)", i, x, y, want[0], want[1])
		}
	}
}

// TestMermaidShapesConnect is an end-to-end check that a connector can attach
// to the new shapes: the document hands out default connection points for them
// and removing the shape takes its connectors with it.
func TestMermaidShapesConnect(t *testing.T) {
	doc := NewDocument()
	a := NewShape(ShapeCylinder, 0, 0, 12, 5)
	b := NewShape(ShapeHexagon, 30, 0, 12, 5)
	doc.AddShape(a)
	doc.AddShape(b)

	if len(a.Connections) != 4 || len(b.Connections) != 4 {
		t.Fatalf("added shapes have %d and %d connection points, want 4 each",
			len(a.Connections), len(b.Connections))
	}

	doc.Connectors = []Connector{{
		ID:        "c1",
		FromShape: a.ID,
		FromPoint: 0,
		ToShape:   b.ID,
		ToPoint:   0,
	}}
	doc.RemoveShape(a.ID)
	if len(doc.Connectors) != 0 {
		t.Errorf("removing a shape left %d connector(s)", len(doc.Connectors))
	}
}

// TestSlantedOutlineChainsRowToRow checks the slanted shapes' diagonals move at
// most one column per row, so the outline the renderer draws from the insets
// chains corner to corner instead of breaking into gaps: a slant of two columns
// per row draws a single "/" or "\" per row with a hole between them.
func TestSlantedOutlineChainsRowToRow(t *testing.T) {
	for _, typ := range []ShapeType{ShapeHexagon, ShapeTrapezoid} {
		for _, wh := range [][2]int{{16, 5}, {17, 5}, {18, 7}, {20, 6}, {40, 5}, {15, 10}, {30, 8}} {
			s := NewShape(typ, 0, 0, wh[0], wh[1])
			for row := 1; row < s.Height; row++ {
				d := s.RowLeftInset(row) - s.RowLeftInset(row-1)
				if d < 0 {
					d = -d
				}
				if d > 1 {
					t.Errorf("%v %dx%d: rows %d and %d insets differ by %d, want at most 1: "+
						"the drawn slant would break\n", typ, wh[0], wh[1], row-1, row, d)
				}
			}
		}
	}
}
