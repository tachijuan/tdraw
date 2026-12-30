package model

import (
	"testing"
)

func newBox(t *testing.T, id string) *Shape {
	t.Helper()
	s := NewShape(ShapeRect, 1, 1, 5, 3)
	if id != "" {
		s.ID = id
	}
	return s
}

// TestRemoveShapeWithMultipleConnectors covers the panic where splicing
// connectors inside a range loop advanced i past the end of the shrinking
// slice ("slice bounds out of range [2:1]") with 2+ matching connectors.
func TestRemoveShapeWithMultipleConnectors(t *testing.T) {
	d := NewDocument()
	s := newBox(t, "target")
	other := newBox(t, "other")
	d.AddShape(s)
	d.AddShape(other)

	// Three connectors reference "target" (two as FromShape, one as ToShape);
	// a fourth links the two boxes and must survive.
	for i := 0; i < 3; i++ {
		d.AddConnector(NewConnector("target", i, "other", i))
	}
	d.AddConnector(NewConnector("other", 0, "target", 1))

	d.RemoveShape("target")

	if len(d.Shapes) != 1 || d.Shapes[0].ID != "other" {
		t.Fatalf("shapes after removal = %+v, want only %q", d.Shapes, "other")
	}
	if len(d.Connectors) != 0 {
		t.Errorf("connectors after removal = %d, want 0", len(d.Connectors))
	}
	if !d.Dirty {
		t.Error("RemoveShape should mark the document dirty")
	}
}

// TestRemoveShapeLeavesNoDanglingReferences removes a shape that sits in the
// middle of a chain of connectors: all connectors touching it disappear and
// none of the survivors reference it.
func TestRemoveShapeLeavesNoDanglingReferences(t *testing.T) {
	d := NewDocument()
	for _, id := range []string{"a", "b", "c"} {
		d.AddShape(newBox(t, id))
	}
	d.AddConnector(NewConnector("a", 0, "b", 0))
	d.AddConnector(NewConnector("b", 0, "c", 0))
	d.AddConnector(NewConnector("c", 0, "a", 0))

	d.RemoveShape("b")

	if len(d.Connectors) != 1 {
		t.Fatalf("connectors = %d, want 1 (only c->a)", len(d.Connectors))
	}
	for _, cn := range d.Connectors {
		if cn.FromShape == "b" || cn.ToShape == "b" {
			t.Errorf("dangling connector %q references removed shape", cn.ID)
		}
	}
}

// TestRemoveShapeFromGroup checks group membership removal: the shape leaves
// the group and the other members are untouched.
func TestRemoveShapeFromGroup(t *testing.T) {
	d := NewDocument()
	ids := []string{"g1", "g2", "g3"}
	for _, id := range ids {
		d.AddShape(newBox(t, id))
	}
	gid := d.GroupShapes([]string{"g1", "g2", "g3"})

	d.RemoveShape("g2")

	members, ok := d.Groups[gid]
	if !ok {
		t.Fatal("group disappeared")
	}
	if len(members) != 2 || members[0] != "g1" || members[1] != "g3" {
		t.Errorf("group members = %v, want [g1 g3]", members)
	}
	if s := d.GetShape("g2"); s != nil {
		t.Error("shape g2 still in document")
	}
	if s := d.GetShape("g1"); s == nil || s.GroupID != gid {
		t.Error("shape g1 lost its group membership")
	}
}

// TestRemoveShapeInGroupKeepsOthers verifies removing one member of a group
// with other members keeps the rest (and does not corrupt the shared
// backing array through the in-place splice).
func TestRemoveShapeInGroupKeepsOthers(t *testing.T) {
	d := NewDocument()
	for _, id := range []string{"m1", "m2", "m3", "m4"} {
		d.AddShape(newBox(t, id))
	}
	gid := d.GroupShapes([]string{"m1", "m2", "m3", "m4"})

	d.RemoveShape("m3")

	members := d.Groups[gid]
	want := []string{"m1", "m2", "m4"}
	if len(members) != len(want) {
		t.Fatalf("group members = %v, want %v", members, want)
	}
	for i := range want {
		if members[i] != want[i] {
			t.Fatalf("group members = %v, want %v", members, want)
		}
	}
	if len(d.ShapesInGroup(gid)) != 3 {
		t.Errorf("ShapesInGroup = %d, want 3", len(d.ShapesInGroup(gid)))
	}
}

