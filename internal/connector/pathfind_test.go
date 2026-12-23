package connector

import (
	"fmt"
	"testing"
)

// assertEndpoints checks that a route starts and ends where it should.
func assertEndpoints(t *testing.T, path []Pt, from, to Pt) {
	t.Helper()
	if len(path) < 2 {
		t.Fatalf("route %v has %d points, want at least 2", path, len(path))
	}
	if path[0] != from {
		t.Errorf("route starts at %v, want %v", path[0], from)
	}
	if path[len(path)-1] != to {
		t.Errorf("route ends at %v, want %v", path[len(path)-1], to)
	}
}

// assertNoConsecutiveDuplicates checks that dedupe ran.
func assertNoConsecutiveDuplicates(t *testing.T, path []Pt) {
	t.Helper()
	for i := 0; i+1 < len(path); i++ {
		if path[i] == path[i+1] {
			t.Errorf("route %v repeats %v", path, path[i])
		}
	}
}

// assertOrthogonal checks that every segment of an orthogonal route runs along
// a row or a column.
func assertOrthogonal(t *testing.T, path []Pt) {
	t.Helper()
	for _, seg := range Segments(path) {
		dx, dy := seg.To.X-seg.From.X, seg.To.Y-seg.From.Y
		if dx != 0 && dy != 0 {
			t.Errorf("segment %v->%v is not axis aligned", seg.From, seg.To)
		}
	}
}

// assertClear checks that no cell of the route sits inside an obstacle.
func assertClear(t *testing.T, path []Pt, obstacles []Rect) {
	t.Helper()
	for _, p := range cellsOf(path) {
		for _, o := range obstacles {
			if o.ContainsPt(p) {
				t.Errorf("route cell %v is inside obstacle %v (route %v)", p, o, path)
			}
		}
	}
}

// cellsOf expands a route into the cells it covers.
func cellsOf(path []Pt) []Pt {
	if len(path) == 0 {
		return nil
	}
	out := []Pt{path[0]}
	for i := 0; i+1 < len(path); i++ {
		a, b := path[i], path[i+1]
		sdx, sdy := sign(b.X-a.X), sign(b.Y-a.Y)
		for step := 1; step <= max(abs(b.X-a.X), abs(b.Y-a.Y)); step++ {
			out = append(out, Pt{X: a.X + sdx*step, Y: a.Y + sdy*step})
		}
	}
	return out
}

// assertUnitSteps checks that a staircase route advances one cell at a time.
func assertUnitSteps(t *testing.T, path []Pt) {
	t.Helper()
	for _, seg := range Segments(path) {
		dx, dy := abs(seg.To.X-seg.From.X), abs(seg.To.Y-seg.From.Y)
		if dx > 1 || dy > 1 || dx+dy == 0 {
			t.Errorf("staircase step %v->%v is not a single step", seg.From, seg.To)
		}
	}
}

func TestRouteStraightHorizontal(t *testing.T) {
	got := Route(Pt{X: 0, Y: 0}, Pt{X: 10, Y: 0}, nil, RouteOrthogonal)
	assertEndpoints(t, got, Pt{X: 0, Y: 0}, Pt{X: 10, Y: 0})
	assertOrthogonal(t, got)
	assertNoConsecutiveDuplicates(t, got)

	want := []Pt{{0, 0}, {1, 0}, {9, 0}, {10, 0}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("route = %v, want %v", got, want)
	}
}

func TestRouteStraightVertical(t *testing.T) {
	got := Route(Pt{X: 4, Y: 0}, Pt{X: 4, Y: 8}, nil, RouteOrthogonal)
	assertEndpoints(t, got, Pt{X: 4, Y: 0}, Pt{X: 4, Y: 8})
	assertOrthogonal(t, got)
	for _, p := range cellsOf(got) {
		if p.X != 4 {
			t.Errorf("cell %v left the column of a straight vertical route", p)
		}
	}
}

func TestRouteFacingEndpoints(t *testing.T) {
	// Two connection points facing each other across a gap: the route is a
	// single straight run.
	got := RouteDirs(Pt{X: 0, Y: 2}, Pt{X: 10, Y: 2}, DirRight, DirLeft, nil, RouteOrthogonal)
	assertEndpoints(t, got, Pt{X: 0, Y: 2}, Pt{X: 10, Y: 2})
	for _, p := range cellsOf(got) {
		if p.Y != 2 {
			t.Errorf("cell %v left the row between the endpoints", p)
		}
	}
}

func TestRouteLeavesAlongExitDirection(t *testing.T) {
	// The first cell after the source must be in the direction the connection
	// point faces, and the last one just before the target too.
	got := RouteDirs(Pt{X: 5, Y: 5}, Pt{X: 5, Y: 0}, DirUp, DirDown, nil, RouteOrthogonal)
	assertEndpoints(t, got, Pt{X: 5, Y: 5}, Pt{X: 5, Y: 0})
	if got[1] != (Pt{X: 5, Y: 4}) {
		t.Errorf("first step = %v, want (5,4) (up out of the source)", got[1])
	}
	if last := got[len(got)-2]; last != (Pt{X: 5, Y: 1}) {
		t.Errorf("last step = %v, want (5,1) (down into the target)", last)
	}
}

