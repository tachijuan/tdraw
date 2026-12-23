package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

func press(x, y int) MouseEvent {
	return MouseEvent{Type: MousePress, X: x, Y: y, Button: 0}
}

func move(x, y int) MouseEvent {
	return MouseEvent{Type: MouseMove, X: x, Y: y, Button: 0}
}

func release(x, y int) MouseEvent {
	return MouseEvent{Type: MouseRelease, X: x, Y: y, Button: 0}
}

func TestRectToolIdentity(t *testing.T) {
	rt := NewRectTool()
	if rt.Name() != "Rectangle" {
		t.Errorf("Name() = %q", rt.Name())
	}
	if rt.Key() != "r" {
		t.Errorf("Key() = %q, want \"r\"", rt.Key())
	}
	if rt.CursorShape() == 0 {
		t.Error("CursorShape() should not be zero")
	}
	if rt.BorderStyle() != model.BorderSingle {
		t.Errorf("default border = %s, want single", rt.BorderStyle())
	}
}

func TestRectToolSatisfiesTool(t *testing.T) {
	var _ Tool = NewRectTool()
	var _ Tool = NewSelectTool()
}

func TestRectToolCreatesShape(t *testing.T) {
	doc := model.NewDocument()
	rt := NewRectTool()
	rt.Activate(doc)

	rt.HandleMouse(press(5, 5), doc)
	if !rt.IsDrawing() {
		t.Fatal("tool should be drawing after press")
	}
	if rt.Preview() == nil {
		t.Fatal("Preview should be non-nil during a drag")
	}

	rt.HandleMouse(move(9, 8), doc)
	p := rt.Preview()
	if p == nil {
		t.Fatal("Preview should be non-nil during a drag")
	}
	if p.X != 5 || p.Y != 5 || p.Width != 5 || p.Height != 4 {
		t.Fatalf("preview = (%d,%d,%d,%d), want (5,5,5,4)", p.X, p.Y, p.Width, p.Height)
	}
	if p.Type != model.ShapeRect {
		t.Errorf("preview type = %s", p.Type)
	}
	if p.BorderStyle != model.BorderSingle {
		t.Errorf("preview border = %s", p.BorderStyle)
	}
	if len(doc.Shapes) != 0 {
		t.Fatalf("shape added before release: %d", len(doc.Shapes))
	}

	rt.HandleMouse(release(9, 8), doc)
	if rt.IsDrawing() {
		t.Error("tool should not be drawing after release")
	}
	if len(doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want 1", len(doc.Shapes))
	}
	s := &doc.Shapes[0]
	if s.X != 5 || s.Y != 5 || s.Width != 5 || s.Height != 4 {
		t.Errorf("shape = (%d,%d,%d,%d), want (5,5,5,4)", s.X, s.Y, s.Width, s.Height)
	}
	if !doc.Dirty {
		t.Error("document should be dirty after adding a shape")
	}
	if len(s.Connections) != 4 {
		t.Errorf("got %d default connection points, want 4", len(s.Connections))
	}
}

func TestRectToolNormalizesReversedDrag(t *testing.T) {
	doc := model.NewDocument()
	rt := NewRectTool()
	rt.Activate(doc)

	rt.HandleMouse(press(9, 8), doc)
	rt.HandleMouse(move(5, 5), doc)
	rt.HandleMouse(release(5, 5), doc)

	if len(doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want 1", len(doc.Shapes))
	}
	s := &doc.Shapes[0]
	if s.X != 5 || s.Y != 5 || s.Width != 5 || s.Height != 4 {
		t.Errorf("shape = (%d,%d,%d,%d), want (5,5,5,4)", s.X, s.Y, s.Width, s.Height)
	}
}

