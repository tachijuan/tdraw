package connector

// maxStairDetours bounds how far the staircase router may wander around an
// obstacle before giving up and cutting straight across.
const maxStairDetours = 24

// routeStaircase computes a diagonal, single-cell-step path between two points.
//
// The path leaves each endpoint along its exit direction, then walks towards
// the other end taking diagonal steps whenever both coordinates still differ
// and straight steps for the remainder. Cells occupied by obstacles are
// stepped around; when nothing can be reached any more the walk is cut short
// and the remaining distance is covered with straight steps.
func routeStaircase(from, to Pt, fromDir, toDir Dir, obstacles []Rect) []Pt {
	if from == to {
		return []Pt{from}
	}
	bounds := routingBounds(from, to, obstacles)

	a := stub(from, fromDir)
	b := stub(to, toDir)

	visited := make(map[Pt]bool, abs(to.X-from.X)+abs(to.Y-from.Y)+len(obstacles)+4)
	visited[from] = true
	visited[a] = true

	walked := []Pt{a}
	cur := a
	budget := abs(b.X-a.X) + abs(b.Y-a.Y) + maxStairDetours + 4*len(obstacles)
	for cur != b && len(walked) < budget {
		next, ok := stairStep(cur, b, visited, obstacles, bounds)
		if !ok {
			break
		}
		walked = append(walked, next)
		visited[next] = true
		cur = next
	}

	// Straighten whatever is left: run along the remaining row, then column.
	cur = walked[len(walked)-1]
	for cur != b {
		if cur.X != b.X {
			cur = Pt{cur.X + sign(b.X-cur.X), cur.Y}
		} else {
			cur = Pt{cur.X, cur.Y + sign(b.Y-cur.Y)}
		}
		walked = append(walked, cur)
	}

	path := make([]Pt, 0, len(walked)+2)
	path = append(path, from)
	path = append(path, walked...)
	path = append(path, to)
	return path
}

// stairStep returns the next cell of a staircase walk from cur towards target.
// It reports false when no unvisited, unobstructed neighbour can be reached.
func stairStep(cur, target Pt, visited map[Pt]bool, obstacles []Rect, bounds Rect) (Pt, bool) {
	dxs := sign(target.X - cur.X)
	dys := sign(target.Y - cur.Y)
	adx, ady := abs(target.X-cur.X), abs(target.Y-cur.Y)

	var prefs []Pt
	if dxs != 0 && dys != 0 {
		// Diagonal steps are the whole point of this style.
		prefs = append(prefs, Pt{dxs, dys})
	}
	if adx >= ady {
		if dxs != 0 {
			prefs = append(prefs, Pt{dxs, 0})
		}
		if dys != 0 {
			prefs = append(prefs, Pt{0, dys})
		}
	} else {
		if dys != 0 {
			prefs = append(prefs, Pt{0, dys})
		}
		if dxs != 0 {
			prefs = append(prefs, Pt{dxs, 0})
		}
	}

	for _, p := range prefs {
		if free(cur.X+p.X, cur.Y+p.Y, visited, obstacles, bounds) {
			return Pt{cur.X + p.X, cur.Y + p.Y}, true
		}
	}

	// Everything towards the target is blocked: try to slip around it. Only the
	// axis directions are considered, ordered so that the walk keeps making
	// progress on the axis that is still furthest from the target.
	detours := []Pt{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	if ady >= adx {
		detours = []Pt{{0, 1}, {0, -1}, {1, 0}, {-1, 0}}
	}
	for _, p := range detours {
		if free(cur.X+p.X, cur.Y+p.Y, visited, obstacles, bounds) {
			return Pt{cur.X + p.X, cur.Y + p.Y}, true
		}
	}
	return Pt{}, false
}

// free reports whether the cell can be stepped on.
func free(x, y int, visited map[Pt]bool, obstacles []Rect, bounds Rect) bool {
	if visited[Pt{x, y}] {
		return false
	}
	return !blocked(x, y, obstacles, bounds)
}
