package model

import "testing"

func TestTextAlignString(t *testing.T) {
	tests := []struct {
		align TextAlign
		want  string
	}{
		{AlignLeft, "left"},
		{AlignCenter, "center"},
		{AlignRight, "right"},
	}
	for _, tt := range tests {
		if got := tt.align.String(); got != tt.want {
			t.Errorf("TextAlign(%d).String() = %q, want %q", tt.align, got, tt.want)
		}
	}
}

func TestNextAlignCycles(t *testing.T) {
	seq := []TextAlign{AlignLeft, AlignCenter, AlignRight, AlignLeft}
	a := AlignLeft
	for _, want := range seq[1:] {
		a = NextAlign(a)
		if a != want {
			t.Fatalf("NextAlign cycle = %v, want %v", a, want)
		}
	}
}

// TestNewShapeDefaultsToCenteredAlign verifies the default text alignment of a
// new shape: centered, so typed text lands in the middle of the object.
func TestNewShapeDefaultsToCenteredAlign(t *testing.T) {
	for _, st := range []ShapeType{ShapeRect, ShapeText, ShapeDiamond} {
		s := NewShape(st, 0, 0, 5, 3)
		if s.TextAlign != AlignCenter {
			t.Errorf("NewShape(%v).TextAlign = %v, want %v", st, s.TextAlign, AlignCenter)
		}
	}
	if got := NewTextBox(0, 0, nil).TextAlign; got != AlignCenter {
		t.Errorf("NewTextBox().TextAlign = %v, want %v", got, AlignCenter)
	}
}

func TestNewTextBoxMinimumSize(t *testing.T) {
	s := NewTextBox(3, 4, nil)
	if s.Type != ShapeText {
		t.Fatalf("type = %v, want text", s.Type)
	}
	if s.X != 3 || s.Y != 4 {
		t.Errorf("position = (%d,%d), want (3,4)", s.X, s.Y)
	}
	if s.Width < MinTextBoxWidth || s.Height < MinTextBoxHeight {
		t.Errorf("size = %dx%d, want at least %dx%d", s.Width, s.Height, MinTextBoxWidth, MinTextBoxHeight)
	}
	if len(s.Content) != 1 || s.Content[0] != "" {
		t.Errorf("content = %#v, want one empty line", s.Content)
	}
	if !s.IsEmpty() {
		t.Error("IsEmpty() = false for empty text box")
	}
}

func TestGrowToFitText(t *testing.T) {
	s := NewTextBox(0, 0, []string{"hello", "world"})
	if s.Width != 7 { // 5 characters + 2 border columns
		t.Errorf("Width = %d, want 7", s.Width)
	}
	if s.Height != 4 { // 2 lines + 2 border rows
		t.Errorf("Height = %d, want 4", s.Height)
	}

	// Typing a longer line grows the box but never moves it.
	x, y := s.X, s.Y
	s.Content[0] = "a much longer line"
	if !s.GrowToFitText() {
		t.Fatal("GrowToFitText() = false, want true")
	}
	if want := 18 + 2; s.Width != want { // "a much longer line" is 18 cells + 2 border
		t.Errorf("Width = %d, want %d", s.Width, want)
	}
	if s.X != x || s.Y != y {
		t.Errorf("position moved to (%d,%d), want (%d,%d)", s.X, s.Y, x, y)
	}

	// Growing an already large enough box changes nothing.
	if s.GrowToFitText() {
		t.Error("GrowToFitText() = true on an unchanged shape")
	}
}

func TestGrowToFitTextMinimum(t *testing.T) {
	s := NewShape(ShapeText, 0, 0, MinTextBoxWidth, MinTextBoxHeight)
	s.SetContent([]string{"ab"})
	s.GrowToFitText()
	if s.Width != MinTextBoxWidth || s.Height != MinTextBoxHeight {
		t.Errorf("size = %dx%d, want %dx%d", s.Width, s.Height, MinTextBoxWidth, MinTextBoxHeight)
	}
}

