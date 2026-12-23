package connector

// RouteMargin is the number of empty cells kept around the endpoints and the
// obstacles while routing. Lanes outside this band are treated as blocked so
// that connectors do not wander off to infinity to go around a box.
const RouteMargin = 6

// StubLen is how many cells a connector runs straight out of an endpoint before
// it is allowed to turn.
const StubLen = 1

// Routing cost weights. A blocked cell is much worse than a long detour, and a
// detour is much worse than an extra bend, so the ordering of the terms matters.
const (
	costPerCell   = 1
	costPerBend   = 6
	costPerBlock  = 40
	costPerRetime = 12
)

// routeOrthogonal computes a right-angle path between two connection points.
//
// It is a simple channel router: both endpoints are stubbed out along their
// exit direction, then a set of candidate paths (straight, one bend, and two
// bends through a channel lane next to an obstacle) is scored and the cheapest
// candidate is used. The search is exhaustive over a small candidate set, so it
// always returns a path even when every candidate is blocked.
//
// Each endpoint also gets a "turn at the endpoint" anchor. That variant wins
// when the cell in front of a connection point belongs to another shape, which
// is what happens to two boxes placed against each other: the connector then
// leaves the shape and immediately turns to go around the neighbour.
func routeOrthogonal(from, to Pt, fromDir, toDir Dir, obstacles []Rect) []Pt {
	if from == to {
		return []Pt{from}
	}
	bounds := routingBounds(from, to, obstacles)

	type candidate struct {
		a, b   Pt
		middle []Pt
		cost   int
	}
	var best *candidate
	for _, a := range []Pt{stub(from, fromDir), from} {
		for _, b := range []Pt{stub(to, toDir), to} {
			middle := bestMiddle(a, b, obstacles, bounds)
			path := make([]Pt, 0, len(middle)+3)
			path = append(path, from)
			if a != from {
				path = append(path, a)
			}
			path = append(path, middle...)
			if b != to {
				path = append(path, b)
			}
			path = append(path, to)
			c := pathCost(path, obstacles, bounds)
			// Ties keep the first candidate, which is the one that leaves both
			// endpoints along their exit direction.
			if best == nil || c < best.cost {
				best = &candidate{a: a, b: b, middle: middle, cost: c}
			}
		}
	}

	path := make([]Pt, 0, len(best.middle)+3)
	path = append(path, from)
	if best.a != from {
		path = append(path, best.a)
	}
	path = append(path, best.middle...)
	if best.b != to {
		path = append(path, best.b)
	}
	path = append(path, to)
	return path
}

// bestMiddle returns the points between a and b (inclusive of b, exclusive of
// a) forming the cheapest route.
func bestMiddle(a, b Pt, obstacles []Rect, bounds Rect) []Pt {
	if a == b {
		return nil
	}
	// A one-bend path always exists, so it doubles as the best-effort answer
	// when every candidate is scored against it.
	best := []Pt{{b.X, a.Y}, b}
	bestCost := costFrom(a, best, obstacles, bounds)
	for _, cand := range middleCandidates(a, b, obstacles, bounds) {
		if c := costFrom(a, cand, obstacles, bounds); c < bestCost {
			best, bestCost = cand, c
		}
	}
	return best
}

// costFrom scores a candidate that starts at a.
func costFrom(a Pt, cand []Pt, obstacles []Rect, bounds Rect) int {
	path := make([]Pt, 0, len(cand)+1)
	path = append(path, a)
	path = append(path, cand...)
	return pathCost(path, obstacles, bounds)
}

// middleCandidates enumerates the shapes the middle of a route can take.
//
// The first entry is always the "do nothing" candidate (just run to b), so
// that a best-effort path exists even when everything else is blocked.
func middleCandidates(a, b Pt, obstacles []Rect, bounds Rect) [][]Pt {
	out := make([][]Pt, 0, 2*len(obstacles)+6)

	// Straight run: only meaningful when the anchors share a row or column.
	if a.X == b.X || a.Y == b.Y {
		out = append(out, []Pt{b})
	}

	// One bend.
	out = append(out, []Pt{{b.X, a.Y}, b})
	out = append(out, []Pt{{a.X, b.Y}, b})

	// Two bends through a vertical channel: leave a sideways, run vertically,
	// then run sideways into b.
	for _, lx := range laneX(a, b, obstacles, bounds) {
		out = append(out, []Pt{{lx, a.Y}, {lx, b.Y}, b})
	}
	// Two bends through a horizontal channel.
	for _, ly := range laneY(a, b, obstacles, bounds) {
		out = append(out, []Pt{{a.X, ly}, {b.X, ly}, b})
	}
	return out
}