func TestRectToolEnforcesMinimumSize(t *testing.T) {
	cases := []struct {
		name string
		from [2]int
		to   [2]int
	}{
		{"single click", [2]int{4, 4}, [2]int{4, 4}},
		{"two cells wide", [2]int{4, 4}, [2]int{5, 4}},
		{"two cells tall", [2]int{4, 4}, [2]int{4, 5}},
		{"uphill drag too small", [2]int{6, 6}, [2]int{5, 5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := model.NewDocument()
			rt := NewRectTool()
			rt.Activate(doc)
			rt.HandleMouse(press(tc.from[0], tc.from[1]), doc)
			rt.HandleMouse(move(tc.to[0], tc.to[1]), doc)
			rt.HandleMouse(release(tc.to[0], tc.to[1]), doc)

			if len(doc.Shapes) != 1 {
				t.Fatalf("got %d shapes, want 1", len(doc.Shapes))
			}
			s := &doc.Shapes[0]
			if s.Width < MinShapeSize || s.Height < MinShapeSize {
				t.Errorf("shape is %dx%d, want at least %dx%d", s.Width, s.Height, MinShapeSize, MinShapeSize)
			}
			if s.X != tc.from[0] || s.Y != tc.from[1] {
				// A rightward/downward drag anchors at the press point; an
				// inverted drag anchors at the top-left of the span.
				t.Logf("shape anchored at (%d,%d) from press (%d,%d)", s.X, s.Y, tc.from[0], tc.from[1])
			}
		})
	}
}

func TestRectToolPreviewNilWhenIdle(t *testing.T) {
	rt := NewRectTool()
	doc := model.NewDocument()
	rt.Activate(doc)
	if rt.Preview() != nil {
		t.Error("Preview should be nil when not drawing")
	}
	rt.HandleMouse(release(3, 3), doc)
	if len(doc.Shapes) != 0 {
		t.Error("release without a press should not create a shape")
	}
}

func TestRectToolIgnoresOtherButtons(t *testing.T) {
	doc := model.NewDocument()
	rt := NewRectTool()
	rt.Activate(doc)

	rt.HandleMouse(MouseEvent{Type: MousePress, X: 1, Y: 1, Button: 2}, doc)
	if rt.IsDrawing() {
		t.Error("right button should not start a drag")
	}
	rt.HandleMouse(release(4, 4), doc)
	if len(doc.Shapes) != 0 {
		t.Errorf("got %d shapes, want 0", len(doc.Shapes))
	}
}

func TestRectToolTakeCreated(t *testing.T) {
	doc := model.NewDocument()
	rt := NewRectTool()
	rt.Activate(doc)

	if rt.TakeCreated() != nil {
		t.Error("TakeCreated should be nil before any drag")
	}
	rt.HandleMouse(press(0, 0), doc)
	rt.HandleMouse(release(3, 3), doc)

	s := rt.TakeCreated()
	if s == nil {
		t.Fatal("TakeCreated should return the created shape")
	}
	if doc.GetShape(s.ID) == nil {
		t.Error("created shape should be in the document")
	}
	if rt.TakeCreated() != nil {
		t.Error("TakeCreated should clear the created shape")
	}
}

func TestRectToolEscapeCancelsDrag(t *testing.T) {
	doc := model.NewDocument()
	rt := NewRectTool()
	rt.Activate(doc)

	rt.HandleMouse(press(2, 2), doc)
	if rt.HandleKey("escape", doc) != nil {
		t.Error("HandleKey should return nil to stay on the tool")
	}
	if rt.IsDrawing() {
		t.Error("escape should cancel the drag")
	}
	rt.HandleMouse(release(6, 6), doc)
	if len(doc.Shapes) != 0 {
		t.Errorf("cancelled drag created %d shapes", len(doc.Shapes))
	}
}

