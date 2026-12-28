// Architecture diagrams (mermaid "architecture", or "architecture-beta" on
// older mermaid) describe a system as services grouped into containers, joined
// by links.
//
//	service gw(internet)[Gateway] in edge
//	group edge(cloud)[Cloud Edge]
//	gw:R --> L:api
//
// A service becomes a tdraw shape chosen from its icon name, a group becomes a
// rounded box enclosing the services declared inside it with its title drawn at
// its top-left, and a link becomes a connector attached on the sides the source
// names.
//
//	architecture-beta
//	    group api(cloud)[API]
//	    service web(server)[Web] in api
//	    service db(database)[DB] in api
//	    web:R --> L:db
//
// The icons mermaid bundles are mapped onto the shapes tdraw has: database and
// disk icons become cylinders, a cloud becomes an ellipse and an internet icon
// becomes a circle. Any other icon becomes a plain box, because tdraw has no
// icon set of its own.
package mermaid

import (
	"regexp"
	"strings"

	"github.com/juan/tdraw/internal/model"
	"github.com/mattn/go-runewidth"
)

// Architecture-diagram layout spacing, in cells.
const (
	archGap      = 4 // space between two sibling services or groups
	archPad      = 2 // space inside a group, between its border and its contents
	archTitleH   = 1 // rows a group reserves for its title
	archMinGroup = 24
	groupMinH    = 9 // floor for a group's height
	// archTitleGap is the blank rows between a group's title and the members
	// below it, and archTitleLeft how far in from the border the title starts
	// (mermaid's titleGap and titleLeft, in cells).
	archTitleGap  = 1
	archTitleLeft = 2
)

// archNode is one service, group or junction of an architecture diagram.
type archNode struct {
	id      string
	label   string
	icon    string
	isGroup bool
	parent  string // id of the containing group, "" for a top-level node
	order   int    // declaration order, used to keep the layout stable
}

// archBuilder accumulates an architecture diagram while it is parsed.
type archBuilder struct {
	nodes []*archNode
	byID  map[string]*archNode
	edges []archEdge
	// shapes maps a node id onto the shape drawn for it, filled in by layout.
	shapes map[string]*model.Shape
	doc    *model.Document
}

// archEdge is one link between two nodes, attached on named sides.
type archEdge struct {
	from       string
	fromSide   int // model.Side of the source's attachment
	to         string
	toSide     int // model.Side of the target's attachment, -1 to infer
	style      model.ConnectorStyle
	arrowStart bool
	arrowEnd   bool
}

// parseArchitecture converts mermaid architecture source into a tdraw document.
func parseArchitecture(src string) (*model.Document, error) {
	b := &archBuilder{byID: make(map[string]*archNode), shapes: make(map[string]*model.Shape)}
	b.parse(src)
	if len(b.nodes) == 0 {
		return nil, errNoContent(src, "services")
	}
	b.layout()
	return b.doc, nil
}

// parse reads every statement of the source.
func (b *archBuilder) parse(src string) {
	stmts := splitStatements(src)
	for i, stmt := range stmts {
		fields := strings.Fields(stmt)
		if len(fields) == 0 {
			continue
		}
		keyword := strings.ToLower(fields[0])
		if i == 0 && (keyword == "architecture" || keyword == "architecture-beta") {
			continue
		}
		switch keyword {
		case "service":
			b.declare(stmt, false)
		case "group":
			b.declare(stmt, true)
		case "junction":
			b.declare(stmt, false)
		default:
			b.edge(stmt)
		}
	}
}

// declRe matches a service or group declaration:
//
//	service id(icon)[Title] in parent
//
// The icon and the title are both optional.
var declRe = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*(?:\(([^)]*)\))?\s*(?:\[([^\]]*)\])?\s*(?:in\s+([A-Za-z0-9_-]+))?\s*$`)

// declare records a service or group. A declaration that does not match is
// skipped rather than reported.
func (b *archBuilder) declare(stmt string, isGroup bool) {
	m := declRe.FindStringSubmatch(strings.TrimSpace(stmt[len(strings.Fields(stmt)[0]):]))
	if m == nil {
		return
	}
	id := m[1]
	label := strings.TrimSpace(m[3])
	if label == "" {
		label = id
	} else {
		label = cleanLabel(m[3])
	}
	n := &archNode{
		id:      id,
		label:   label,
		icon:    strings.TrimSpace(m[2]),
		isGroup: isGroup,
		parent:  strings.TrimSpace(m[4]),
		order:   len(b.nodes),
	}
	b.nodes = append(b.nodes, n)
	b.byID[id] = n
}

// edgeRe matches a link between two nodes:
//
//	a:R --> L:b      a{grp}:R --> L:b      a:R --> b
//
// The target's attachment side is optional; the sides are single letters.
var edgeRe = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*(?:\{[^}]*\})?\s*:\s*([TBLRtblr])\s*(.*?)\s*(?:([TBLRtblr])\s*:\s*)?([A-Za-z0-9_-]+)\s*(?:\{[^}]*\})?\s*$`)