// laneX returns the x coordinates of the vertical channels worth trying, in a
// deterministic order: the corridor between the two endpoints first, then the
// left and right edges of every obstacle from the middle outwards.
func laneX(a, b Pt, obstacles []Rect, bounds Rect) []int {
	cands := make([]int, 0, 2*len(obstacles)+3)
	push := func(x int) {
		if x < bounds.X || x >= bounds.X+bounds.W {
			return
		}
		for _, c := range cands {
			if c == x {
				return
			}
		}
		cands = append(cands, x)
	}
	push((a.X + b.X) / 2)
	for _, o := range obstacles {
		push(o.X - 1)
		push(o.X + o.W)
	}
	return cands
}

// laneY is laneX for the horizontal channels.
func laneY(a, b Pt, obstacles []Rect, bounds Rect) []int {
	cands := make([]int, 0, 2*len(obstacles)+3)
	push := func(y int) {
		if y < bounds.Y || y >= bounds.Y+bounds.H {
			return
		}
		for _, c := range cands {
			if c == y {
				return
			}
		}
		cands = append(cands, y)
	}
	push((a.Y + b.Y) / 2)
	for _, o := range obstacles {
		push(o.Y - 1)
		push(o.Y + o.H)
	}
	return cands
}

// pathCost scores a path. Lower is better: a path is penalised for every cell
// it travels, every bend it makes and every cell it spends inside an obstacle
// or outside the routing band.
func pathCost(path []Pt, obstacles []Rect, bounds Rect) int {
	cost := 0
	prev := DirUp
	havePrev := false
	for i := 0; i+1 < len(path); i++ {
		from, to := path[i], path[i+1]
		dx, dy := to.X-from.X, to.Y-from.Y
		cost += costPerCell * (abs(dx) + abs(dy))
		if dx != 0 && dy != 0 {
			// Not an orthogonal step: only the staircase router produces these.
			cost += costPerRetime
		}
		d := directionOf(dx, dy)
		if havePrev && d != prev && d != 0 {
			cost += costPerBend
		}
		if d != 0 {
			prev, havePrev = d, true
		}
		cost += costPerBlock * blockedAlong(from, to, obstacles, bounds)
	}
	return cost
}

// blockedAlong counts the cells of the segment from a to b that are inside an
// obstacle or outside the routing band. The segment may be axis-aligned or a
// single diagonal step; anything else is still walked in straight-line order.
func blockedAlong(a, b Pt, obstacles []Rect, bounds Rect) int {
	n := 0
	sdx, sdy := sign(b.X-a.X), sign(b.Y-a.Y)
	steps := max(abs(b.X-a.X), abs(b.Y-a.Y))
	for i := 0; i <= steps; i++ {
		if blocked(a.X+sdx*i, a.Y+sdy*i, obstacles, bounds) {
			n++
		}
	}
	return n
}

// blocked reports whether the cell may not be used by a route.
func blocked(x, y int, obstacles []Rect, bounds Rect) bool {
	if x < bounds.X || x >= bounds.X+bounds.W || y < bounds.Y || y >= bounds.Y+bounds.H {
		return true
	}
	for i := range obstacles {
		if obstacles[i].Contains(x, y) {
			return true
		}
	}
	return false
}

// directionOf names the direction of a step, or 0 when the step is degenerate.
func directionOf(dx, dy int) Dir {
	switch {
	case dx > 0:
		return DirRight
	case dx < 0:
		return DirLeft
	case dy > 0:
		return DirDown
	case dy < 0:
		return DirUp
	default:
		return 0
	}
}

// routingBounds returns the band of cells a route is allowed to use: the
// bounding box of the endpoints and the obstacles, grown by RouteMargin.
func routingBounds(from, to Pt, obstacles []Rect) Rect {
	minX, minY := from.X, from.Y
	maxX, maxY := to.X, to.Y
	expand := func(x, y int) {
		if x < minX {
			minX = x
		}
		if y < minY {
			minY = y
		}
		if x > maxX {
			maxX = x
		}
		if y > maxY {
			maxY = y
		}
	}
	expand(to.X, to.Y)
	for _, o := range obstacles {
		expand(o.X, o.Y)
		expand(o.X+o.W-1, o.Y+o.H-1)
	}
	const m = RouteMargin
	return Rect{
		X: minX - m,
		Y: minY - m,
		W: (maxX - minX) + 2*m + 1,
		H: (maxY - minY) + 2*m + 1,
	}
}