func TestRectToolCyclesBorderStyle(t *testing.T) {
	rt := NewRectTool()
	doc := model.NewDocument()
	rt.Activate(doc)

	seen := map[model.BorderStyle]bool{rt.BorderStyle(): true}
	for i := 0; i < len(borderStyleOrder); i++ {
		rt.HandleKey("b", doc)
		seen[rt.BorderStyle()] = true
	}
	if len(seen) != len(borderStyleOrder) {
		t.Errorf("cycled through %d distinct border styles, want %d", len(seen), len(borderStyleOrder))
	}
	if rt.BorderStyle() != model.BorderSingle {
		t.Errorf("border should wrap around to single, got %s", rt.BorderStyle())
	}
}

func TestRectToolSetStyleAppliedToNewShapes(t *testing.T) {
	doc := model.NewDocument()
	rt := NewRectTool()
	rt.Activate(doc)
	rt.SetStyle('░', "196", "235", true)
	rt.SetBorderStyle(model.BorderDouble)

	rt.HandleMouse(press(0, 0), doc)
	rt.HandleMouse(release(4, 4), doc)

	s := &doc.Shapes[0]
	if s.FillChar != '░' || s.FGColor != "196" || s.BGColor != "235" || !s.Shadow {
		t.Errorf("style not applied: %#v", s)
	}
	if s.BorderStyle != model.BorderDouble {
		t.Errorf("border = %s, want double", s.BorderStyle)
	}
}

func TestRectToolDeactivateResets(t *testing.T) {
	doc := model.NewDocument()
	rt := NewRectTool()
	rt.Activate(doc)
	rt.HandleMouse(press(1, 1), doc)
	rt.Deactivate(doc)

	if rt.IsDrawing() {
		t.Error("Deactivate should cancel the drag")
	}
	rt.HandleMouse(release(5, 5), doc)
	if len(doc.Shapes) != 0 {
		t.Errorf("drag survived Deactivate: %d shapes", len(doc.Shapes))
	}
}

func TestRectToolHandlesNilDocument(t *testing.T) {
	rt := NewRectTool()
	rt.Activate(nil)
	rt.HandleMouse(press(0, 0), nil)
	rt.HandleMouse(release(3, 3), nil) // must not panic
	if rt.IsDrawing() {
		t.Error("release should end the drag even without a document")
	}
}

func TestNormalizeRect(t *testing.T) {
	cases := []struct {
		x0, y0, x1, y1 int
		want           [4]int
	}{
		{0, 0, 4, 4, [4]int{0, 0, 5, 5}},
		{4, 4, 0, 0, [4]int{0, 0, 5, 5}},
		{4, 0, 0, 4, [4]int{0, 0, 5, 5}},
		{0, 4, 4, 0, [4]int{0, 0, 5, 5}},
		{2, 2, 2, 2, [4]int{2, 2, 3, 3}},
		{7, 7, 7, 8, [4]int{7, 7, 3, 3}},
	}
	for _, tc := range cases {
		gx, gy, gw, gh := normalizeRect(tc.x0, tc.y0, tc.x1, tc.y1)
		got := [4]int{gx, gy, gw, gh}
		if got != tc.want {
			t.Errorf("normalizeRect(%d,%d,%d,%d) = %v, want %v",
				tc.x0, tc.y0, tc.x1, tc.y1, got, tc.want)
		}
	}
}

func TestRectToolWithToolManager(t *testing.T) {
	doc := model.NewDocument()
	sel := NewSelectTool()
	rt := NewRectTool()
	tm := NewToolManager(sel, rt)

	tm.SetActive("r", doc)
	if tm.Active().Key() != "r" {
		t.Fatalf("active tool = %v", tm.Active())
	}
	tm.Active().HandleMouse(press(0, 0), doc)
	tm.Active().HandleMouse(release(3, 3), doc)

	tm.SetActive("v", doc)
	if tm.Active().Key() != "v" {
		t.Fatalf("active tool = %v", tm.Active())
	}
	if len(doc.Shapes) != 1 {
		t.Errorf("got %d shapes, want 1", len(doc.Shapes))
	}
}
