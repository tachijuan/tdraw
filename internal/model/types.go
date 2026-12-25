package model

// ShapeType identifies the kind of shape object.
type ShapeType int

// The values are persisted as JSON numbers, so new types are appended rather
// than inserted: existing .tdraw files keep meaning the same shape.
const (
	ShapeRect ShapeType = iota
	ShapeText
	ShapeDiamond
	ShapeCircle
	ShapeEllipse
	ShapeParallelogram
	ShapeFreehand
	// The mermaid shapes below model the node kinds of Mermaid flowcharts:
	// A[[text]] (subroutine), A[(text)] (database), A{{text}} (preparation) and
	// A[/text\] (trapezoid).
	ShapeSubroutine
	ShapeCylinder
	ShapeHexagon
	ShapeTrapezoid
)

func (t ShapeType) String() string {
	switch t {
	case ShapeRect:
		return "rect"
	case ShapeText:
		return "text"
	case ShapeDiamond:
		return "diamond"
	case ShapeCircle:
		return "circle"
	case ShapeEllipse:
		return "ellipse"
	case ShapeParallelogram:
		return "parallelogram"
	case ShapeFreehand:
		return "freehand"
	case ShapeSubroutine:
		return "subroutine"
	case ShapeCylinder:
		return "cylinder"
	case ShapeHexagon:
		return "hexagon"
	case ShapeTrapezoid:
		return "trapezoid"
	default:
		return "unknown"
	}
}

// BorderStyle identifies the border character set for shapes.
type BorderStyle int

const (
	BorderNone BorderStyle = iota
	BorderSingle
	BorderDouble
	BorderRounded
	BorderASCII
	BorderHeavy
)

func (b BorderStyle) String() string {
	switch b {
	case BorderNone:
		return "none"
	case BorderSingle:
		return "single"
	case BorderDouble:
		return "double"
	case BorderRounded:
		return "rounded"
	case BorderASCII:
		return "ascii"
	case BorderHeavy:
		return "heavy"
	default:
		return "unknown"
	}
}

// Side identifies which side of a shape a connection point is on.
type Side int

const (
	SideTop Side = iota
	SideRight
	SideBottom
	SideLeft
)

func (s Side) String() string {
	switch s {
	case SideTop:
		return "top"
	case SideRight:
		return "right"
	case SideBottom:
		return "bottom"
	case SideLeft:
		return "left"
	default:
		return "unknown"
	}
}

// ConnectorStyle identifies the line style for connectors.
type ConnectorStyle int

const (
	ConnectorSolid ConnectorStyle = iota
	ConnectorDashed
	ConnectorDotted
)

func (c ConnectorStyle) String() string {
	switch c {
	case ConnectorSolid:
		return "solid"
	case ConnectorDashed:
		return "dashed"
	case ConnectorDotted:
		return "dotted"
	default:
		return "unknown"
	}
}

// BorderChars returns the border characters for a given BorderStyle.
// Returns [6]rune: top-left, top-right, bottom-left, bottom-right, horizontal, vertical.
func BorderChars(style BorderStyle) [6]rune {
	if asciiOnly {
		return asciiBorderChars(style)
	}
	switch style {
	case BorderSingle:
		return [6]rune{'┌', '┐', '└', '┘', '─', '│'}
	case BorderDouble:
		return [6]rune{'╔', '╗', '╚', '╝', '═', '║'}
	case BorderRounded:
		return [6]rune{'╭', '╮', '╰', '╯', '─', '│'}
	case BorderASCII:
		return [6]rune{'+', '+', '+', '+', '-', '|'}
	case BorderHeavy:
		return [6]rune{'┏', '┓', '┗', '┛', '━', '┃'}
	default:
		return [6]rune{' ', ' ', ' ', ' ', ' ', ' '}
	}
}

// asciiOnly selects the pure-ASCII drawing mode (Monodraw's "text mode"):
// every glyph the app draws is restricted to printable ASCII (32-127), so
// drawings survive copy-paste into plain-ASCII contexts.
var asciiOnly bool

// SetASCIIOnly switches between extended (Unicode box-drawing) and pure-ASCII
// glyph rendering.
func SetASCIIOnly(v bool) { asciiOnly = v }

// ASCIIOnly reports whether pure-ASCII glyph rendering is active.
func ASCIIOnly() bool { return asciiOnly }

// asciiBorderChars maps every border style onto a distinct pure-ASCII set.
func asciiBorderChars(style BorderStyle) [6]rune {
	switch style {
	case BorderSingle:
		return [6]rune{'+', '+', '+', '+', '-', '|'}
	case BorderDouble:
		return [6]rune{'#', '#', '#', '#', '=', '|'}
	case BorderRounded:
		return [6]rune{'(', ')', '(', ')', '-', '-'}
	case BorderHeavy:
		return [6]rune{'#', '#', '#', '#', '#', '#'}
	default:
		return [6]rune{' ', ' ', ' ', ' ', ' ', ' '}
	}
}