func TestRouteAvoidsObstacle(t *testing.T) {
	// A vertical wall between the two points: the route has to go around it.
	wall := []Rect{{X: 4, Y: -2, W: 2, H: 6}}
	got := Route(Pt{X: 0, Y: 0}, Pt{X: 10, Y: 0}, wall, RouteOrthogonal)
	assertEndpoints(t, got, Pt{X: 0, Y: 0}, Pt{X: 10, Y: 0})
	assertOrthogonal(t, got)
	assertClear(t, got, wall)

	// Going around the wall costs more cells than walking straight through it.
	if len(cellsOf(got)) <= 11 {
		t.Errorf("route %v does not appear to detour around the wall", got)
	}
}

func TestRouteAvoidsEveryObstacle(t *testing.T) {
	obstacles := []Rect{
		{X: 2, Y: -1, W: 2, H: 4},
		{X: 6, Y: 1, W: 2, H: 4},
		{X: 9, Y: -3, W: 1, H: 5},
	}
	got := Route(Pt{X: 0, Y: 0}, Pt{X: 14, Y: 0}, obstacles, RouteOrthogonal)
	assertEndpoints(t, got, Pt{X: 0, Y: 0}, Pt{X: 14, Y: 0})
	assertOrthogonal(t, got)
	assertClear(t, got, obstacles)
}

func TestRouteOneBendWhenClear(t *testing.T) {
	got := RouteDirs(Pt{X: 0, Y: 0}, Pt{X: 10, Y: 5}, DirRight, DirUp, nil, RouteOrthogonal)
	assertEndpoints(t, got, Pt{X: 0, Y: 0}, Pt{X: 10, Y: 5})
	assertOrthogonal(t, got)

	// An unobstructed L uses exactly one corner.
	if n := countBends(got); n != 1 {
		t.Errorf("route %v has %d bends, want 1", got, n)
	}
}

// countBends counts the corners of an orthogonal route.
func countBends(path []Pt) int {
	n := 0
	for i := 1; i < len(path)-1; i++ {
		if stepDir(path[i-1], path[i]) != stepDir(path[i], path[i+1]) {
			n++
		}
	}
	return n
}

// stepDir returns a comparable token for the direction of a step.
func stepDir(a, b Pt) string {
	switch {
	case b.X > a.X:
		return "right"
	case b.X < a.X:
		return "left"
	case b.Y > a.Y:
		return "down"
	case b.Y < a.Y:
		return "up"
	default:
		return "none"
	}
}

func TestRouteSamePoint(t *testing.T) {
	for _, style := range []RouteStyle{RouteOrthogonal, RouteStaircase} {
		got := Route(Pt{X: 3, Y: 3}, Pt{X: 3, Y: 3}, nil, style)
		if len(got) != 1 || got[0] != (Pt{X: 3, Y: 3}) {
			t.Errorf("%s route between identical points = %v", style, got)
		}
	}
}

func TestRouteAdjacentPoints(t *testing.T) {
	got := RouteDirs(Pt{X: 0, Y: 0}, Pt{X: 1, Y: 0}, DirRight, DirLeft, nil, RouteOrthogonal)
	want := []Pt{{0, 0}, {1, 0}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("adjacent route = %v, want %v", got, want)
	}
}

func TestRouteStaircaseIsDiagonal(t *testing.T) {
	got := Route(Pt{X: 0, Y: 0}, Pt{X: 6, Y: 4}, nil, RouteStaircase)
	assertEndpoints(t, got, Pt{X: 0, Y: 0}, Pt{X: 6, Y: 4})
	assertUnitSteps(t, got)

	// Most of the route must be made of diagonal steps.
	diag := 0
	for _, seg := range Segments(got) {
		if abs(seg.To.X-seg.From.X) == 1 && abs(seg.To.Y-seg.From.Y) == 1 {
			diag++
		}
	}
	if diag < 3 {
		t.Errorf("route %v has %d diagonal steps, want at least 3", got, diag)
	}
}

func TestRouteStaircaseAvoidsObstacle(t *testing.T) {
	obstacle := []Rect{{X: 3, Y: 1, W: 2, H: 2}}
	got := Route(Pt{X: 0, Y: 0}, Pt{X: 8, Y: 4}, obstacle, RouteStaircase)
	assertEndpoints(t, got, Pt{X: 0, Y: 0}, Pt{X: 8, Y: 4})
	assertUnitSteps(t, got)
	assertClear(t, got, obstacle)
}