// TestRemoveShapeNotInGroupIsHarmless verifies removal of a shape with no
// connectors and no group membership still works.
func TestRemoveShapeNotInGroupIsHarmless(t *testing.T) {
	d := NewDocument()
	d.AddShape(newBox(t, "solo"))
	d.AddShape(newBox(t, "keep"))

	d.RemoveShape("solo")

	if len(d.Shapes) != 1 || d.Shapes[0].ID != "keep" {
		t.Errorf("shapes = %+v, want only %q", d.Shapes, "keep")
	}
	d.RemoveShape("missing")
	if len(d.Shapes) != 1 {
		t.Errorf("removing a nonexistent shape changed the document")
	}
}

// TestRemoveConnector covers the basic connector removal path.
func TestRemoveConnector(t *testing.T) {
	d := NewDocument()
	a, b := newBox(t, "a"), newBox(t, "b")
	d.AddShape(a)
	d.AddShape(b)
	c1 := NewConnector("a", 0, "b", 0)
	c2 := NewConnector("b", 0, "a", 0)
	d.AddConnector(c1)
	d.AddConnector(c2)

	d.RemoveConnector(c1.ID)

	if len(d.Connectors) != 1 || d.Connectors[0].ID != c2.ID {
		t.Errorf("connectors = %+v, want only %q", d.Connectors, c2.ID)
	}
	d.RemoveConnector("does-not-exist")
	if len(d.Connectors) != 1 {
		t.Error("removing a nonexistent connector changed the document")
	}
}

// TestGroupShapesCopiesIDs checks that the group's member slice is a copy of
// the caller's, so later mutation of the caller's slice cannot corrupt it.
func TestGroupShapesCopiesIDs(t *testing.T) {
	d := NewDocument()
	for _, id := range []string{"x", "y"} {
		d.AddShape(newBox(t, id))
	}
	ids := []string{"x", "y"}
	gid := d.GroupShapes(ids)

	ids[0] = "mutated"

	members := d.Groups[gid]
	if members[0] != "x" {
		t.Errorf("group members = %v, want [x y]", members)
	}
}

// TestTranslateConnectorWaypoints checks the moved-set connector pass used by
// the select tool's move: connectors with both endpoints moved get their
// waypoints translated exactly once; connectors with only one endpoint moved
// keep their waypoints (their routes re-anchor on the moved shape, which is
// what an automatically routed connector already does); connectors touching no
// moved shape are untouched and the document stays clean.
func TestTranslateConnectorWaypoints(t *testing.T) {
	d := NewDocument()
	for _, id := range []string{"a", "b", "c"} {
		d.AddShape(newBox(t, id))
	}
	both := NewConnector("a", 0, "b", 0)
	both.Verbatim = true
	both.Waypoints = []Point{{X: 10, Y: 10}, {X: 20, Y: 10}}
	one := NewConnector("a", 0, "c", 0)
	one.Verbatim = true
	one.Waypoints = []Point{{X: 30, Y: 30}}
	none := NewConnector("b", 0, "c", 0)
	none.Waypoints = []Point{{X: 40, Y: 40}}
	for _, c := range []*Connector{both, one, none} {
		d.AddConnector(c)
	}
	d.Dirty = false

	d.TranslateConnectorWaypoints(map[string]bool{"a": true, "b": true}, 5, -3)

	if got := d.GetConnector(both.ID).Waypoints; len(got) != 2 ||
		got[0] != (Point{X: 15, Y: 7}) || got[1] != (Point{X: 25, Y: 7}) {
		t.Errorf("both-endpoints connector waypoints = %+v, want [(15,7) (25,7)] (translated once)", got)
	}
	if got := d.GetConnector(one.ID).Waypoints; len(got) != 1 || got[0] != (Point{X: 30, Y: 30}) {
		t.Errorf("one-endpoint connector waypoints = %+v, want unchanged [(30,30)]", got)
	}
	if got := d.GetConnector(none.ID).Waypoints; len(got) != 1 || got[0] != (Point{X: 40, Y: 40}) {
		t.Errorf("untouched connector waypoints = %+v, want unchanged [(40,40)]", got)
	}
	if !d.Dirty {
		t.Error("TranslateConnectorWaypoints should mark the document dirty")
	}

	// A no-op translation (nothing moved) must not dirty the document.
	d.Dirty = false
	d.TranslateConnectorWaypoints(map[string]bool{"c": true}, 0, 0)
	if d.Dirty {
		t.Error("a translation that shifts nothing should not dirty the document")
	}
}