// sideChars maps the mermaid attachment letters onto tdraw sides.
var sideChars = map[byte]model.Side{
	'T': model.SideTop,
	'R': model.SideRight,
	'B': model.SideBottom,
	'L': model.SideLeft,
}

// edgePoint maps an attachment letter onto the index of the shape's default
// connection point for that side.
var edgePoint = map[model.Side]int{
	model.SideTop: 0, model.SideRight: 1, model.SideBottom: 2, model.SideLeft: 3,
}

// edge parses one link statement.
func (b *archBuilder) edge(stmt string) {
	m := edgeRe.FindStringSubmatch(strings.TrimSpace(stmt))
	if m == nil {
		return
	}
	e := archEdge{
		from:     m[1],
		fromSide: int(sideLetter(m[2])),
		to:       m[5],
		toSide:   -1,
		style:    model.ConnectorSolid,
		arrowEnd: true,
	}
	if m[4] != "" {
		e.toSide = int(sideLetter(m[4]))
	}
	op := strings.TrimSpace(m[3])
	e.arrowStart = strings.HasPrefix(op, "<")
	e.arrowEnd = strings.HasSuffix(op, ">")
	if strings.ContainsAny(op, ".~") {
		e.style = model.ConnectorDashed
	}
	// A link written without arrows ("a:R -- L:b") is an open association.
	if !e.arrowStart && !e.arrowEnd {
		return
	}
	b.declareRef(e.from)
	b.declareRef(e.to)
	b.edges = append(b.edges, e)
}

// declareRef records a node an edge refers to but no declaration introduced.
func (b *archBuilder) declareRef(id string) {
	if _, found := b.byID[id]; found {
		return
	}
	n := &archNode{id: id, label: id, order: len(b.nodes)}
	b.nodes = append(b.nodes, n)
	b.byID[id] = n
}

// sideLetter maps an attachment letter onto a side. An unrecognised letter
// falls back to the top, the least surprising default.
func sideLetter(s string) model.Side {
	if s == "" {
		return model.SideTop
	}
	if side, ok := sideChars[byte(strings.ToUpper(s)[0])]; ok {
		return side
	}
	return model.SideTop
}

// archIconSpec maps a mermaid architecture icon onto the tdraw shape that best
// stands in for it.
//
// Every icon is floored at the size of a plain box: mermaid's icons are all the
// same size, and keeping the services the same height is what lets the links
// between them run straight instead of doubling back over a taller neighbour.
func archIconSpec(icon string) shapeSpec {
	switch strings.ToLower(icon) {
	case "database", "disk", "diskstack", "tape":
		return boxSpec(model.ShapeCylinder, model.BorderSingle)
	case "cloud", "clouds", "internet", "globe", "network":
		return blobSpec(model.ShapeEllipse)
	case "server", "srv", "laptop", "cpu":
		return boxSpec(model.ShapeRect, model.BorderDouble)
	}
	return boxSpec(model.ShapeRect, model.BorderSingle)
}

// blobSpec is a rounded shape standing in for a cloud or internet icon. Its
// interior is far narrower than its bounding box, so it needs the extra padding
// a diamond or circle needs to keep its label clear of the outline.
func blobSpec(t model.ShapeType) shapeSpec {
	return shapeSpec{
		shapeType: t,
		border:    model.BorderSingle,
		minW:      minBoxW + 4,
		minH:      minBoxH,
		padX:      10,
		padY:      2,
	}
}

// groupSpec is the box drawn around a group's members. Its size comes from the
// members rather than from the label, so only its floor is fixed here.
func groupSpec() shapeSpec {
	return shapeSpec{
		shapeType: model.ShapeRect,
		border:    model.BorderRounded,
		minW:      archMinGroup,
		minH:      groupMinH,
		padX:      archPad,
		padY:      archPad,
	}
}

