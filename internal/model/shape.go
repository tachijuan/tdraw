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
		// New shapes default to centered text; the enum order stays as-is for
		// JSON stability, the default is set explicitly here.
		TextAlign: AlignCenter,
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

// InteriorContains reports whether (px, py) lies inside the shape's visible
// outline. For rectangular shapes it is the bounding box; for diamonds,
// circles/ellipses and parallelograms it follows the drawn geometry, so fills
// and hit tests do not leak into the corners of the bounding box.
func (s *Shape) InteriorContains(px, py int) bool {
	switch s.Type {
	case ShapeDiamond:
		return diamondContains(s, px, py)
	case ShapeCircle, ShapeEllipse:
		return ellipseContains(s, px, py)
	case ShapeParallelogram:
		return parallelogramContains(s, px, py)
	default:
		return s.ContainsPoint(px, py)
	}
}

// diamondContains matches renderDiamondOutline's row geometry: the half-width
// shrinks linearly from the centre row to zero at the tips.
func diamondContains(s *Shape, px, py int) bool {
	x0, y0, w, h := s.Bounds()
	if py < y0 || py >= y0+h {
		return false
	}
	row := py - y0
	cx := x0 + (w-1)/2
	maxHalf := (w - 1) / 2
	d := 2*row - (h - 1)
	if d < 0 {
		d = -d
	}
	half := 0
	if h > 1 {
		half = (maxHalf*(h-1-d) + (h-1)/2) / (h - 1)
	} else {
		half = maxHalf
	}
	return px >= cx-half && px <= cx+half
}

// ellipseContains matches renderEllipseOutline's row geometry.
func ellipseContains(s *Shape, px, py int) bool {
	x0, y0, w, h := s.Bounds()
	if py < y0 || py >= y0+h {
		return false
	}
	row := py - y0
	cx := x0 + (w-1)/2
	halfW := float64(w-1) / 2
	ny := (2*float64(row) - float64(h-1)) / maxF(1, float64(h-1))
	v := 1 - ny*ny
	if v < 0 {
		v = 0
	}
	half := int(roundF(halfW * sqrtF(v)))
	return px >= cx-half && px <= cx+half
}

// parallelogramContains matches renderParallelogramOutline's geometry: the
// top edge is skewed right by h-1 cells relative to the bottom edge.
func parallelogramContains(s *Shape, px, py int) bool {
	x0, y0, w, h := s.Bounds()
	if py < y0 || py >= y0+h {
		return false
	}
	skew := h - 1
	if skew < 0 {
		skew = 0
	}
	// Shift of the left edge at this row: skew at the top, 0 at the bottom.
	shift := 0
	if h > 1 {
		shift = (skew*(y0+h-1-py) + (h-1)/2) / (h - 1)
	}
	left := x0 + shift
	return px >= left && px <= left+w-1
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func roundF(v float64) float64 {
	if v >= 0 {
		return float64(int(v + 0.5))
	}
	return float64(int(v - 0.5))
}

func sqrtF(v float64) float64 {
	if v <= 0 {
		return 0
	}
	// Newton's method; good enough for cell-sized geometry.
	x := v
	for i := 0; i < 20; i++ {
		x = (x + v/x) / 2
	}
	return x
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
