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
	ZIndex      int               `json:"zIndex"`
	// Source records the text a FIGlet banner was generated from, so a banner
	// can be re-edited (double-click in select mode). Empty for other shapes.
	Source string `json:"source,omitempty"`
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
	return &c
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
		s.Connections = []ConnectionPoint{
			{Side: SideTop, OffsetX: s.Width / 2, OffsetY: 0},
			{Side: SideRight, OffsetX: s.Width, OffsetY: s.Height / 2},
			{Side: SideBottom, OffsetX: s.Width / 2, OffsetY: s.Height},
			{Side: SideLeft, OffsetX: 0, OffsetY: s.Height / 2},
		}
	}
}