// layout builds every shape and connector of the diagram.
//
// The tree is measured before anything is drawn: a group's box has to enclose
// the members declared inside it, so its size is only known once they are.
// The top-level nodes are placed on the same grid the groups' members are, so
// the sides a link between two services names decide where they end up rather
// than their declaration order.
func (b *archBuilder) layout() {
	b.doc = model.NewDocument()

	roots := b.roots()
	g := b.gridFor("", roots)
	for _, r := range roots {
		c := g.cell[r.id]
		kw, kh := b.size(r)
		b.place(r,
			marginX+c[0]*(g.cellW+archGap)+(g.cellW-kw)/2,
			marginY+c[1]*(g.cellH+archGap)+(g.cellH-kh)/2)
	}
	b.connect()
	b.growCanvas()
}

// roots returns the top-level nodes, in declaration order. A node whose parent
// is missing or is itself counts as a root, so a typo cannot swallow it.
func (b *archBuilder) roots() []*archNode {
	var roots []*archNode
	for _, n := range b.nodes {
		if p, ok := b.byID[n.parent]; ok && n.parent != "" && p != n {
			continue
		}
		roots = append(roots, n)
	}
	sortNodes(roots)
	return roots
}

// size returns the width and height a node occupies.
//
// A group is sized from the grid its members are placed on: the bounding box of
// that grid, inset by the group's padding on every side and widened so its title
// fits beside the border it sits on.
func (b *archBuilder) size(n *archNode) (int, int) {
	if !n.isGroup {
		return fitSize(archIconSpec(n.icon), labelLines(n.label))
	}
	ml := b.gridFor(n.id, b.members(n))
	w := ml.width + archPad*2
	h := ml.height + archTitleH + archTitleGap + archPad*2
	// The title sits inside the top border, so the group has to be wide enough
	// for it; mermaid widens the group rather than letting the title hang out.
	if tw := textWidth(n.label) + archTitleLeft*2; tw > w {
		w = tw
	}
	return max(w, archMinGroup), max(h, groupMinH)
}

// memberGrid is where the members of one group sit, as cells of a grid sized to
// the largest member.
type memberGrid struct {
	// cell holds the (column, row) of a member, relative to the group's
	// contents.
	cell map[string][2]int
	// width and height are the bounding box of the placed members, in cells.
	width, height int
	// cellW and cellH are the size of one grid cell.
	cellW, cellH int
}

// grid places the members of a group on a grid, following the sides each link
// between them names.
//
// This is mermaid's compass rule: a link "a:R --> L:b" says b is reached from
// the right of a and arrives on its left, so b belongs in the cell to the right
// of a; "a:B --> T:b" puts b below a. Members are placed one at a time, each
// next to the member its link already has a position for, and any member no
// link mentions is left to fill the next free cell.
func (b *archBuilder) gridFor(parentID string, kids []*archNode) *memberGrid {
	g := &memberGrid{cell: map[string][2]int{}}
	if len(kids) == 0 {
		g.cellW, g.cellH = archMinGroup, groupMinH
		g.width, g.height = 0, 0
		return g
	}
	g.cellW, g.cellH = 1, 1
	for _, k := range kids {
		w, h := b.size(k)
		if w > g.cellW {
			g.cellW = w
		}
		if h > g.cellH {
			g.cellH = h
		}
	}

	placed := map[string]bool{}
	at := func(id string, c, r int) bool {
		if placed[id] {
			return false
		}
		g.cell[id] = [2]int{c, r}
		placed[id] = true
		return true
	}
	// Start from the first member in declaration order.
	at(kids[0].id, 0, 0)

	// Follow the links between members until nothing more can be placed. An
	// edge is only a placement constraint when both of its ends are members of
	// this group; a link to a member of another group is resolved when that
	// group is laid out.
	for moved := true; moved; {
		moved = false
		for _, e := range b.edges {
			ai, aok := b.byID[e.from]
			bi, bok := b.byID[e.to]
			if !aok || !bok || ai.parent != parentID || bi.parent != parentID || ai == bi {
				continue
			}
			switch {
			// The unplaced end goes in the direction the placed end's own side
			// points: "a:R --> L:b" leaves a facing right, so b belongs to its
			// right and arrives on its left.
			case placed[e.from] && !placed[e.to]:
				d := outward(model.Side(e.fromSide))
				if d == (point{}) {
					continue
				}
				c := g.cell[e.from]
				if at(e.to, c[0]+d.x, c[1]+d.y) {
					moved = true
				}
			case placed[e.to] && !placed[e.from]:
				d := outward(model.Side(e.toSide))
				if d == (point{}) {
					continue
				}
				c := g.cell[e.to]
				if at(e.from, c[0]+d.x, c[1]+d.y) {
					moved = true
				}
			}
		}
	}

	// Anything no link mentioned fills the next free cell, row by row.
	taken := map[[2]int]bool{}
	for _, c := range g.cell {
		taken[c] = true
	}
	for _, k := range kids {
		if placed[k.id] {
			continue
		}
		for r := 0; ; r++ {
			found := false
			for c := 0; ; c++ {
				if !taken[[2]int{c, r}] {
					g.cell[k.id] = [2]int{c, r}
					taken[[2]int{c, r}] = true
					found = true
					break
				}
			}
			if found {
				break
			}
		}
	}

	// Normalise onto a grid anchored at zero.
	minC, minR := 0, 0
	for _, c := range g.cell {
		if c[0] < minC {
			minC = c[0]
		}
		if c[1] < minR {
			minR = c[1]
		}
	}
	cols, rows := 0, 0
	for id, c := range g.cell {
		c[0] -= minC
		c[1] -= minR
		g.cell[id] = c
		if c[0]+1 > cols {
			cols = c[0] + 1
		}
		if c[1]+1 > rows {
			rows = c[1] + 1
		}
	}
	g.width = cols*g.cellW + max(cols-1, 0)*archGap
	g.height = rows*g.cellH + max(rows-1, 0)*archGap
	return g
}

