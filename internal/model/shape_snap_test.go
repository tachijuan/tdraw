package model

import "testing"

func TestSnapConnectionPointRect(t *testing.T) {
	s := NewShape(ShapeRect, 10, 20, 6, 4)

	// A click on the top edge projects onto it, keeping the column.
	cp, ok := s.SnapConnectionPoint(12, 20, 2)
	if !ok {
		t.Fatal("snap inside the bounding box should succeed")
	}
	if cp.Side != SideTop || cp.OffsetX != 2 || cp.OffsetY != 0 {
		t.Errorf("top snap = %+v, want top at offset (2,0)", cp)
	}

	// A click one cell right of the bounding box snaps onto the right edge,
	// which sits on the outline column X+Width.
	cp, ok = s.SnapConnectionPoint(17, 21, 2)
	if !ok {
		t.Fatal("snap just outside the bounding box should succeed")
	}
	if cp.Side != SideRight || cp.OffsetX != 6 || cp.OffsetY != 1 {
		t.Errorf("right snap = %+v, want right at offset (6,1)", cp)
	}

	// Beyond the tolerance the snap fails.
	if _, ok := s.SnapConnectionPoint(30, 21, 2); ok {
		t.Error("snap far outside the bounding box should fail")
	}
}

func TestSnapConnectionPointHexagon(t *testing.T) {
	s := NewShape(ShapeHexagon, 0, 0, 9, 5)
	// Row 1's left border is one column inside the bounding box.
	if inset := s.RowLeftInset(1); inset != 1 {
		t.Fatalf("test setup: row-1 inset = %d, want 1", inset)
	}

	// A click on the slanted border stays on it: the snapped offset follows
	// RowLeftInset rather than the bounding box column.
	cp, ok := s.SnapConnectionPoint(1, 1, 2)
	if !ok {
		t.Fatal("snap on the slanted border should succeed")
	}
	if cp.Side != SideLeft || cp.OffsetX != 1 || cp.OffsetY != 1 {
		t.Errorf("slanted snap = %+v, want left at offset (1,1)", cp)
	}

	// A click on the narrow top edge is kept inside the top row's span.
	cp, _ = s.SnapConnectionPoint(0, 0, 4)
	if cp.Side != SideTop || cp.OffsetX < 2 || cp.OffsetX > 6 {
		t.Errorf("top snap = %+v, want top with offset in [2,6]", cp)
	}
}
