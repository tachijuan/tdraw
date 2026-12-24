// Package connector computes the routes of connectors between the connection
// points of two shapes.
//
// The package is pure geometry: it deals in points, rectangles and directions
// and knows nothing about documents, shapes or terminals. Callers translate
// their own coordinates into a pair of endpoints plus the direction each
// endpoint exits in, and get back the list of cells the connector passes
// through.
//
// Two routing styles are supported:
//
//   - RouteOrthogonal builds right-angle paths out of horizontal and vertical
//     segments (a simple channel router).
//   - RouteStaircase builds diagonal paths using single-cell steps.
package connector

import "strconv"

// Pt is a cell coordinate.
type Pt struct {
	X, Y int
}

// Rect is an axis-aligned rectangle used as a routing obstacle. X and Y are the
// top-left corner, W and H the size.
type Rect struct {
	X, Y, W, H int
}

// Contains reports whether (x, y) lies inside the rectangle. The rectangle is
// half-open on its right and bottom edges, matching model.Shape.ContainsPoint.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// ContainsPt reports whether p lies inside the rectangle.
func (r Rect) ContainsPt(p Pt) bool { return r.Contains(p.X, p.Y) }

// Inflated returns a copy of the rectangle grown by n cells on every side.
func (r Rect) Inflated(n int) Rect {
	return Rect{X: r.X - n, Y: r.Y - n, W: r.W + 2*n, H: r.H + 2*n}
}

// String renders the rectangle for debugging.
func (r Rect) String() string {
	return "[" + strconv.Itoa(r.X) + "," + strconv.Itoa(r.Y) + " " +
		strconv.Itoa(r.W) + "x" + strconv.Itoa(r.H) + "]"
}

// Dir is a direction along the grid. The constants share their ordering with
// model.Side so that the side a connection point sits on can be converted to
// the direction a connector leaving that point travels in.
type Dir int

const (
	// DirUp points towards decreasing Y.
	DirUp Dir = iota
	// DirRight points towards increasing X.
	DirRight
	// DirDown points towards increasing Y.
	DirDown
	// DirLeft points towards decreasing X.
	DirLeft
)

// String returns the name of the direction.
func (d Dir) String() string {
	switch d {
	case DirUp:
		return "up"
	case DirRight:
		return "right"
	case DirDown:
		return "down"
	case DirLeft:
		return "left"
	default:
		return "unknown"
	}
}

// Vector returns the single-cell step of the direction.
func (d Dir) Vector() Pt {
	switch d {
	case DirUp:
		return Pt{0, -1}
	case DirRight:
		return Pt{1, 0}
	case DirDown:
		return Pt{0, 1}
	case DirLeft:
		return Pt{-1, 0}
	default:
		return Pt{0, 0}
	}
}

// Opposite returns the direction pointing the other way.
func (d Dir) Opposite() Dir {
	switch d {
	case DirUp:
		return DirDown
	case DirRight:
		return DirLeft
	case DirDown:
		return DirUp
	case DirLeft:
		return DirRight
	default:
		return d
	}
}

// DirFromSide converts a shape side to the direction a connector leaving a
// connection point on that side travels in. The argument is a model.Side, whose
// ordering (top, right, bottom, left) matches Dir's.
func DirFromSide(side int) Dir {
	switch Dir(side) {
	case DirUp, DirRight, DirDown, DirLeft:
		return Dir(side)
	default:
		return DirUp
	}
}

// RouteStyle selects the shape of a computed connector route.
type RouteStyle int

const (
	// RouteOrthogonal routes with right-angle segments.
	RouteOrthogonal RouteStyle = iota
	// RouteStaircase routes with single-cell diagonal steps.
	RouteStaircase
)

// String returns the name of the route style.
func (s RouteStyle) String() string {
	switch s {
	case RouteOrthogonal:
		return "orthogonal"
	case RouteStaircase:
		return "staircase"
	default:
		return "unknown"
	}
}

// Seg is a straight, axis-aligned or diagonal segment between two adjacent
// points of a route.
type Seg struct {
	From, To Pt
}

// Segments splits a route into the consecutive pairs of points it visits.
// Repeated points (which describe no segment) are skipped.
func Segments(path []Pt) []Seg {
	segs := make([]Seg, 0, len(path))
	for i := 0; i+1 < len(path); i++ {
		if path[i] == path[i+1] {
			continue
		}
		segs = append(segs, Seg{From: path[i], To: path[i+1]})
	}
	return segs
}