// point is a one-cell step on the grid.
type point struct{ x, y int }

// outward returns the cell step from a shape to whatever sits on the given side
// of it. An unknown side steps nowhere.
func outward(side model.Side) point {
	switch side {
	case model.SideRight:
		return point{1, 0}
	case model.SideLeft:
		return point{-1, 0}
	case model.SideTop:
		return point{0, -1}
	case model.SideBottom:
		return point{0, 1}
	}
	return point{}
}

// place draws one node and everything it contains at (x, y), and returns the
// width it occupies.
func (b *archBuilder) place(n *archNode, x, y int) int {
	if !n.isGroup {
		return b.placeService(n, x, y)
	}

	w, h := b.size(n)

	// The container goes in before its members: a shape paints its fill over
	// everything drawn under it, so a box added last would erase the services
	// inside it. Its outline is clear of them, so drawing order costs nothing.
	s := model.NewShape(model.ShapeRect, x, y, w, h)
	s.BorderStyle = model.BorderRounded
	// The group is a container, not an object: links between its members run
	// through it rather than detouring around the outside.
	s.PassThrough = true
	b.doc.AddShape(s)
	b.shapes[n.id] = s

	g := b.gridFor(n.id, b.members(n))
	// The contents are centred in the group's inner area, below the band the
	// title sits on.
	innerW := w - archPad*2
	innerH := h - archTitleH - archTitleGap - archPad*2
	ox := x + archPad + max((innerW-g.width)/2, 0)
	oy := y + archTitleH + archTitleGap + archPad + max((innerH-g.height)/2, 0)
	for _, k := range b.members(n) {
		c := g.cell[k.id]
		kw, kh := b.size(k)
		// A member is centred in its own cell, so a group of differently sized
		// services still reads as a row or as a grid.
		b.place(k,
			ox+c[0]*(g.cellW+archGap)+(g.cellW-kw)/2,
			oy+c[1]*(g.cellH+archGap)+(g.cellH-kh)/2)
	}

	// A group's title sits inside its top border, at the left: tdraw centres a
	// shape's content, so the title cannot live in the box itself.
	t := model.NewShape(model.ShapeText, x+archTitleLeft, y+1, textWidth(n.label)+2, 1)
	t.BorderStyle = model.BorderNone
	t.Content = []string{n.label}
	b.doc.AddShape(t)

	return w
}

// members returns the direct members of a group, in declaration order.
func (b *archBuilder) members(n *archNode) []*archNode {
	var kids []*archNode
	for _, c := range b.nodes {
		if c.parent == n.id && c != n {
			kids = append(kids, c)
		}
	}
	sortNodes(kids)
	return kids
}

