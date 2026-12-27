// This file holds the layout engine for mermaid flowcharts: the compact cell
// profile the geometry is measured in, the ranked layout graph (with the dummy
// nodes mermaid inserts so a long edge gets a lane of its own), the spreading
// of edge ends along a node's sides, and the routing of edges through the gap
// between two ranks.
//
// The profile is the one mermaid v13's ASCII renderer draws to, recorded here
// under its mermaid names so the numbers can be checked against
// packages/core/src/layout/units.ts:
//
//	nodePad  {x:1, y:0}     spacing {node:2, rank:4, edge:1}
//	portPitch 2             trackMargin 2   trackPitch 1
//	wrapWidth 25            corner 1
//
// A node is therefore a box whose label sits one cell inside its outline,
// nodes of one rank are two cells apart, and edges leave through ports two
// cells apart. Those numbers are what make a mermaid diagram recognisable in a
// terminal.
package mermaid

import (
	"sort"
	"strings"

	"github.com/juan/tdraw/internal/model"
	"github.com/mattn/go-runewidth"
)

// The compact cell profile, in cells. See the package comment for where these
// come from.
const (
	// cellMargin is the blank border the diagram is inset from its canvas.
	// Mermaid's compact profile asks for none; tdraw needs a little, or the top
	// left corner of a drawing lands against the edge of the terminal.
	cellMargin = 2

	// cellNodePadX and cellNodePadY are the cells of padding mermaid leaves
	// between a label and its outline. Together with the two border cells they
	// make a box label-plus-four wide and lines-plus-two tall.
	cellNodePadX = 1
	cellNodePadY = 0

	// cellNodeSep is the space between two nodes of the same rank
	// (mermaid's spacing.node).
	cellNodeSep = 2
	// cellRankSep is the least number of rows between two ranks
	// (mermaid's spacing.rank).
	cellRankSep = 4
	// cellEdgeSep is the space between two parallel edge tracks in one gap
	// (mermaid's spacing.edge).
	cellEdgeSep = 1
	// cellPortPitch is the space between two edge ports on one side of a node.
	// Two leaves a free cell between edge ends.
	cellPortPitch = 2
	// cellTrackMargin is the clearance kept between an edge track and the node
	// bands on either side of the gap it runs through.
	cellTrackMargin = 2
	// cellCorner is how far in from a node's corner a port may sit.
	cellCorner = 1
	// cellLabelWrap is the width a node or edge label is wrapped to.
	cellLabelWrap = 25
	// cellLaneSep is the space between two side lanes, and the offset of the
	// first lane past the edge of the diagram. Back edges travel down their own
	// lane beside the graph rather than through it.
	cellLaneSep = 2
	// cellMaxLabelRows caps how tall a wrapped label may grow, so one runaway
	// word cannot turn a box into a column.
	cellMaxLabelRows = 6
)

// gnode is one node of a flowchart's layered layout graph.
//
// Mermaid's layered layout inserts a *dummy* node for every rank an edge spans
// beyond the first, so the edge travels down a lane of its own instead of
// cutting across the nodes it skips over. A dummy is layout-only: no shape, no
// label, and zero width and height of its own. It still holds an order slot in
// its rank, and that slot is what gives the edge its lane.
type gnode struct {
	// real indexes parser.nodes; it is -1 for a dummy.
	real int
	// edge indexes parser.edges for a dummy: the edge the dummy carries.
	edge int
	rank int
	// order is the node's position within its rank.
	order int
	// cross and prim are the node's world coordinates along the cross and
	// primary axes once position has run.
	cross int
	prim  int
	// w and h are the node's extents along those axes. A dummy has both zero.
	w int
	h int
}

// layered is a flowchart's ranked and ordered layout graph.
type layered struct {
	p *parser
	// nodes holds every real node followed by the dummies.
	nodes  []*gnode
	byReal map[int]int
	ranks  [][]int
	// chains[e] is the gnode path edge e follows: its source, any dummies, then
	// its target.
	chains [][]int
	// gapRows[r] is the number of rows between rank r and rank r+1.
	gapRows []int
	// bandTop[r] is the world coordinate the first row of rank r's band falls
	// on, along the primary axis, after position has run.
	bandTop []int
	// trackOf[e] is the world coordinate along the main axis of the horizontal
	// run edge e makes inside its rank gap, or -1 when it needs no track.
	trackOf []int
	// laneOf[e] is the cross coordinate of the side lane edge e runs along, or
	// -1 when the edge does not need one.
	laneOf []int
	// ports[e][0] and ports[e][1] are the connection point indices the edge
	// leaves and arrives at.
	ports [][2]int
	// lanes is how many side lanes are in use, so the canvas can be widened.
	lanes int
}

