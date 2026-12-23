package model

import "unicode/utf8"

// TextAlign describes how text is positioned horizontally inside a shape.
type TextAlign int

const (
	AlignLeft TextAlign = iota
	AlignCenter
	AlignRight
)

func (a TextAlign) String() string {
	switch a {
	case AlignLeft:
		return "left"
	case AlignCenter:
		return "center"
	case AlignRight:
		return "right"
	default:
		return "unknown"
	}
}

// TextAlignValues lists the valid alignment values in cycling order.
var TextAlignValues = []TextAlign{AlignLeft, AlignCenter, AlignRight}

// NextAlign returns the next alignment value, wrapping around.
func NextAlign(a TextAlign) TextAlign {
	for i, v := range TextAlignValues {
		if v == a {
			return TextAlignValues[(i+1)%len(TextAlignValues)]
		}
	}
	return AlignLeft
}

// Minimum text box size, including the border.
const (
	MinTextBoxWidth  = 5
	MinTextBoxHeight = 3
)

// BorderThickness returns how many cells the border adds to each axis (0 or 1).
func (b BorderStyle) BorderThickness() int {
	if b == BorderNone {
		return 0
	}
	return 1
}

// InnerWidth returns the usable text width of the shape (border excluded).
func (s *Shape) InnerWidth() int {
	w := s.Width - 2*s.BorderStyle.BorderThickness()
	if w < 0 {
		w = 0
	}
	return w
}

// InnerHeight returns the usable text height of the shape (border excluded).
func (s *Shape) InnerHeight() int {
	h := s.Height - 2*s.BorderStyle.BorderThickness()
	if h < 0 {
		h = 0
	}
	return h
}

// InnerX returns the world X of the first interior cell.
func (s *Shape) InnerX() int { return s.X + s.BorderStyle.BorderThickness() }

// InnerY returns the world Y of the first interior cell.
func (s *Shape) InnerY() int { return s.Y + s.BorderStyle.BorderThickness() }

// TextWidth returns the display width of the widest content line, in runes.
func (s *Shape) TextWidth() int {
	w := 0
	for _, line := range s.Content {
		if n := utf8.RuneCountInString(line); n > w {
			w = n
		}
	}
	return w
}

// FitSize returns the size (width, height) needed to hold the shape's content,
// honouring the minimum text box size.
func (s *Shape) FitSize() (w, h int) {
	border := s.BorderStyle.BorderThickness() * 2
	w = s.TextWidth() + border
	h = len(s.Content) + border
	if w < MinTextBoxWidth {
		w = MinTextBoxWidth
	}
	if h < MinTextBoxHeight {
		h = MinTextBoxHeight
	}
	return w, h
}

// GrowToFitText grows the shape so its content fits, without ever shrinking it.
// Text is never clipped by editing, but a box the user manually enlarged stays
// as large as they made it. Default connection point offsets are kept in sync.
// It reports whether the shape changed.
func (s *Shape) GrowToFitText() bool {
	if s.Type != ShapeText {
		return false
	}
	oldW, oldH := s.Width, s.Height
	wantW, wantH := s.FitSize()
	if wantW > s.Width {
		s.Width = wantW
	}
	if wantH > s.Height {
		s.Height = wantH
	}
	if s.Width == oldW && s.Height == oldH {
		return false
	}
	s.syncConnectionOffsets(oldW, oldH)
	return true
}

// ShrinkToFitText shrinks the shape to exactly fit its content, down to the
// minimum text box size.
func (s *Shape) ShrinkToFitText() bool {
	if s.Type != ShapeText {
		return false
	}
	oldW, oldH := s.Width, s.Height
	wantW, wantH := s.FitSize()
	s.Width, s.Height = wantW, wantH
	if s.Width == oldW && s.Height == oldH {
		return false
	}
	s.syncConnectionOffsets(oldW, oldH)
	return true
}

// syncConnectionOffsets keeps default connection points centred on the edges
// after a resize. Only offsets that still describe the previous edge geometry
// are touched, so user-placed custom points survive.
func (s *Shape) syncConnectionOffsets(oldW, oldH int) {
	for i := range s.Connections {
		cp := &s.Connections[i]
		switch cp.Side {
		case SideTop, SideBottom:
			if cp.OffsetX == oldW/2 {
				cp.OffsetX = s.Width / 2
			}
			if cp.Side == SideTop {
				cp.OffsetY = 0
			} else if cp.OffsetY == oldH {
				cp.OffsetY = s.Height
			}
		case SideLeft, SideRight:
			if cp.OffsetY == oldH/2 {
				cp.OffsetY = s.Height / 2
			}
			if cp.Side == SideLeft {
				cp.OffsetX = 0
			} else if cp.OffsetX == oldW {
				cp.OffsetX = s.Width
			}
		}
	}
}

// ResizeTo changes the shape's size, keeping default connection points on the
// edges. User-placed custom connection points are left untouched.
func (s *Shape) ResizeTo(w, h int) {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	oldW, oldH := s.Width, s.Height
	s.Width, s.Height = w, h
	if w != oldW || h != oldH {
		s.syncConnectionOffsets(oldW, oldH)
	}
}

// SetContent replaces the shape's text content and normalises it. A nil or
// empty slice becomes a single empty line so text boxes are never zero-height.
func (s *Shape) SetContent(lines []string) {
	if len(lines) == 0 {
		s.Content = []string{""}
		return
	}
	out := make([]string, len(lines))
	copy(out, lines)
	s.Content = out
}

// Text returns the content joined by newlines.
func (s *Shape) Text() string {
	text := ""
	for i, line := range s.Content {
		if i > 0 {
			text += "\n"
		}
		text += line
	}
	return text
}

// IsEmpty reports whether the shape has no visible text.
func (s *Shape) IsEmpty() bool {
	for _, line := range s.Content {
		if line != "" {
			return false
		}
	}
	return true
}

// TextCursor is a caret position inside a shape's text content.
// Line and Col are offsets into the shape's Content slice.
type TextCursor struct {
	Line int `json:"line"`
	Col  int `json:"col"`
}

// NewTextBox creates a text box shape at (x, y) with the given content.
// Its size is always large enough to hold the content.
func NewTextBox(x, y int, lines []string) *Shape {
	s := NewShape(ShapeText, x, y, MinTextBoxWidth, MinTextBoxHeight)
	s.SetContent(lines)
	s.GrowToFitText()
	return s
}