// Route computes a path between two points, avoiding the given obstacles.
//
// The endpoint directions are inferred from the relative position of the two
// points: the connector leaves the source pointing along the dominant axis
// towards the target and arrives at the target from the same axis. Use
// RouteDirs when the real exit directions are known.
func Route(from, to Pt, obstacles []Rect, style RouteStyle) []Pt {
	fd, td := inferDirections(from, to)
	return RouteDirs(from, to, fd, td, obstacles, style)
}

// RouteVia builds a path from -> waypoints... -> to, avoiding obstacles.
//
// The first segment leaves `from` along fromDir and the last one arrives at
// `to` along toDir; segments between waypoints use geometry-inferred
// directions. Consecutive segments are joined without duplicating the corner
// cell they share. An empty waypoint list is equivalent to RouteDirs.
func RouteVia(from Pt, waypoints []Pt, to Pt, fromDir, toDir Dir, obstacles []Rect, style RouteStyle) []Pt {
	if len(waypoints) == 0 {
		return RouteDirs(from, to, fromDir, toDir, obstacles, style)
	}
	out := make([]Pt, 0, len(waypoints)+2)
	out = append(out, from)

	// First segment: anchored at the real exit direction of `from`.
	seg := RouteDirs(from, waypoints[0], fromDir, inferArrival(from, waypoints[0]), obstacles, style)
	out = append(out, seg[1:]...)

	// Middle segments: directions inferred from geometry.
	for i := 1; i < len(waypoints); i++ {
		seg = Route(waypoints[i-1], waypoints[i], obstacles, style)
		out = append(out, seg[1:]...)
	}

	// Final segment: anchored at the arrival direction of `to`.
	seg = RouteDirs(waypoints[len(waypoints)-1], to, inferDeparture(waypoints[len(waypoints)-1], to), toDir, obstacles, style)
	out = append(out, seg[1:]...)

	return dedupe(out)
}

// inferArrival guesses the direction a route is travelling in when it reaches
// p from q, for waypoint segments where no explicit direction is known.
func inferArrival(q, p Pt) Dir {
	dx, dy := p.X-q.X, p.Y-q.Y
	switch {
	case abs(dx) >= abs(dy):
		if dx >= 0 {
			return DirLeft
		}
		return DirRight
	default:
		if dy >= 0 {
			return DirUp
		}
		return DirDown
	}
}

// inferDeparture guesses the direction a route leaves q towards p.
func inferDeparture(q, p Pt) Dir {
	dx, dy := p.X-q.X, p.Y-q.Y
	switch {
	case abs(dx) >= abs(dy):
		if dx >= 0 {
			return DirRight
		}
		return DirLeft
	default:
		if dy >= 0 {
			return DirDown
		}
		return DirUp
	}
}

// RouteDirs is Route with explicit exit directions for the two endpoints.
//
// fromDir is the direction the connector leaves `from` in and toDir is the
// direction it is travelling in when it reaches `to` (i.e. the direction the
// connection point at `to` faces). Both must be valid directions.
func RouteDirs(from, to Pt, fromDir, toDir Dir, obstacles []Rect, style RouteStyle) []Pt {
	if from == to {
		return []Pt{from}
	}
	// Endpoints one cell apart facing each other: both stubs land on the other
	// endpoint, and there is nothing to route around.
	if stub(from, fromDir) == to && stub(to, toDir) == from {
		return []Pt{from, to}
	}
	switch style {
	case RouteStaircase:
		return dedupe(routeStaircase(from, to, fromDir, toDir, obstacles))
	default:
		return dedupe(routeOrthogonal(from, to, fromDir, toDir, obstacles))
	}
}

// inferDirections picks plausible endpoint directions for Route.
func inferDirections(from, to Pt) (fromDir, toDir Dir) {
	dx := to.X - from.X
	dy := to.Y - from.Y
	switch {
	case dx == 0 && dy == 0:
		return DirDown, DirUp
	case abs(dx) >= abs(dy):
		if dx >= 0 {
			return DirRight, DirLeft
		}
		return DirLeft, DirRight
	default:
		if dy >= 0 {
			return DirDown, DirUp
		}
		return DirUp, DirDown
	}
}

// stub returns the cell one step out from p in direction d.
func stub(p Pt, d Dir) Pt {
	v := d.Vector()
	return Pt{p.X + v.X, p.Y + v.Y}
}

// dedupe removes consecutive duplicate points from a path.
func dedupe(path []Pt) []Pt {
	if len(path) == 0 {
		return nil
	}
	out := make([]Pt, 0, len(path))
	out = append(out, path[0])
	for _, p := range path[1:] {
		if p != out[len(out)-1] {
			out = append(out, p)
		}
	}
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sign(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}