// buildLayered ranks the graph, inserts a dummy for every rank an edge spans
// beyond the first, orders every rank and measures the rank gaps.
func (p *parser) buildLayered(shapes []*model.Shape) *layered {
	l := &layered{
		p:       p,
		byReal:  make(map[int]int, len(shapes)),
		trackOf: make([]int, len(p.edges)),
		laneOf:  make([]int, len(p.edges)),
		ports:   make([][2]int, len(p.edges)),
	}
	for i := range l.trackOf {
		l.trackOf[i] = -1
	}
	for i := range l.laneOf {
		l.laneOf[i] = -1
	}

	// The primary axis is the one the layout flows along; the extents are
	// recorded per axis so the rest of the engine never has to ask which is
	// which.
	vertical := p.dir == DirTopDown || p.dir == DirBottomUp
	depth := p.rankOf()
	for i, s := range shapes {
		g := &gnode{real: i, edge: -1, w: s.Width, h: s.Height}
		if !vertical {
			g.w, g.h = s.Height, s.Width
		}
		l.byReal[i] = len(l.nodes)
		l.nodes = append(l.nodes, g)
	}
	for i, g := range l.nodes {
		g.rank = depth[i]
	}

	l.insertDummies()
	l.buildChains()
	// The ranks have to exist before the ordering pass can reorder them.
	l.ranksOf()
	l.order()
	l.sizeGaps()
	return l
}