// placeService draws one service and returns its width.
func (b *archBuilder) placeService(n *archNode, x, y int) int {
	sp := archIconSpec(n.icon)
	lines := labelLines(n.label)
	w, h := fitSize(sp, lines)
	s := model.NewShape(sp.shapeType, x, y, w, h)
	s.BorderStyle = sp.border
	s.Content = lines
	b.doc.AddShape(s)
	b.shapes[n.id] = s
	return w
}

// connect wires every link up between the shapes it names. A link whose
// endpoint has no shape is dropped rather than left dangling.
func (b *archBuilder) connect() {
	for _, e := range b.edges {
		from, to := b.shapes[e.from], b.shapes[e.to]
		if from == nil || to == nil {
			continue
		}
		fromPoint, toPoint := linkPoints(from, to, e)
		c := model.NewConnector(from.ID, fromPoint, to.ID, toPoint)
		c.Style = e.style
		c.ArrowStart = e.arrowStart
		c.ArrowEnd = e.arrowEnd
		b.doc.AddConnector(c)
	}
}

// linkPoints picks the pair of connection points a link uses.
//
// The sides the source names are honoured when the two shapes really are placed
// that way round. When they are not — a diagram that says "from the bottom of
// A to the top of B" about two services sitting side by side — the facing sides
// are used instead: a route that has to double back around a shape it is level
// with reads as noise, and the declared side carries no meaning in ASCII.
func linkPoints(from, to *model.Shape, e archEdge) (int, int) {
	fs, ts := model.Side(e.fromSide), model.Side(e.toSide)
	if e.toSide >= 0 && leavesAlong(fs, from, to) && entersAlong(ts, from, to) {
		return edgePoint[fs], edgePoint[ts]
	}
	switch {
	case from.X+from.Width <= to.X:
		return edgePoint[model.SideRight], edgePoint[model.SideLeft]
	case to.X+to.Width <= from.X:
		return edgePoint[model.SideLeft], edgePoint[model.SideRight]
	case from.Y+from.Height <= to.Y:
		return edgePoint[model.SideBottom], edgePoint[model.SideTop]
	default:
		return edgePoint[model.SideTop], edgePoint[model.SideBottom]
	}
}

// leavesAlong reports whether from is placed so a connector leaving it along s
// can travel towards to.
func leavesAlong(s model.Side, from, to *model.Shape) bool {
	switch s {
	case model.SideTop:
		return to.Y+to.Height <= from.Y
	case model.SideBottom:
		return to.Y >= from.Y+from.Height
	case model.SideLeft:
		return to.X+to.Width <= from.X
	case model.SideRight:
		return to.X >= from.X+from.Width
	}
	return false
}

// entersAlong reports whether to is placed so a connector arriving at it along
// s comes from the side from is on.
func entersAlong(s model.Side, from, to *model.Shape) bool {
	switch s {
	case model.SideTop:
		return to.Y >= from.Y+from.Height
	case model.SideBottom:
		return to.Y+to.Height <= from.Y
	case model.SideLeft:
		return to.X >= from.X+from.Width
	case model.SideRight:
		return to.X+to.Width <= from.X
	}
	return false
}

// labelLines splits a node's label into trimmed content lines.
func labelLines(label string) []string {
	lines := strings.Split(label, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines
}

// textWidth returns the widest line of a label.
func textWidth(label string) int {
	w := 0
	for _, l := range labelLines(label) {
		if v := runewidth.StringWidth(l); v > w {
			w = v
		}
	}
	return max(w, 1)
}

// sortNodes orders nodes by declaration so the layout is stable.
func sortNodes(ns []*archNode) {
	for i := 1; i < len(ns); i++ {
		for j := i; j > 0 && ns[j].order < ns[j-1].order; j-- {
			ns[j], ns[j-1] = ns[j-1], ns[j]
		}
	}
}

// growCanvas enlarges the document to cover the diagram.
func (b *archBuilder) growCanvas() {
	maxX, maxY := 0, 0
	for i := range b.doc.Shapes {
		s := &b.doc.Shapes[i]
		if v := s.X + s.Width; v > maxX {
			maxX = v
		}
		if v := s.Y + s.Height; v > maxY {
			maxY = v
		}
	}
	b.doc.ExpandToFit()
	if w := maxX + marginX; w > b.doc.Width {
		b.doc.Width = w
	}
	if h := maxY + marginY; h > b.doc.Height {
		b.doc.Height = h
	}
}
