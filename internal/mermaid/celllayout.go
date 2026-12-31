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
	// shapes[i] is the tdraw shape of node i, kept so the routing passes can
	// read the world position a connection point lands on.
	shapes []*model.Shape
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
	// primShift converts a layout-space primary coordinate to its world
	// coordinate (position normalises the graph onto the canvas with
	// world = layout - minPrim + cellMargin).
	primShift int
	// laneOf[e] is the cross coordinate of the side lane edge e runs along, or
	// -1 when the edge does not need one.
	laneOf []int
	// laneSide[e] is the side of the canvas a back edge's lane runs past: the
	// side whose stubs cross the fewest boxes (see chooseBackSides).
	laneSide []model.Side
	// ports[e][0] and ports[e][1] are the connection point indices the edge
	// leaves and arrives at.
	ports [][2]int
	// lanes is how many side lanes are in use, so the canvas can be widened.
	lanes int
}

// buildLayered ranks the graph, inserts a dummy for every rank an edge spans
// beyond the first, orders every rank and places the nodes across the axis the
// layout flows along. The rank gaps are measured afterwards, once the ports are
// known: sizeGaps, spreadPorts, position and routeEdges run in that order from
// layoutAndBuild.
func (p *parser) buildLayered(shapes []*model.Shape) *layered {
	l := &layered{
		p:        p,
		shapes:   shapes,
		byReal:   make(map[int]int, len(shapes)),
		trackOf:  make([]int, len(p.edges)),
		laneOf:   make([]int, len(p.edges)),
		laneSide: make([]model.Side, len(p.edges)),
		ports:    make([][2]int, len(p.edges)),
	}
	for i := range l.trackOf {
		l.trackOf[i] = -1
	}
	for i := range l.laneOf {
		l.laneOf[i] = -1
	}
	for i := range l.laneSide {
		l.laneSide[i] = model.SideRight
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
	l.placeCross(shapes)
	return l
}

// rankOf assigns every real node a rank: the longest path from a root, so every
// edge points from a lower rank to a higher one. Nodes caught in a cycle never
// settle and are parked just below the deepest node pointing at them.
//
// A bidirectional edge ("A <--> B") carries no flow direction, so it does not
// push its target a rank below its source: the two nodes stay side by side and
// the double arrow is drawn between them. A node reached only through
// bidirectional edges never settles either, and the parking pass below places
// it below its neighbour instead.
func (p *parser) rankOf() []int {
	n := len(p.nodes)
	indeg := make([]int, n)
	preds := make([][]int, n)
	allPreds := make([][]int, n)
	succs := make([][]int, n)
	for _, e := range p.edges {
		if e.from == e.to {
			continue
		}
		allPreds[e.to] = append(allPreds[e.to], e.from)
		if e.arrowStart && e.arrowEnd {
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
		// A node with directed predecessors is caught in a cycle or downstream
		// of one; it parks below them as before. A node whose only link is a
		// bidirectional edge parks below that neighbour instead — the one
		// constraint the double arrow does carry.
		ps := preds[i]
		if len(ps) == 0 {
			ps = allPreds[i]
		}
		for _, u := range ps {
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
//
// It runs after the ports are spread, so straight() can see the columns the
// ports actually sit on: an edge whose ends line up drops straight through the
// gap and costs the gap nothing.
func (l *layered) sizeGaps() {
	l.gapRows = make([]int, max(len(l.ranks)-1, 0))
	crossing := make([][]int, len(l.gapRows))
	for ei, chain := range l.chains {
		// Only an edge that goes straight from one rank to the next needs a
		// track in the gap; a long edge runs down the lanes its dummies mark,
		// and two nodes of one rank are joined along their facing sides.
		if len(chain) != 2 {
			continue
		}
		e := l.p.edges[ei]
		if l.nodes[l.byReal[e.from]].rank == l.nodes[l.byReal[e.to]].rank {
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
// straight down its rank gap without a track of its own. The ports have to be
// assigned first: an edge is straight when the point it leaves and the point it
// arrives at already line up on the axis the layout flows across.
func (l *layered) straight(ei int) bool {
	e := l.p.edges[ei]
	if e.from == e.to {
		return true
	}
	fp, tp := l.ports[ei][0], l.ports[ei][1]
	if fp < 0 || tp < 0 || fp >= len(l.shapes[e.from].Connections) ||
		tp >= len(l.shapes[e.to].Connections) {
		return false
	}
	fx, fy := l.shapes[e.from].ConnectionPointWorldPos(fp)
	tx, ty := l.shapes[e.to].ConnectionPointWorldPos(tp)
	if l.p.dir.vertical() {
		return fx == tx
	}
	return fy == ty
}

// placeCross lays every rank out across the axis the layout flows along: the
// nodes of one rank side by side, each rank centred on the cross axis. The
// result is normalised to world coordinates — dummies included, so a long edge
// can route down the column its dummy was given — and written to the shape's
// cross-axis coordinate. The primary axis is placed by position once the rank
// gaps are known.
//
// Cross positions never depend on the rank gaps, which is what lets the ports
// be spread and the gaps measured before the graph is placed along the primary
// axis.
func (l *layered) placeCross(shapes []*model.Shape) {
	for _, rank := range l.ranks {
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
			g.cross = offset
			offset += g.w + cellNodeSep
		}
	}

	// A graph laid out bottom-up or right-to-left is mirrored onto the canvas by
	// flipping the coordinate its main axis runs along (and, with it, the cross
	// axis, so the drawing is not upside down).
	if l.p.dir.primaryNegated() {
		for _, g := range l.nodes {
			g.cross = -g.cross - g.w
		}
	}
	minCross := maxInt
	for _, g := range l.nodes {
		if g.real < 0 {
			continue
		}
		if g.cross < minCross {
			minCross = g.cross
		}
	}
	vertical := l.p.dir.vertical()
	for _, g := range l.nodes {
		g.cross = g.cross - minCross + cellMargin
	}
	for i, s := range shapes {
		g := l.nodes[l.byReal[i]]
		if vertical {
			s.X = g.cross
		} else {
			s.Y = g.cross
		}
	}
	l.alignLanes()
}

// alignLanes pulls the dummies of every multi-rank edge onto one column, so the
// edge drops straight down its lane instead of zigzagging between the slots its
// dummies happened to hold in each rank. The slot nearest the source is
// preferred; a column that would run through a node further down the graph is
// rejected in favour of one that stays clear, so the lane the router is asked
// to draw is one it can actually follow.
func (l *layered) alignLanes() {
	for _, chain := range l.chains {
		if len(chain) <= 2 {
			continue
		}
		dummies := chain[1 : len(chain)-1]
		src, tgt := l.nodes[chain[0]], l.nodes[chain[len(chain)-1]]
		// The slot nearest the source is the preferred lane; any other slot of
		// the same edge is a fallback, tried in order, and the first column that
		// stays clear of the nodes below wins.
		best, bestHits := l.nodes[dummies[0]].cross, l.laneHits(l.nodes[dummies[0]].cross, src, tgt)
		for _, gi := range dummies[1:] {
			c := l.nodes[gi].cross
			hits := l.laneHits(c, src, tgt)
			if hits < bestHits {
				best, bestHits = c, hits
			}
			if bestHits == 0 {
				break
			}
		}
		for _, gi := range dummies {
			l.nodes[gi].cross = best
		}
	}
}

// laneHits counts the real nodes a lane running along the cross coordinate c
// would cut through: the nodes of the source's rank beside it and of every rank
// it drops through, the source and the target excluded.
func (l *layered) laneHits(c int, src, tgt *gnode) int {
	hits := 0
	for _, g := range l.nodes {
		if g.real < 0 || g == src || g == tgt {
			continue
		}
		if g.rank < src.rank || g.rank > tgt.rank {
			continue
		}
		s := l.shapes[g.real]
		if l.p.dir.vertical() {
			// A lane runs down a column: it clips a node whose x span it sits
			// inside.
			if s.X <= c && c < s.X+s.Width {
				hits++
			}
		} else {
			if s.Y <= c && c < s.Y+s.Height {
				hits++
			}
		}
	}
	return hits
}

// position lays the graph out along the primary axis: one band per rank, the
// nodes of a rank centred in their band, and every rank gap left tall enough
// for the tracks it carries. Dummies are placed with the real nodes and all
// coordinates are normalised to world space, so a dummy's cross and prim are
// the point a long edge's lane runs through.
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
		for _, gi := range rank {
			g := l.nodes[gi]
			g.prim = cursor + (band-g.h)/2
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
		}
	}
	minPrim := maxInt
	for _, g := range l.nodes {
		if g.real < 0 {
			continue
		}
		if g.prim < minPrim {
			minPrim = g.prim
		}
	}
	vertical := l.p.dir.vertical()
	l.primShift = cellMargin - minPrim
	for _, g := range l.nodes {
		g.prim = g.prim + l.primShift
	}
	for i, s := range shapes {
		g := l.nodes[l.byReal[i]]
		if vertical {
			s.Y = g.prim
		} else {
			s.X = g.prim
		}
	}
}

const maxInt = 1 << 30

// spreadPorts decides which side of each node every edge attaches to and gives
// each edge end its own connection point, so two connectors landing on the same
// side of a shape never share a cell. It runs after placeCross (the ports are
// measured along the cross axis) and before sizeGaps (which needs to know the
// columns the ports sit on).
func (l *layered) spreadPorts(shapes []*model.Shape) {
	l.chooseBackSides()
	exitSide, entrySide := l.p.dir.forwardSides()

	// Group the edges by the side of each node they attach to, so the ports on a
	// crowded side can be spread.
	bySide := make(map[int][]sideSlot)
	sideKey := func(n int, side model.Side) int { return n*4 + int(side) }

	for ei, e := range l.p.edges {
		fromSide, toSide := exitSide, entrySide
		switch {
		case e.from == e.to:
			// A self-loop leaves and returns on adjacent sides to stay readable.
			fromSide, toSide = model.SideRight, model.SideTop
		case l.isBack(ei):
			// A back edge runs up a lane beside the diagram, on whichever side
			// its stubs cross the fewest boxes: out of that side of its source
			// and back into the same side of its target.
			fromSide, toSide = l.laneSide[ei], l.laneSide[ei]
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
}

// isBack reports whether an edge runs against the layout's flow: its target
// ranks above its source, so it has to travel back up a side lane.
func (l *layered) isBack(ei int) bool {
	e := l.p.edges[ei]
	return e.from != e.to && l.nodes[l.byReal[e.from]].rank > l.nodes[l.byReal[e.to]].rank
}

// chooseBackSides decides which side of the diagram each back edge's lane runs
// past. A back edge leaves its source and re-enters its target on the same
// side, so the two stubs it makes at the source's and the target's rows cross
// every box of those ranks on that side beyond the endpoints. The side that
// crosses the fewest boxes wins; a tie keeps the default lane, the one mermaid's
// own router hangs its back edges on. The cross coordinate a mirrored graph is
// laid out in runs the other way, so its default lane has to be the other side
// too, or the same graph would hang its back edges on opposite sides of the
// canvas depending on which way it flows.
func (l *layered) chooseBackSides() {
	mirrored := l.p.dir.primaryNegated()
	for ei := range l.p.edges {
		if !l.isBack(ei) {
			continue
		}
		src, tgt := l.nodes[l.byReal[l.p.edges[ei].from]], l.nodes[l.byReal[l.p.edges[ei].to]]
		left, right := 0, 0
		for _, g := range l.nodes {
			if g.real < 0 {
				continue
			}
			// Only the nodes sharing an endpoint's rank can sit between that
			// endpoint and a lane beside the diagram.
			var end *gnode
			switch {
			case g == src || g == tgt:
				continue
			case g.rank == src.rank:
				end = src
			case g.rank == tgt.rank:
				end = tgt
			default:
				continue
			}
			if g.cross+g.w/2 < end.cross+end.w/2 {
				left++
			} else {
				right++
			}
		}
		if left < right || (left == right && mirrored) {
			l.laneSide[ei] = model.SideLeft
		}
	}
}

// routeEdges works out how every edge is drawn: the track row its horizontal
// run sits on, and the side lane a back edge travels down. The ports must
// already be assigned (spreadPorts) and the graph placed (position).
func (l *layered) routeEdges(shapes []*model.Shape) {
	// A side lane runs parallel to the layout's main axis, so it is placed past
	// whichever extent the cross axis reaches: the right-hand edge of the
	// diagram for a top-down graph, its bottom edge for a left-to-right one —
	// or, for a back edge chooseBackSides sent to the other side, before the
	// cross axis's near extent instead.
	vertical := l.p.dir.vertical()
	crossExtent, crossMin := 0, maxInt
	for _, s := range shapes {
		lo, hi := s.X, s.X+s.Width
		if !vertical {
			lo, hi = s.Y, s.Y+s.Height
		}
		if hi > crossExtent {
			crossExtent = hi
		}
		if lo < crossMin {
			crossMin = lo
		}
	}

	// Count the lanes on each side, then slide the whole drawing along the
	// cross axis so a near lane's column stays on the canvas: lanes stack
	// cellLaneSep apart past the near extent, which can reach below zero.
	far, near := 0, 0
	farOf := make([]int, len(l.p.edges))
	nearOf := make([]int, len(l.p.edges))
	for ei := range l.p.edges {
		if !l.isBack(ei) {
			continue
		}
		l.lanes++
		if l.laneSide[ei] == model.SideLeft {
			nearOf[ei] = near
			near++
			continue
		}
		farOf[ei] = far
		far++
	}
	if shift := cellLaneSep*near - crossMin; shift > 0 {
		for i := range shapes {
			if vertical {
				shapes[i].X += shift
			} else {
				shapes[i].Y += shift
			}
		}
		for _, g := range l.nodes {
			g.cross += shift
		}
		crossMin += shift
	}

	for ei := range l.p.edges {
		if !l.isBack(ei) {
			continue
		}
		// A back edge runs up a lane beside the diagram, on the side it was
		// sent to; each lane on one side sits cellLaneSep past the last.
		if l.laneSide[ei] == model.SideLeft {
			l.laneOf[ei] = crossMin - cellLaneSep*(1+nearOf[ei])
			continue
		}
		l.laneOf[ei] = crossExtent + cellLaneSep*(1+farOf[ei])
	}

	l.assignTracks()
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
		// The slots are ordered by the other end's rank position, which runs along
		// the cross axis in the layout's own direction. A graph laid out bottom-up
		// or right-to-left is mirrored onto the canvas, so that order runs the other
		// way there: hand the offsets over reversed, or every port on a crowded side
		// lands opposite the node it leads to and the edges cross for nothing.
		if l.p.dir.primaryNegated() {
			for a, b := 0, len(offsets)-1; a < b; a, b = a+1, b-1 {
				offsets[a], offsets[b] = offsets[b], offsets[a]
			}
		}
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
		// A shape whose sides slant inwards carries its left and right points
		// on the drawn outline, which the inset gives row by row; a connector
		// must attach to the shape it appears to touch.
		if side == model.SideLeft {
			cp.OffsetX = s.RowLeftInset(cp.OffsetY)
		} else {
			cp.OffsetX = s.Width - s.RowRightInset(cp.OffsetY)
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
func (l *layered) assignTracks() {
	// Edges are grouped by the gap they run through; each gets its own row so
	// no two overlap. The ones that reach furthest across the diagram are given
	// the outer rows, so a fan of edges nests instead of crossing. An edge that
	// needs no horizontal run — one down its own lane, one spanning several
	// ranks down its dummy lanes, one joining two nodes of a rank along their
	// facing sides, or one whose ports already line up — gets no track.
	byGap := make(map[int][]int)
	for ei := range l.p.edges {
		if l.laneOf[ei] >= 0 || len(l.chains[ei]) != 2 || l.straight(ei) {
			continue
		}
		e := l.p.edges[ei]
		if l.nodes[l.byReal[e.from]].rank == l.nodes[l.byReal[e.to]].rank {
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
		// bandTop is a layout-space coordinate; the track it seeds is a world one,
		// so it has to be carried through the same mapping position applied: added
		// to the normalisation offset for a graph flowing forwards, reflected
		// through it for one laid out bottom-up or right-to-left. Each track of the
		// gap is measured in layout space, past the previous one, and mirrored with
		// it, so the tracks stay stacked into the gap however the graph runs.
		negated := l.p.dir.primaryNegated()
		for i, ei := range edges {
			row := l.bandTop[r] + l.bandHeight(r) + cellTrackMargin + i*cellEdgeSep
			if negated {
				row = l.primShift - row
			} else {
				row += l.primShift
			}
			l.trackOf[ei] = row
		}
	}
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

	// A long edge follows the lane its dummies were given: a stub out of the
	// source, a run across to the lane, the run down the lane, a run across to
	// the target's column and a stub into the target. Every leg is orthogonal,
	// so the lane touches both shapes instead of fragmenting into a diagonal
	// jump at each end.
	if len(l.chains[ei]) > 2 {
		if pts := l.laneRoute(ei, fx, fy, tx, ty, vertical); len(pts) > 0 {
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

// laneRoute builds the corners of the orthogonal route a long, dummy-carried
// edge follows: a stub out of the source, a run across to the lane its dummies
// mark, the run down the lane, a run across to the target's column and a stub
// into the target. Handing the renderer only the lane's own points would leave
// the first and last leg diagonal, which the router draws as a bare jump — an
// isolated cell at each end and a lane that touches neither shape.
func (l *layered) laneRoute(ei, fx, fy, tx, ty int, vertical bool) []model.Point {
	dummies := l.chains[ei][1 : len(l.chains[ei])-1]
	lane := l.nodes[dummies[0]].cross

	// Work in (along, cross) coordinates: "along" is the axis the layout flows
	// along (rows for a top-down graph, columns for a left-right one) and
	// "cross" the other. The lane is a constant-cross column or row.
	fromA, fromC, toA, toC := fx, fy, tx, ty
	if vertical {
		fromA, fromC, toA, toC = fy, fx, ty, tx
	}
	step := 1
	if toA < fromA {
		step = -1
	}
	// The source-side elbow sits in the gap beside the source, the target-side
	// one in the gap beside the target.
	a0 := l.elbow(ei, fromA+step, step, fromC, lane, toA)
	a1 := l.elbow(ei, toA-step, -step, toC, lane, fromA)
	if vertical {
		return []model.Point{
			{X: fx, Y: a0},
			{X: lane, Y: a0},
			{X: lane, Y: a1},
			{X: tx, Y: a1},
		}
	}
	return []model.Point{
		{X: a0, Y: fy},
		{X: a0, Y: lane},
		{X: a1, Y: lane},
		{X: a1, Y: ty},
	}
}

// elbow scans from start towards limit and returns the first coordinate the
// horizontal run of a long edge may turn on: one no shape occupies across the
// run's cross span and no other edge's track uses across an overlapping span.
// It returns start when no such coordinate exists, so the route degrades to
// the nearest gap row instead of failing.
func (l *layered) elbow(ei, start, step, portCross, lane, limit int) int {
	lo, hi := portCross, lane
	if lo > hi {
		lo, hi = hi, lo
	}
	for a := start; (a-limit)*step < 0; a += step {
		if l.elbowClear(ei, a, lo, hi) {
			return a
		}
	}
	return start
}

// elbowClear reports whether the along-axis coordinate a is free for a
// horizontal run spanning [lo,hi] in cross coordinates: no shape occupies it
// there, and no other edge's track runs along it across an overlapping span.
func (l *layered) elbowClear(ei, a, lo, hi int) bool {
	vertical := l.p.dir.vertical()
	for i := range l.shapes {
		s := l.shapes[i]
		// (aLo,aHi) is the shape's span along the flow axis, (cLo,cHi) its span
		// across it.
		var aLo, aHi, cLo, cHi int
		if vertical {
			aLo, aHi, cLo, cHi = s.Y, s.Y+s.Height-1, s.X, s.X+s.Width-1
		} else {
			aLo, aHi, cLo, cHi = s.X, s.X+s.Width-1, s.Y, s.Y+s.Height-1
		}
		if a >= aLo && a <= aHi && lo <= cHi && cLo <= hi {
			return false
		}
	}
	for ej := range l.p.edges {
		if ej == ei || l.trackOf[ej] < 0 {
			continue
		}
		e := l.p.edges[ej]
		fx, fy := l.shapes[e.from].ConnectionPointWorldPos(l.ports[ej][0])
		tx, ty := l.shapes[e.to].ConnectionPointWorldPos(l.ports[ej][1])
		tlo, thi := fx, tx
		if !vertical {
			tlo, thi = fy, ty
		}
		if tlo > thi {
			tlo, thi = thi, tlo
		}
		if l.trackOf[ej] == a && lo <= thi && tlo <= hi {
			return false
		}
	}
	return true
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