// rankOf assigns every real node a rank: the longest path from a root, so every
// edge points from a lower rank to a higher one. Nodes caught in a cycle never
// settle and are parked just below the deepest node pointing at them.
func (p *parser) rankOf() []int {
	n := len(p.nodes)
	indeg := make([]int, n)
	preds := make([][]int, n)
	succs := make([][]int, n)
	for _, e := range p.edges {
		if e.from == e.to {
			continue
		}
		succs[e.from] = append(succs[e.from], e.to)
		preds[e.to] = append(preds[e.to], e.from)
		indeg[e.to]++
	}
	depth := make([]int, n)
	settled := make([]bool, n)
	queue := make([]int, 0, n)
	for i := 0; i < n; i++ {
		if indeg[i] == 0 {
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		settled[u] = true
		for _, v := range succs[u] {
			if depth[v] < depth[u]+1 {
				depth[v] = depth[u] + 1
			}
			indeg[v]--
			if indeg[v] == 0 {
				queue = append(queue, v)
			}
		}
	}
	for i := 0; i < n; i++ {
		if settled[i] {
			continue
		}
		for _, u := range preds[i] {
			if depth[i] < depth[u]+1 {
				depth[i] = depth[u] + 1
			}
		}
	}
	return depth
}

// insertDummies adds one zero-sized node per rank an edge skips, so the edge
// becomes a chain of single-rank steps.
func (l *layered) insertDummies() {
	for ei, e := range l.p.edges {
		if e.from == e.to {
			continue
		}
		span := l.nodes[l.byReal[e.to]].rank - l.nodes[l.byReal[e.from]].rank
		for r := 1; r < span; r++ {
			l.nodes = append(l.nodes, &gnode{real: -1, edge: ei, rank: l.nodes[l.byReal[e.from]].rank + r})
		}
	}
}

// buildChains records the gnode path each edge follows.
func (l *layered) buildChains() {
	l.chains = make([][]int, len(l.p.edges))
	for ei, e := range l.p.edges {
		l.chains[ei] = []int{l.byReal[e.from], l.byReal[e.to]}
	}
	byEdge := make(map[int][]int)
	for gi, g := range l.nodes {
		if g.edge >= 0 {
			byEdge[g.edge] = append(byEdge[g.edge], gi)
		}
	}
	for ei, dummies := range byEdge {
		// The dummies were appended in rank order, which is the order the chain
		// has to visit them in.
		sort.Slice(dummies, func(a, b int) bool { return l.nodes[dummies[a]].rank < l.nodes[dummies[b]].rank })
		chain := []int{l.chains[ei][0]}
		chain = append(chain, dummies...)
		l.chains[ei] = append(chain, l.chains[ei][1])
	}
}

// ranksOf groups the nodes by rank.
func (l *layered) ranksOf() {
	maxRank := 0
	for _, g := range l.nodes {
		if g.rank > maxRank {
			maxRank = g.rank
		}
	}
	l.ranks = make([][]int, maxRank+1)
	for gi := range l.nodes {
		r := l.nodes[gi].rank
		l.ranks[r] = append(l.ranks[r], gi)
	}
}

// order sorts every rank so edges run as straight down as possible. Each rank
// is reordered by the mean position ("barycenter") of its neighbours in the
// adjacent rank, sweeping down and then up for several rounds. Dummies take
// part in the sweeps, which is what pulls a long edge's lane under the node
// that starts it.
func (l *layered) order() {
	preds := make([][]int, len(l.nodes))
	succs := make([][]int, len(l.nodes))
	for _, chain := range l.chains {
		for i := 0; i+1 < len(chain); i++ {
			succs[chain[i]] = append(succs[chain[i]], chain[i+1])
			preds[chain[i+1]] = append(preds[chain[i+1]], chain[i])
		}
	}
	// Seed every rank in declaration order so the result does not depend on the
	// order the dummies happened to be appended in.
	for gi, g := range l.nodes {
		g.order = gi
	}
	for r := range l.ranks {
		rank := l.ranks[r]
		sort.SliceStable(rank, func(a, b int) bool { return l.orderKey(rank[a]) < l.orderKey(rank[b]) })
		for i, gi := range rank {
			l.nodes[gi].order = i
		}
	}

	pos := make([]int, len(l.nodes))
	for _, rank := range l.ranks {
		for i, gi := range rank {
			pos[gi] = i
		}
	}
	for round := 0; round < 4; round++ {
		for r := 1; r < len(l.ranks); r++ {
			l.sortRank(r, pos, preds)
		}
		for r := len(l.ranks) - 2; r >= 0; r-- {
			l.sortRank(r, pos, succs)
		}
	}
}

// orderKey breaks a tie between two nodes with no neighbour in the reference
// rank. A real node keeps its declaration order; a dummy keeps the slot beside
// the real node its edge starts from, so its lane stays next to its source
// rather than drifting anywhere in the rank.
func (l *layered) orderKey(gi int) int {
	g := l.nodes[gi]
	if g.real >= 0 {
		return g.real
	}
	if g.edge >= 0 && g.edge < len(l.p.edges) {
		return l.byReal[l.p.edges[g.edge].from] + 1
	}
	return g.rank
}

// sortRank stably sorts one rank by the barycenter of its neighbours' positions
// in the adjacent rank.
func (l *layered) sortRank(r int, pos []int, adj [][]int) {
	type entry struct {
		key    float64
		linked bool
		node   int
		order  int
	}
	rank := l.ranks[r]
	entries := make([]entry, len(rank))
	for i, gi := range rank {
		e := entry{node: gi, order: i}
		sum, count := 0, 0
		for _, u := range adj[gi] {
			sum += pos[u]
			count++
		}
		if count > 0 {
			e.key = float64(sum) / float64(count)
			e.linked = true
		}
		entries[i] = e
	}
	sort.SliceStable(entries, func(a, b int) bool {
		ka, kb := entries[a], entries[b]
		switch {
		case ka.linked && kb.linked:
			if ka.key != kb.key {
				return ka.key < kb.key
			}
		case ka.linked:
			return true
		case kb.linked:
			return false
		}
		// Both unlinked: keep the current relative order, then fall back to a
		// stable key so the sort is deterministic.
		if ka.order != kb.order {
			return ka.order < kb.order
		}
		return l.orderKey(ka.node) < l.orderKey(kb.node)
	})
	for i, e := range entries {
		rank[i] = e.node
		l.nodes[e.node].order = i
		pos[e.node] = i
	}
}

// sizeGaps measures the row gap between every pair of adjacent ranks.
//
// Every edge that shifts column inside a gap is given a track row of its own,
// so parallel edges never draw over one another. Mermaid sizes such a gap as
// max(rankSep, 2*trackMargin + (tracks-1)*trackPitch); the same formula is used
// here, plus one row for a label the gap has to carry (tdraw draws a connector's
// label over the line, where mermaid gives the label a rank of its own).
func (l *layered) sizeGaps() {
	l.gapRows = make([]int, max(len(l.ranks)-1, 0))
	crossing := make([][]int, len(l.gapRows))
	for ei, chain := range l.chains {
		// Only an edge that goes straight from one rank to the next needs a
		// track in the gap; a long edge runs down the lanes its dummies mark.
		if len(chain) != 2 {
			continue
		}
		r := l.nodes[chain[0]].rank
		if r >= 0 && r < len(crossing) {
			crossing[r] = append(crossing[r], ei)
		}
	}
	for r, edges := range crossing {
		tracks, labelled := 0, false
		for _, ei := range edges {
			if l.straight(ei) {
				continue
			}
			tracks++
			if l.p.edges[ei].label != "" {
				labelled = true
			}
		}
		rows := cellRankSep
		if tracks > 0 {
			rows = max(rows, 2*cellTrackMargin+(tracks-1)*cellEdgeSep)
		}
		if labelled {
			rows++
		}
		l.gapRows[r] = rows
	}
}

// straight reports whether an edge's two ends share a column, so it can run
// straight down its rank gap without a track of its own.
func (l *layered) straight(ei int) bool {
	e := l.p.edges[ei]
	return e.from == e.to || l.byReal[e.from] == l.byReal[e.to]
}

// position lays the graph out: one band per rank along the primary axis, nodes
// spread across the cross axis within their band, and every rank gap left tall
// enough for the tracks it carries.
func (l *layered) position(shapes []*model.Shape) {
	l.bandTop = make([]int, len(l.ranks))
	cursor := 0
	for r, rank := range l.ranks {
		band := 0
		for _, gi := range rank {
			if g := l.nodes[gi]; g.h > band {
				band = g.h
			}
		}
		l.bandTop[r] = cursor

		// A rank's row is its nodes side by side. Dummies hold a slot but no
		// width, so the space they leave is a node gap rather than a box.
		rowWidth := 0
		for _, gi := range rank {
			rowWidth += l.nodes[gi].w
		}
		if len(rank) > 1 {
			rowWidth += cellNodeSep * (len(rank) - 1)
		}

		offset := -rowWidth / 2
		for _, gi := range rank {
			g := l.nodes[gi]
			g.prim = cursor + (band-g.h)/2
			g.cross = offset
			offset += g.w + cellNodeSep
		}
		gap := cellRankSep
		if r < len(l.gapRows) && l.gapRows[r] > gap {
			gap = l.gapRows[r]
		}
		cursor += band + gap
	}

	// A graph laid out bottom-up or right-to-left is mirrored onto the canvas by
	// flipping the coordinate its main axis runs along.
	if l.p.dir.primaryNegated() {
		for _, g := range l.nodes {
			g.prim = -g.prim - g.h
			g.cross = -g.cross - g.w
		}
	}
	minPrim, minCross := maxInt, maxInt
	for _, g := range l.nodes {
		if g.real < 0 {
			continue
		}
		if g.prim < minPrim {
			minPrim = g.prim
		}
		if g.cross < minCross {
			minCross = g.cross
		}
	}
	vertical := l.p.dir.vertical()
	for i, s := range shapes {
		g := l.nodes[l.byReal[i]]
		prim := g.prim - minPrim + cellMargin
		cross := g.cross - minCross + cellMargin
		if vertical {
			s.X, s.Y = cross, prim
		} else {
			s.X, s.Y = prim, cross
		}
	}
}

const maxInt = 1 << 30

// routeEdges works out how every edge is drawn: which two ports it uses, the
// track row its horizontal run sits on, and the side lane a back edge travels
// down.
func (l *layered) routeEdges(shapes []*model.Shape) {
	exitSide, entrySide := l.p.dir.forwardSides()
	// A side lane runs parallel to the layout's main axis, so it is placed past
	// whichever extent the cross axis reaches: the right-hand edge of the
	// diagram for a top-down graph, its bottom edge for a left-to-right one.
	crossExtent, primExtent := 0, 0
	for _, s := range shapes {
		if v := s.X + s.Width; v > crossExtent {
			crossExtent = v
		}
		if v := s.Y + s.Height; v > primExtent {
			primExtent = v
		}
	}
	laneExtent := primExtent
	if l.p.dir.vertical() {
		laneExtent = crossExtent
	}

	// Group the edges by the side of each node they attach to, so the ports on a
	// crowded side can be spread.
	bySide := make(map[int][]sideSlot)
	sideKey := func(n int, side model.Side) int { return n*4 + int(side) }

	for ei, e := range l.p.edges {
		back := e.from != e.to && l.nodes[l.byReal[e.from]].rank > l.nodes[l.byReal[e.to]].rank
		fromSide, toSide := exitSide, entrySide
		lane := -1
		switch {
		case e.from == e.to:
			// A self-loop leaves and returns on adjacent sides to stay readable.
			fromSide, toSide = model.SideRight, model.SideTop
		case back:
			// A back edge runs up a lane beside the diagram: out of the right of
			// its source and back into the right of its target.
			fromSide, toSide = model.SideRight, model.SideRight
			lane = laneExtent + cellLaneSep*(1+l.lanes)
			l.lanes++
			l.laneOf[ei] = lane
		case l.nodes[l.byReal[e.from]].rank == l.nodes[l.byReal[e.to]].rank:
			// Two nodes of one rank: join the facing sides.
			if l.nodes[l.byReal[e.from]].cross < l.nodes[l.byReal[e.to]].cross {
				fromSide, toSide = model.SideRight, model.SideLeft
			} else {
				fromSide, toSide = model.SideLeft, model.SideRight
			}
		}

		bySide[sideKey(e.from, fromSide)] = append(bySide[sideKey(e.from, fromSide)],
			sideSlot{edge: ei, end: 0, key: l.neighbourOrder(ei, 1)})
		bySide[sideKey(e.to, toSide)] = append(bySide[sideKey(e.to, toSide)],
			sideSlot{edge: ei, end: 1, key: l.neighbourOrder(ei, 0)})
	}

	// Ports are ordered by the other end's position in its rank, so the edge
	// leaving towards the right-hand neighbour is the right-most port.
	for _, slots := range bySide {
		sort.SliceStable(slots, func(a, b int) bool {
			if slots[a].key != slots[b].key {
				return slots[a].key < slots[b].key
			}
			return slots[a].edge < slots[b].edge
		})
	}

	l.assignPorts(shapes, bySide)
	l.assignTracks(shapes)
}

// assignPorts gives every edge its own connection point on the side it attaches
// to. A side with one edge keeps mermaid's default middle point; a crowded side
// is spread at cellPortPitch, centred on the side and held a cell clear of its
// corners.
//
// The four default points stay at indices 0..3 so a diagram with one edge per
// side is unchanged, and the spread points are appended after them.
func (l *layered) assignPorts(shapes []*model.Shape, bySide map[int][]sideSlot) {
	for i := range l.ports {
		l.ports[i] = [2]int{-1, -1}
	}
	for key, slots := range bySide {
		node, side := key/4, model.Side(key%4)
		if node >= len(shapes) {
			continue
		}
		s := shapes[node]
		// The spread runs along the side itself: across the width for a top or
		// bottom point, down the height for a left or right one.
		alongWidth := side == model.SideTop || side == model.SideBottom
		sideLen := s.Height
		if alongWidth {
			sideLen = s.Width
		}
		offsets := portOffsets(len(slots), sideLen)
		for i, sl := range slots {
			if len(slots) == 1 {
				// One edge on a side needs no spreading: its port is the side's
				// middle, which is the default connection point already.
				l.ports[sl.edge][sl.end] = defaultPoint(side)
				continue
			}
			l.ports[sl.edge][sl.end] = addSidePort(s, side, offsets[i], alongWidth)
		}
	}
}

// defaultPoint returns the index of the default connection point of a side.
func defaultPoint(side model.Side) int {
	switch side {
	case model.SideTop:
		return 0
	case model.SideRight:
		return 1
	case model.SideBottom:
		return 2
	case model.SideLeft:
		return 3
	}
	return 0
}

// addSidePort appends a connection point on the given side of a shape at the
// given offset along that side, and returns its index.
func addSidePort(s *model.Shape, side model.Side, offset int, alongWidth bool) int {
	cp := model.ConnectionPoint{Side: side}
	if alongWidth {
		cp.OffsetX = clampInt(offset, cellCorner, max(s.Width-1-cellCorner, cellCorner))
		if side == model.SideTop {
			cp.OffsetY = 0
		} else {
			cp.OffsetY = s.Height
		}
	} else {
		cp.OffsetY = clampInt(offset, cellCorner, max(s.Height-1-cellCorner, cellCorner))
		if side == model.SideLeft {
			cp.OffsetX = 0
		} else {
			cp.OffsetX = s.Width
		}
	}
	s.Connections = append(s.Connections, cp)
	return len(s.Connections) - 1
}

// portOffsets returns where the n ports of one side of a node sit, measured
// along that side from its leading corner: centred on the side, cellPortPitch
// apart, and never within a corner of either end.
func portOffsets(n, sideLen int) []int {
	out := make([]int, max(n, 1))
	if n <= 1 {
		// The single port is the side's middle, which is where the default
		// connection point already is.
		out[0] = sideLen / 2
		return out
	}
	span := (n - 1) * cellPortPitch
	start := (sideLen - span) / 2
	// Hold the ports a cell clear of the corners; if the side is too short for
	// that many ports at the real pitch, close the pitch up rather than let them
	// run off the shape.
	lo, hi := cellCorner, sideLen-1-cellCorner
	if hi < lo {
		lo, hi = 0, max(sideLen-1, 0)
	}
	if start < lo {
		start = lo
	}
	if start+span > hi {
		start = hi - span
		if start < lo {
			pitch := span / max(n-1, 1)
			for i := range out {
				out[i] = lo + i*pitch
			}
			return out
		}
	}
	for i := range out {
		out[i] = start + i*cellPortPitch
	}
	return out
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// sideSlot is one edge end attached to one side of one node.
type sideSlot struct {
	edge int
	// end is 0 when the edge leaves the node and 1 when it arrives at it.
	end int
	// key is the other end's order, which sets the order of the ports.
	key int
}

// assignTracks picks the row each edge's horizontal run sits on inside the rank
// gap it leaves, and records the side lanes back edges use.
func (l *layered) assignTracks(shapes []*model.Shape) {
	// Edges are grouped by the gap they run through; each gets its own row so
	// no two overlap. The ones that reach furthest across the diagram are given
	// the outer rows, so a fan of edges nests instead of crossing.
	byGap := make(map[int][]int)
	for ei := range l.p.edges {
		if l.laneOf[ei] >= 0 || len(l.chains[ei]) != 2 || l.straight(ei) {
			continue
		}
		r := l.nodes[l.chains[ei][0]].rank
		if r >= 0 && r < len(l.gapRows) {
			byGap[r] = append(byGap[r], ei)
		}
	}
	for r, edges := range byGap {
		sort.SliceStable(edges, func(a, b int) bool {
			ra, rb := l.reach(edges[a]), l.reach(edges[b])
			if ra != rb {
				return ra > rb
			}
			return edges[a] < edges[b]
		})
		top := l.bandTop[r] + l.bandHeight(r) + cellTrackMargin
		for i, ei := range edges {
			l.trackOf[ei] = top + i*cellEdgeSep
		}
	}
	_ = shapes
}

// bandHeight returns the height of rank r's band along the primary axis.
func (l *layered) bandHeight(r int) int {
	band := 0
	if r < len(l.ranks) {
		for _, gi := range l.ranks[r] {
			if g := l.nodes[gi]; g.h > band {
				band = g.h
			}
		}
	}
	return band
}

// reach returns how far an edge's two ends are apart along the cross axis, the
// distance its track has to cover.
func (l *layered) reach(ei int) int {
	e := l.p.edges[ei]
	a, b := l.nodes[l.byReal[e.from]], l.nodes[l.byReal[e.to]]
	if d := a.cross - b.cross; d > 0 {
		return d
	} else {
		return -d
	}
}

// waypoints returns the reroute corners an edge is forced through, so the
// renderer draws it down its track and down its lane instead of inventing a
// route of its own.
func (l *layered) waypoints(ei int, from, to *model.Shape) []model.Point {
	vertical := l.p.dir.vertical()
	fx, fy := from.ConnectionPointWorldPos(l.ports[ei][0])
	tx, ty := to.ConnectionPointWorldPos(l.ports[ei][1])

	// A back edge runs up its own lane beside the graph.
	if lane := l.laneOf[ei]; lane >= 0 {
		if vertical {
			return []model.Point{{X: lane, Y: fy}, {X: lane, Y: ty}}
		}
		return []model.Point{{X: fx, Y: lane}, {X: tx, Y: lane}}
	}

	// A long edge follows the lanes its dummies were given, one corner per
	// skipped rank, so it travels down beside the nodes instead of through them.
	if len(l.chains[ei]) > 2 {
		var pts []model.Point
		for _, gi := range l.chains[ei][1 : len(l.chains[ei])-1] {
			g := l.nodes[gi]
			if vertical {
				pts = append(pts, model.Point{X: g.cross, Y: g.prim + g.h/2})
			} else {
				pts = append(pts, model.Point{X: g.prim + g.h/2, Y: g.cross})
			}
		}
		if len(pts) > 0 {
			return pts
		}
	}

	// An ordinary edge makes one horizontal run inside the gap below its source
	// rank: straight down off the source, across on the track, straight down
	// into the target.
	if t := l.trackOf[ei]; t >= 0 {
		if vertical {
			return []model.Point{{X: fx, Y: t}, {X: tx, Y: t}}
		}
		return []model.Point{{X: t, Y: fy}, {X: t, Y: ty}}
	}
	return nil
}

// primaryNegated reports whether the layout's main axis runs against the
// coordinate: a bottom-up or right-to-left graph is built forwards and then
// mirrored onto the canvas.
func (d Direction) primaryNegated() bool {
	return d == DirBottomUp || d == DirRightLeft
}

// vertical reports whether the layout flows up and down the canvas.
func (d Direction) vertical() bool {
	return d == DirTopDown || d == DirBottomUp
}

// forwardSides returns the side an edge leaves its source on and the side it
// arrives at its target on, for an edge that travels one rank forwards.
func (d Direction) forwardSides() (model.Side, model.Side) {
	switch d {
	case DirBottomUp:
		return model.SideTop, model.SideBottom
	case DirLeftRight:
		return model.SideRight, model.SideLeft
	case DirRightLeft:
		return model.SideLeft, model.SideRight
	default:
		return model.SideBottom, model.SideTop
	}
}

// nodeLabel returns the lines a node's shape displays, wrapped to the compact
// profile's label width. A node with no label shows its id, as mermaid does.
func nodeLabel(n *nodeRec) []string {
	src := n.label
	if src == "" {
		src = n.id
	}
	lines := strings.Split(src, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	var out []string
	for _, line := range lines {
		if line == "" {
			out = append(out, "")
			continue
		}
		out = append(out, wrapLine(line, cellLabelWrap)...)
	}
	if len(out) > cellMaxLabelRows {
		out = out[:cellMaxLabelRows]
	}
	return out
}

// wrapLine breaks one line of a label into lines no wider than width cells.
// Mermaid wraps edge and node labels rather than letting a box run off the end
// of the terminal, and splits a word that will not fit on its own.
func wrapLine(line string, width int) []string {
	if width < 1 {
		width = 1
	}
	if runewidth.StringWidth(line) <= width {
		return []string{line}
	}
	var out []string
	cur, curW := "", 0
	flush := func() {
		out = append(out, strings.TrimRight(cur, " "))
		cur, curW = "", 0
	}
	for _, word := range strings.Fields(line) {
		for runewidth.StringWidth(word) > width {
			piece, rest := splitAtWidth(word, width)
			if cur != "" {
				flush()
			}
			out = append(out, piece)
			word = rest
		}
		ww := runewidth.StringWidth(word)
		switch {
		case cur == "":
			cur, curW = word, ww
		case curW+1+ww <= width:
			cur += " " + word
			curW += 1 + ww
		default:
			flush()
			cur, curW = word, ww
		}
	}
	if cur != "" {
		flush()
	}
	if len(out) == 0 {
		return []string{line}
	}
	return out
}

// splitAtWidth cuts s into a prefix at most width cells wide and the rest.
func splitAtWidth(s string, width int) (string, string) {
	w := 0
	for i, r := range s {
		rw := runewidth.RuneWidth(r)
		if w+rw > width && i > 0 {
			return s[:i], s[i:]
		}
		w += rw
	}
	return s, ""
}

// neighbourOrder returns the cross-axis order of the other end of an edge: the
// target's for the end that leaves, the source's for the one that arrives.
func (l *layered) neighbourOrder(ei, end int) int {
	e := l.p.edges[ei]
	n := e.from
	if end == 1 {
		n = e.to
	}
	return l.nodes[l.byReal[n]].order
}

const maxIntUnused = 0