func TestShrinkToFitText(t *testing.T) {
	s := NewTextBox(0, 0, []string{"hi"})
	s.Width, s.Height = 40, 20
	if !s.ShrinkToFitText() {
		t.Fatal("ShrinkToFitText() = false, want true")
	}
	if s.Width != MinTextBoxWidth || s.Height != MinTextBoxHeight {
		t.Errorf("size = %dx%d, want %dx%d (minimum)", s.Width, s.Height, MinTextBoxWidth, MinTextBoxHeight)
	}
}

func TestGrowToFitTextKeepsCustomConnections(t *testing.T) {
	s := NewShape(ShapeText, 0, 0, 5, 3)
	s.SetContent([]string{"x"})
	s.EnsureDefaultConnections()
	// A user-placed point on the right edge.
	s.Connections[1].OffsetX = 3

	s.GrowToFitText()

	if got := s.Connections[1].OffsetX; got != 3 {
		t.Errorf("custom right offset = %d, want it preserved (3)", got)
	}
	// The default top connection follows the new width.
	wantX, wantY := s.X+s.Width/2, s.Y
	if gotX, gotY := s.ConnectionPointWorldPos(0); gotX != wantX || gotY != wantY {
		t.Errorf("top connection = (%d,%d), want (%d,%d)", gotX, gotY, wantX, wantY)
	}
}

func TestGrowToFitTextIgnoresNonTextShapes(t *testing.T) {
	s := NewShape(ShapeRect, 0, 0, 5, 3)
	s.SetContent([]string{"a very long line of text indeed"})
	if s.GrowToFitText() {
		t.Error("GrowToFitText() = true for a rectangle")
	}
	if s.Width != 5 {
		t.Errorf("Width = %d, want unchanged 5", s.Width)
	}
}

func TestInnerGeometry(t *testing.T) {
	s := NewShape(ShapeText, 10, 20, 9, 5)
	s.BorderStyle = BorderSingle
	if got := s.InnerWidth(); got != 7 {
		t.Errorf("InnerWidth() = %d, want 7", got)
	}
	if got := s.InnerHeight(); got != 3 {
		t.Errorf("InnerHeight() = %d, want 3", got)
	}
	if got := s.InnerX(); got != 11 {
		t.Errorf("InnerX() = %d, want 11", got)
	}
	if got := s.InnerY(); got != 21 {
		t.Errorf("InnerY() = %d, want 21", got)
	}

	s.BorderStyle = BorderNone
	if got := s.InnerWidth(); got != 9 {
		t.Errorf("InnerWidth() with no border = %d, want 9", got)
	}
	if got := s.InnerX(); got != 10 {
		t.Errorf("InnerX() with no border = %d, want 10", got)
	}
	if got := s.InnerY(); got != 20 {
		t.Errorf("InnerY() with no border = %d, want 20", got)
	}
}

func TestSetContentAndText(t *testing.T) {
	s := NewShape(ShapeText, 0, 0, 5, 3)
	s.SetContent([]string{"one", "two"})
	if got := s.Text(); got != "one\ntwo" {
		t.Errorf("Text() = %q", got)
	}
	s.SetContent(nil)
	if len(s.Content) != 1 || s.Content[0] != "" {
		t.Errorf("content after SetContent(nil) = %#v", s.Content)
	}

	// SetContent must copy, not alias the caller's slice.
	src := []string{"a"}
	s.SetContent(src)
	src[0] = "b"
	if s.Content[0] != "a" {
		t.Errorf("SetContent aliased the caller's slice: %q", s.Content[0])
	}
}

func TestClonePreservesTextAlign(t *testing.T) {
	s := NewTextBox(0, 0, []string{"x"})
	s.TextAlign = AlignRight
	c := s.Clone()
	if c.TextAlign != AlignRight {
		t.Errorf("cloned align = %v, want right", c.TextAlign)
	}
	c.Content[0] = "y"
	if s.Content[0] != "x" {
		t.Error("Clone shares the content slice")
	}
}