func TestRouteInsideObstacleStillReturnsPath(t *testing.T) {
	// Everything is blocked; the router must still hand back a usable path
	// instead of looping or returning nothing.
	enclosing := []Rect{{X: 0, Y: 0, W: 20, H: 20}}
	for _, style := range []RouteStyle{RouteOrthogonal, RouteStaircase} {
		got := RouteDirs(Pt{X: 5, Y: 5}, Pt{X: 9, Y: 5}, DirRight, DirLeft, enclosing, style)
		assertEndpoints(t, got, Pt{X: 5, Y: 5}, Pt{X: 9, Y: 5})
		assertNoConsecutiveDuplicates(t, got)
	}
}

func TestRouteStaysNearContent(t *testing.T) {
	// A route must not wander far outside the band around the endpoints, even
	// when it has to detour.
	from, to := Pt{X: 0, Y: 0}, Pt{X: 6, Y: 0}
	wall := []Rect{{X: 3, Y: -1, W: 1, H: 99}}
	got := Route(from, to, wall, RouteOrthogonal)
	assertEndpoints(t, got, from, to)
	for _, p := range cellsOf(got) {
		if p.Y < -RouteMargin || p.Y > RouteMargin {
			t.Errorf("cell %v is outside the routing band (%v)", p, got)
		}
	}
}

func TestRouteNilObstaclesIsStraight(t *testing.T) {
	got := Route(Pt{X: 2, Y: 2}, Pt{X: 2, Y: 9}, nil, RouteOrthogonal)
	if len(cellsOf(got)) != 8 {
		t.Errorf("empty route has %d cells, want 8", len(cellsOf(got)))
	}
}

func TestSegments(t *testing.T) {
	got := Segments([]Pt{{0, 0}, {0, 0}, {3, 0}, {3, 2}})
	want := []Seg{{From: Pt{X: 0, Y: 0}, To: Pt{X: 3, Y: 0}}, {From: Pt{X: 3, Y: 0}, To: Pt{X: 3, Y: 2}}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("Segments = %v, want %v", got, want)
	}
	if s := Segments(nil); len(s) != 0 {
		t.Errorf("Segments(nil) = %v, want empty", s)
	}
}

func TestDirHelpers(t *testing.T) {
	cases := []struct {
		d        Dir
		vec      Pt
		opposite Dir
		name     string
	}{
		{DirUp, Pt{X: 0, Y: -1}, DirDown, "up"},
		{DirRight, Pt{X: 1, Y: 0}, DirLeft, "right"},
		{DirDown, Pt{X: 0, Y: 1}, DirUp, "down"},
		{DirLeft, Pt{X: -1, Y: 0}, DirRight, "left"},
	}
	for _, tc := range cases {
		if tc.d.Vector() != tc.vec {
			t.Errorf("%s.Vector() = %v, want %v", tc.name, tc.d.Vector(), tc.vec)
		}
		if tc.d.Opposite() != tc.opposite {
			t.Errorf("%s.Opposite() = %s, want %s", tc.name, tc.d.Opposite(), tc.opposite)
		}
		if tc.d.String() != tc.name {
			t.Errorf("Dir(%d).String() = %q, want %q", tc.d, tc.d.String(), tc.name)
		}
	}
	if got := Dir(9).String(); got != "unknown" {
		t.Errorf("Dir(9).String() = %q, want unknown", got)
	}
	if got := Dir(9).Vector(); got != (Pt{X: 0, Y: 0}) {
		t.Errorf("Dir(9).Vector() = %v, want the zero step", got)
	}
}

func TestDirFromSide(t *testing.T) {
	// The constants mirror model.Side: top, right, bottom, left.
	cases := []struct {
		side int
		want Dir
	}{
		{0, DirUp},
		{1, DirRight},
		{2, DirDown},
		{3, DirLeft},
		{42, DirUp},
	}
	for _, tc := range cases {
		if got := DirFromSide(tc.side); got != tc.want {
			t.Errorf("DirFromSide(%d) = %s, want %s", tc.side, got, tc.want)
		}
	}
}

func TestRouteStyleString(t *testing.T) {
	if RouteOrthogonal.String() != "orthogonal" || RouteStaircase.String() != "staircase" {
		t.Errorf("unexpected route style names: %q %q", RouteOrthogonal, RouteStaircase)
	}
	if RouteStyle(9).String() != "unknown" {
		t.Error("unknown route style should report unknown")
	}
}

func TestRectContainsAndInflate(t *testing.T) {
	r := Rect{X: 2, Y: 3, W: 4, H: 2}
	if !r.Contains(2, 3) || !r.Contains(5, 4) {
		t.Error("Contains missed a cell inside the rectangle")
	}
	if r.Contains(6, 3) || r.Contains(2, 5) || r.Contains(1, 3) {
		t.Error("Contains accepted a cell outside the rectangle")
	}
	got := r.Inflated(1)
	want := Rect{X: 1, Y: 2, W: 6, H: 4}
	if got != want {
		t.Errorf("Inflated(1) = %v, want %v", got, want)
	}
}
