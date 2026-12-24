package main

import (
	"testing"
)

func TestAppSendToBackAndBringToFront(t *testing.T) {
	m := newApp(t)

	// Two overlapping rectangles. Drawing leaves the select tool active with
	// the new shape selected, so the first one drawn ends up behind.
	m = drawRect(t, m, 5, 3, 14, 9)
	m = drawRect(t, m, 9, 5, 18, 11)
	if len(m.doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2", len(m.doc.Shapes))
	}
	backID := m.doc.Shapes[0].ID
	frontID := m.doc.Shapes[1].ID

	// Select the shape that is currently behind.
	m = sendKey(t, m, "v")
	m.sel.SetSelected(backID)

	// "]" brings the selected shape to the front.
	m = sendKey(t, m, "]")
	back := m.doc.GetShape(backID)
	if back == nil {
		t.Fatal("the back rectangle disappeared")
	}
	if front := m.doc.GetShape(frontID); back.ZIndex <= front.ZIndex {
		t.Errorf("\"]\": back ZIndex %d, want > front's %d", back.ZIndex, front.ZIndex)
	}

	// "[" sends it back below everything again.
	m = sendKey(t, m, "[")
	back = m.doc.GetShape(backID)
	if front := m.doc.GetShape(frontID); back.ZIndex >= front.ZIndex {
		t.Errorf("\"[\": back ZIndex %d, want < front's %d", back.ZIndex, front.ZIndex)
	}
}

func TestAppZOrderWithNoSelection(t *testing.T) {
	m := newApp(t)

	m = drawRect(t, m, 5, 3, 14, 9)
	m = drawRect(t, m, 9, 5, 18, 11)
	m = sendKey(t, m, "v")
	m.sel.SetSelected("")

	before := [2]int{m.doc.Shapes[0].ZIndex, m.doc.Shapes[1].ZIndex}
	m = sendKey(t, m, "]")
	m = sendKey(t, m, "[")

	if m.doc.Shapes[0].ZIndex != before[0] || m.doc.Shapes[1].ZIndex != before[1] {
		t.Errorf("z-order changed with no selection: %v -> %v",
			before, [2]int{m.doc.Shapes[0].ZIndex, m.doc.Shapes[1].ZIndex})
	}
}
