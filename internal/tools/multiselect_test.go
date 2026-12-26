package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// TestAltClickAddsToSelection verifies a modified click adds a second shape to
// the selection instead of replacing it, and removes it again when clicked a
// second time.
func TestAltClickAddsToSelection(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	a := addRect(doc, 0, 0, 5, 4)
	b := addRect(doc, 8, 0, 5, 4)

	st.HandleMouse(MouseEvent{Type: MousePress, X: 2, Y: 2, Button: 0}, doc)
	if ids := st.SelectedIDs(); len(ids) != 1 || ids[0] != a.ID {
		t.Fatalf("after plain click: selected %v, want [%s]", ids, a.ID)
	}

	// Alt+click on the second shape adds it.
	st.HandleMouse(MouseEvent{Type: MousePress, X: 10, Y: 2, Button: 0, Alt: true}, doc)
	ids := st.SelectedIDs()
	if len(ids) != 2 || ids[0] != a.ID || ids[1] != b.ID {
		t.Fatalf("after alt+click: selected %v, want [%s %s]", ids, a.ID, b.ID)
	}

	// Alt+click on an already-selected shape removes it again.
	st.HandleMouse(MouseEvent{Type: MousePress, X: 10, Y: 2, Button: 0, Alt: true}, doc)
	ids = st.SelectedIDs()
	if len(ids) != 1 || ids[0] != a.ID {
		t.Fatalf("after second alt+click: selected %v, want [%s]", ids, a.ID)
	}
}

// TestAltClickDoesNotDrag verifies the modified click only changes the
// selection: it must not also start a move drag.
func TestAltClickDoesNotDrag(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 0, 0, 5, 4)

	st.HandleMouse(MouseEvent{Type: MousePress, X: 2, Y: 2, Button: 0, Alt: true}, doc)
	if st.IsDragging() {
		t.Error("alt+click should not start a drag")
	}
	st.HandleMouse(MouseEvent{Type: MouseMove, X: 6, Y: 6}, doc)
	if got := doc.GetShape(a.ID); got.X != 0 || got.Y != 0 {
		t.Errorf("shape moved to (%d,%d), want (0,0)", got.X, got.Y)
	}
}

// TestShiftClickTogglesSelection verifies the Shift modifier — what terminals
// with SGR mouse reporting send for Shift+click — toggles a shape in and out
// of the selection: clicking an unselected shape adds it, clicking a selected
// shape removes it, and the rest of the selection is untouched.
func TestShiftClickTogglesSelection(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	a := addRect(doc, 0, 0, 5, 4)
	b := addRect(doc, 8, 0, 5, 4)

	// A plain click selects a.
	st.HandleMouse(MouseEvent{Type: MousePress, X: 2, Y: 2, Button: 0}, doc)
	if ids := st.SelectedIDs(); len(ids) != 1 || ids[0] != a.ID {
		t.Fatalf("after plain click: selected %v, want [%s]", ids, a.ID)
	}

	// Shift+click on b adds it, keeping a.
	st.HandleMouse(MouseEvent{Type: MousePress, X: 10, Y: 2, Button: 0, Shift: true}, doc)
	ids := st.SelectedIDs()
	if len(ids) != 2 || ids[0] != a.ID || ids[1] != b.ID {
		t.Fatalf("after shift+click: selected %v, want [%s %s]", ids, a.ID, b.ID)
	}

	// Shift+click on the already-selected a removes it, keeping b.
	st.HandleMouse(MouseEvent{Type: MousePress, X: 2, Y: 2, Button: 0, Shift: true}, doc)
	ids = st.SelectedIDs()
	if len(ids) != 1 || ids[0] != b.ID {
		t.Fatalf("after second shift+click: selected %v, want [%s]", ids, b.ID)
	}
}

// TestShiftClickDoesNotDrag verifies the shift-modified click only changes the
// selection: it must not also start a move drag.
func TestShiftClickDoesNotDrag(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 0, 0, 5, 4)

	st.HandleMouse(MouseEvent{Type: MousePress, X: 2, Y: 2, Button: 0, Shift: true}, doc)
	if st.IsDragging() {
		t.Error("shift+click should not start a drag")
	}
	st.HandleMouse(MouseEvent{Type: MouseMove, X: 6, Y: 6}, doc)
	if got := doc.GetShape(a.ID); got.X != 0 || got.Y != 0 {
		t.Errorf("shape moved to (%d,%d), want (0,0)", got.X, got.Y)
	}
}

// TestDragSelectUsesBoundsIntersection verifies the marquee selects shapes it
// merely clips, not only shapes whose center it contains.
func TestDragSelectUsesBoundsIntersection(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	// A long shape (x 0..24, y 4..6) whose center (12,5) sits OUTSIDE the
	// rectangle below, but whose right end is inside it. Center-based selection
	// picks nothing here; bounds intersection picks the shape.
	wide := addRect(doc, 0, 4, 25, 3)
	// A shape entirely outside the rectangle: not selected.
	outside := addRect(doc, 40, 4, 4, 3)
	// A hidden shape overlapping the rectangle: not selected.
	hidden := addRect(doc, 21, 5, 2, 2)
	hidden.Hidden = true

	// The marquee starts in empty space and ends clipping the shape's end.
	st.HandleMouse(MouseEvent{Type: MousePress, X: 30, Y: 10, Button: 0}, doc)
	st.HandleMouse(MouseEvent{Type: MouseMove, X: 24, Y: 5}, doc)
	if !st.IsSelecting() {
		t.Fatal("drag-select did not start")
	}
	st.HandleMouse(MouseEvent{Type: MouseRelease, X: 24, Y: 5}, doc)

	ids := st.SelectedIDs()
	if len(ids) != 1 || ids[0] != wide.ID {
		t.Fatalf("selected %v, want [%s] (bounds intersection, deterministic order)", ids, wide.ID)
	}
	if st.isSelected(outside.ID) {
		t.Error("shape outside the rectangle was selected")
	}
	if st.isSelected(hidden.ID) {
		t.Error("hidden shape was selected")
	}
}

// TestDragSelectRectangleInAllDirections covers marquee drags started above and
// to the right of the target, where the raw start/end coords are reversed.
func TestDragSelectRectangleInAllDirections(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to struct{ x, y int }
	}{
		{"up-left", struct{ x, y int }{12, 12}, struct{ x, y int }{2, 2}},
		{"down-right", struct{ x, y int }{2, 2}, struct{ x, y int }{12, 12}},
	} {
		doc := model.NewDocument()
		st := NewSelectTool()
		st.Activate(doc)
		s := addRect(doc, 4, 4, 5, 4)

		st.HandleMouse(MouseEvent{Type: MousePress, X: tc.from.x, Y: tc.from.y, Button: 0}, doc)
		st.HandleMouse(MouseEvent{Type: MouseMove, X: tc.to.x, Y: tc.to.y}, doc)
		st.HandleMouse(MouseEvent{Type: MouseRelease, X: tc.to.x, Y: tc.to.y}, doc)

		ids := st.SelectedIDs()
		if len(ids) != 1 || ids[0] != s.ID {
			t.Errorf("%s: selected %v, want [%s]", tc.name, ids, s.ID)
		}
	}
}
