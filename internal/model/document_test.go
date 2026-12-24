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
