// Package mermaid converts Mermaid diagrams into tdraw documents. It handles
// three diagram types, told apart by the keyword the source opens with:
// flowcharts ("graph"/"flowchart", and any source with no recognised header),
// sequence diagrams ("sequenceDiagram"/"sequence", see sequence.go) and
// architecture diagrams ("architecture"/"architecture-beta", see
// architecture.go).
//
//	graph TD; A-->B;
//
//	flowchart LR
//	  Start[Begin] -->|valid| Check{Is it ok?}
//	  Check -->|no| Fix[Fix it]
//	  Check -.-> Store[(logs)]
//	  Fix ==> Done((Done))
//
// Node syntax is mapped onto tdraw shapes as follows:
//
//	[text]     Rect
//	(text)     Rect with a rounded border
//	((text))   Circle
//	{text}     Diamond
//	[[text]]   Subroutine
//	[(text)]   Cylinder
//	{{text}}   Hexagon
//	>text]     Rect (asymmetric / flag)
//	([text])   Rect with a rounded border (stadium / terminator)
//	[/text\]   Trapezoid (also [\text/])
//
// Edge syntax is mapped as follows:
//
//	-->        solid link with an arrowhead
//	---        solid open link (no arrowheads)
//	-.->       dashed link with an arrowhead
//	==> ==     solid (tdraw has no thick style, so thickness is dropped)
//	<-->       solid link with arrowheads at both ends
//	--x --o    not supported: the decorations are dropped
//
// Edge labels work in both mermaid forms, "A -->|label| B" and
// "A -- label --> B". "&" node chaining, subgraph nesting and styling
// directives are ignored.
//
// Unparseable statements are skipped rather than reported: a diagram the user
// half-remembers should still produce the shapes it can.
package mermaid

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/juan/tdraw/internal/model"
	"github.com/mattn/go-runewidth"
)

// Direction is the layout direction of a mermaid flowchart.
type Direction int

const (
	// DirTopDown lays the graph out downwards (mermaid TD / TB).
	DirTopDown Direction = iota
	// DirBottomUp lays the graph out upwards (mermaid BT).
	DirBottomUp
	// DirLeftRight lays the graph out left-to-right (mermaid LR).
	DirLeftRight
	// DirRightLeft lays the graph out right-to-left (mermaid RL).
	DirRightLeft
)

// String returns the mermaid keyword for the direction.
func (d Direction) String() string {
	switch d {
	case DirBottomUp:
		return "BT"
	case DirLeftRight:
		return "LR"
	case DirRightLeft:
		return "RL"
	default:
		return "TD"
	}
}

// Size floors for generated shapes. These are the defaults the parser aims
// for; a shape only grows past them when its label needs the room.
const (
	minBoxW, minBoxH     = 15, 5  // rect, rounded rect, subroutine, flag, cylinder
	minDiamondW, minDiaH = 15, 10 // diamond
	minCircleW, minCirH  = 15, 10 // circle
)

// Layout spacing, in cells. The values are mermaid's compact cell profile; the
// flowchart engine in celllayout.go uses the named constants there, and these
// are kept for the sequence and architecture layouts.
const (
	marginX  = cellMargin
	marginY  = cellMargin
	layerGap = cellRankSep
	nodeGap  = cellNodeSep
)

// shapeSpec is the tdraw rendering of one mermaid node shape.
type shapeSpec struct {
	shapeType model.ShapeType
	border    model.BorderStyle
	minW      int
	minH      int
	// padX and padY are the cells left between the label and the outline.
	// Shapes that taper or curve need more than a plain box does.
	padX int
	padY int
}

// boxSpec is a straight-sided box: only its border distinguishes the mermaid
// node kinds that share one.
func boxSpec(shapeType model.ShapeType, border model.BorderStyle) shapeSpec {
	return shapeSpec{
		shapeType: shapeType,
		border:    border,
		minW:      minBoxW,
		minH:      minBoxH,
		padX:      2,
		padY:      2,
	}
}

// roundedSpec is a box with rounded corners, used for mermaid's rounded and
// stadium nodes, which tdraw has no distinct shape for.
func roundedSpec() shapeSpec {
	s := boxSpec(model.ShapeRect, model.BorderRounded)
	return s
}

// taperedSpec is a shape whose sides slant inwards (hexagon, trapezoid), so the
// label needs extra width to stay clear of them.
func taperedSpec(shapeType model.ShapeType) shapeSpec {
	s := boxSpec(shapeType, model.BorderSingle)
	s.padX = 4
	return s
}

// pointySpec is a shape whose visible interior is far narrower than its
// bounding box, so the label needs well beyond the obvious padding.
func pointySpec(shapeType model.ShapeType, minW, minH int) shapeSpec {
	return shapeSpec{
		shapeType: shapeType,
		border:    model.BorderSingle,
		minW:      minW,
		minH:      minH,
		padX:      6,
		padY:      4,
	}
}

func diamondSpec() shapeSpec {
	return pointySpec(model.ShapeDiamond, minDiamondW, minDiaH)
}

func circleSpec() shapeSpec {
	return pointySpec(model.ShapeCircle, minCircleW, minCirH)
}

// nodeForms lists the bracket syntaxes that introduce a node shape, longest and
// most specific opener first so "[[" wins over "[".
var nodeForms = []struct {
	open  string
	close string
	spec  shapeSpec
}{
	{"[[", "]]", boxSpec(model.ShapeSubroutine, model.BorderDouble)}, // subroutine
	{"[(", ")]", boxSpec(model.ShapeCylinder, model.BorderSingle)},   // cylinder / database
	{"[/", `\]`, taperedSpec(model.ShapeTrapezoid)},                  // trapezoid
	{"[\\", "/]", taperedSpec(model.ShapeTrapezoid)},                 // inverse trapezoid
	{"((", "))", circleSpec()},                                       // circle
	{"{{", "}}", taperedSpec(model.ShapeHexagon)},                    // hexagon / preparation
	{"([", "])", roundedSpec()},                                      // stadium / terminator
	{"[", "]", boxSpec(model.ShapeRect, model.BorderSingle)},
	{"(", ")", roundedSpec()},
	{"{", "}", diamondSpec()},
	{">", "]", boxSpec(model.ShapeRect, model.BorderSingle)}, // asymmetric / flag
}

// nodeRec is a parsed mermaid node. Nodes are kept apart from model shapes so
// a node can be redeclared with a new label before anything is built.
type nodeRec struct {
	id    string
	spec  shapeSpec
	label string
}

// edgeRec is one parsed mermaid edge.
type edgeRec struct {
	from       int
	to         int
	style      model.ConnectorStyle
	arrowStart bool
	arrowEnd   bool
	label      string
}

// edgeInfo is the result of matching an edge operator.
type edgeInfo struct {
	style      model.ConnectorStyle
	arrowStart bool
	arrowEnd   bool
	label      string
}

type parser struct {
	nodes []*nodeRec
	index map[string]int
	edges []edgeRec
	doc   *model.Document
	dir   Direction
}

// Parse converts mermaid flowchart source into a tdraw document.
//
// It fails only when the source cannot be a flowchart at all: input with no
// statements, or a header naming a different mermaid diagram type. Individual
// malformed statements are skipped, never fatal.
func Parse(src string) (*model.Document, error) {
	switch detectDiagramKind(src) {
	case kindSequence:
		return parseSequence(src)
	case kindArchitecture:
		return parseArchitecture(src)
	}
	p := &parser{
		index: make(map[string]int),
		doc:   model.NewDocument(),
		dir:   DirTopDown,
	}
	if err := p.parseSource(src); err != nil {
		return nil, err
	}
	if len(p.nodes) == 0 {
		return nil, errNoContent(src, "nodes")
	}
	p.layoutAndBuild()
	return p.doc, nil
}

// errNoContent reports a source that parsed but produced nothing: either it was
// empty or it held no statements of the kind the diagram type needs.
func errNoContent(src, what string) error {
	if strings.TrimSpace(src) == "" {
		return fmt.Errorf("mermaid: empty source")
	}
	return fmt.Errorf("mermaid: no %s found in source", what)
}

// parseSource splits the source into statements and parses each one.
func (p *parser) parseSource(src string) error {
	p.dir = DirTopDown
	for idx, stmt := range splitStatements(src) {
		fields := strings.Fields(stmt)
		if len(fields) == 0 {
			continue
		}
		keyword := strings.ToLower(fields[0])
		if idx == 0 {
			switch keyword {
			case "graph", "flowchart":
				if len(fields) > 1 {
					p.dir = parseDirection(fields[1])
				}
				continue
			}
			if !isFlowchartKeyword(keyword) {
				return fmt.Errorf("mermaid: unsupported diagram type %q", keyword)
			}
			// An unknown first statement is treated as an implicit flowchart
			// so a bare fragment can be pasted in.
		}
		p.parseStatement(stmt)
	}
	return nil
}

// diagramKind is the mermaid diagram type a source declares.
type diagramKind int

const (
	// kindFlowchart is "graph"/"flowchart", and also any source with no
	// recognised header, which is treated as a bare flowchart fragment.
	kindFlowchart diagramKind = iota
	// kindSequence is "sequenceDiagram" and its "sequence" alias.
	kindSequence
	// kindArchitecture is "architecture" and its "architecture-beta" alias.
	kindArchitecture
)

// detectDiagramKind returns the type the source's first statement declares.
func detectDiagramKind(src string) diagramKind {
	for _, stmt := range splitStatements(src) {
		fields := strings.Fields(stmt)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "sequencediagram", "sequence":
			return kindSequence
		case "architecture", "architecture-beta":
			return kindArchitecture
		}
		return kindFlowchart
	}
	return kindFlowchart
}

// isFlowchartKeyword reports whether a lower-cased first word could belong to
// a flowchart. Known diagram types other than flowcharts return false;
// anything unrecognised returns true.
func isFlowchartKeyword(keyword string) bool {
	switch keyword {
	case "graph", "flowchart":
		return true
	case "sequencediagram", "sequence", "classdiagram", "statediagram",
		"statediagram-v2", "erdiagram", "journey", "gantt", "pie", "mindmap",
		"timeline", "gitgraph", "quadrantchart", "requirementdiagram",
		"sankey-beta", "xychart-beta", "block-beta", "c4context", "c4container",
		"information", "architecture", "architecture-beta":
		return false
	}
	return true
}

// parseDirection maps a mermaid direction keyword onto a Direction.
func parseDirection(tok string) Direction {
	switch strings.ToUpper(strings.TrimSpace(tok)) {
	case "BT":
		return DirBottomUp
	case "LR":
		return DirLeftRight
	case "RL":
		return DirRightLeft
	default:
		return DirTopDown
	}
}

// splitStatements splits mermaid source into individual statements. Mermaid
// separates statements with newlines or semicolons and treats "%%" as a
// comment running to the end of the line.
func splitStatements(src string) []string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	out := make([]string, 0, 16)
	inDirective := false
	for _, line := range strings.Split(src, "\n") {
		var rest string
		rest, inDirective = stripComment(line, inDirective)
		for _, part := range splitSemicolons(rest) {
			if t := strings.TrimSpace(part); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// stripComment removes a trailing "%%" comment from a line. A "%%{" opens a
// directive block, which may span several lines; it reports whether such a
// block is still open when the line ends.
func stripComment(line string, inDirective bool) (string, bool) {
	if inDirective {
		if end := strings.Index(line, "}%%"); end >= 0 {
			return line[end+len("}%%"):], false
		}
		return "", true
	}
	for i := 0; i+1 < len(line); i++ {
		if line[i] != '%' || line[i+1] != '%' {
			continue
		}
		head := strings.TrimRight(line[:i], " \t")
		if strings.HasPrefix(strings.TrimLeft(line[i+2:], " \t"), "{") {
			// Directive blocks carry no nodes, so drop the whole thing.
			if end := strings.Index(line[i+2:], "}%%"); end >= 0 {
				return line[i+2+end+len("}%%"):], false
			}
			return head, true
		}
		return head, false
	}
	return line, false
}

// splitSemicolons splits a line on statement-separating semicolons, ignoring
// any that sit inside a quoted label.
func splitSemicolons(s string) []string {
	parts := make([]string, 0, 2)
	start := 0
	var quote rune
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '`':
			quote = r
		case r == ';':
			parts = append(parts, s[start:i])
			start = i + size
		}
		i += size
	}
	return append(parts, s[start:])
}

// noiseKeywords are lower-cased mermaid statement keywords that carry no node
// or edge.
var noiseKeywords = map[string]bool{
	"subgraph": true, "end": true, "style": true, "class": true,
	"classdef": true, "click": true, "linkstyle": true, "direction": true,
	"acctitle": true, "accdescr": true, "autonumber": true,
}

// parseStatement parses one statement: either a lone node declaration or a
// chain of "node edge node" links.
func (p *parser) parseStatement(stmt string) {
	fields := strings.Fields(stmt)
	if len(fields) == 0 || noiseKeywords[strings.ToLower(fields[0])] {
		return
	}
	i := skipSpace(stmt, 0)
	if i >= len(stmt) {
		return
	}
	id, next, spec, hasShape, label := parseNode(stmt, i)
	if id == "" {
		return
	}
	prev := p.internNode(id, spec, hasShape, label)
	for {
		i = skipSpace(stmt, next)
		if i >= len(stmt) {
			return
		}
		e, after, found := p.scanEdge(stmt, i)
		if !found {
			return
		}
		i = skipSpace(stmt, after)
		if i >= len(stmt) {
			return
		}
		id2, next2, spec2, hasShape2, label2 := parseNode(stmt, i)
		if id2 == "" {
			return
		}
		to := p.internNode(id2, spec2, hasShape2, label2)
		p.edges = append(p.edges, edgeRec{
			from:       prev,
			to:         to,
			style:      e.style,
			arrowStart: e.arrowStart,
			arrowEnd:   e.arrowEnd,
			label:      e.label,
		})
		prev = to
		next = next2
	}
}

// internNode records a node, creating it on first sight and updating the
// label and shape of an existing node when it is redeclared. A bare reference
// with no bracket syntax leaves an existing node untouched.
func (p *parser) internNode(id string, spec shapeSpec, hasShape bool, label string) int {
	if i, found := p.index[id]; found {
		if hasShape {
			p.nodes[i].spec = spec
		}
		if label != "" {
			p.nodes[i].label = label
		}
		return i
	}
	p.index[id] = len(p.nodes)
	p.nodes = append(p.nodes, &nodeRec{
		id:    id,
		spec:  boxSpec(model.ShapeRect, model.BorderSingle),
		label: label,
	})
	if hasShape {
		p.nodes[len(p.nodes)-1].spec = spec
	}
	return len(p.nodes) - 1
}

// parseNode parses an optional node declaration at position i. An empty id
// means no node was found.
func parseNode(s string, i int) (id string, next int, spec shapeSpec, hasShape bool, label string) {
	j := i
	for j < len(s) {
		r, size := utf8.DecodeRuneInString(s[j:])
		if !isIDRune(r) {
			break
		}
		j += size
	}
	if j == i {
		return "", i, shapeSpec{}, false, ""
	}
	id = s[i:j]
	next = j
	// "id:::className" carries styling we do not model.
	if strings.HasPrefix(s[next:], ":::") {
		k := next + len(":::")
		for k < len(s) {
			r, size := utf8.DecodeRuneInString(s[k:])
			if !isIDRune(r) {
				break
			}
			k += size
		}
		next = k
	}
	rest := s[next:]
	for _, form := range nodeForms {
		if !strings.HasPrefix(rest, form.open) {
			continue
		}
		content, end, ok := findDelim(rest, form.open, form.close)
		if !ok {
			continue
		}
		return id, next + end, form.spec, true, cleanLabel(content)
	}
	return id, next, shapeSpec{}, false, ""
}

func isIDRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// findDelim returns the text between s's leading open delimiter and the first
// matching close delimiter, plus the index just past the close.
func findDelim(s, open, close string) (string, int, bool) {
	start := len(open)
	if start > len(s) {
		return "", 0, false
	}
	k := strings.Index(s[start:], close)
	if k < 0 {
		return "", 0, false
	}
	return s[start : start+k], start + k + len(close), true
}

var lineBreakRe = regexp.MustCompile(`(?i)<br\s*/?>`)

// mermaidEscapes are the entity codes mermaid accepts inside labels.
var mermaidEscapes = []struct{ from, to string }{
	{"#quot;", `"`},
	{"#39;", "'"},
	{"#lt;", "<"},
	{"#gt;", ">"},
	{"#amp;", "&"},
}

// cleanLabel normalises a raw label: HTML line breaks become content lines,
// mermaid entity codes are decoded and surrounding quotes are dropped.
func cleanLabel(raw string) string {
	s := strings.TrimSpace(raw)
	s = unquote(s)
	s = lineBreakRe.ReplaceAllString(s, "\n")
	for _, e := range mermaidEscapes {
		s = strings.ReplaceAll(s, e.from, e.to)
	}
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// unquote strips a matching pair of surrounding quotes or backticks.
func unquote(s string) string {
	for _, q := range []string{`"`, "`"} {
		if len(s) >= 2*len(q) && strings.HasPrefix(s, q) && strings.HasSuffix(s, q) {
			return s[len(q) : len(s)-len(q)]
		}
	}
	return s
}

// scanEdge matches an edge operator at position i and reports the edge, the
// index just past the operator, and whether an edge was found.
func (p *parser) scanEdge(s string, i int) (edgeInfo, int, bool) {
	if i >= len(s) {
		return edgeInfo{}, i, false
	}
	run, end := maximalEdgeRun(s, i)
	if run == "" {
		return edgeInfo{}, i, false
	}
	info := classifyEdge(run)

	// "A -- label --> B": an inline label splits the operator in two. The
	// second half only counts as a closer when it carries something the first
	// half lacks, otherwise "A --- B --- C" would swallow B as a label.
	if !strings.ContainsAny(run, "<>") {
		if k, run2, ok := nextEdgeRun(s, end); ok && sameFamily(run, run2) {
			if label := strings.TrimSpace(s[end:k]); label != "" &&
				(strings.ContainsAny(run2, "<>") || run2 != run) {
				info = classifyEdge(run2)
				info.label = label
				end = k + len(run2)
			}
		}
	}

	// "A -->|label| B": the label follows the operator, wrapped in pipes.
	if j := skipSpace(s, end); j < len(s) && s[j] == '|' {
		if k := strings.IndexByte(s[j+1:], '|'); k >= 0 {
			info.label = strings.TrimSpace(s[j+1 : j+1+k])
			end = j + 1 + k + 1
		}
	}
	return info, end, true
}

// maximalEdgeRun returns the maximal run of edge characters starting at i.
func maximalEdgeRun(s string, i int) (string, int) {
	j := i
	for j < len(s) && isEdgeChar(s[j]) {
		j++
	}
	return s[i:j], j
}

func isEdgeChar(b byte) bool {
	return strings.IndexByte("-=>.<", b) >= 0
}

// nextEdgeRun finds the next run of at least two edge characters (or a single
// run carrying an arrowhead) at or after i. A lone hyphen inside a label such
// as "foo-bar" is therefore not mistaken for the start of an operator.
func nextEdgeRun(s string, i int) (int, string, bool) {
	for j := i; j < len(s); j++ {
		if !isEdgeChar(s[j]) {
			continue
		}
		if run, _ := maximalEdgeRun(s, j); len(run) >= 2 || strings.ContainsAny(run, "<>") {
			return j, run, true
		}
	}
	return 0, "", false
}

func sameFamily(a, b string) bool {
	ca, cb := edgeFamily(a), edgeFamily(b)
	return ca != 0 && ca == cb
}

// edgeFamily returns the character an operator is built from.
func edgeFamily(run string) byte {
	for i := 0; i < len(run); i++ {
		if c := run[i]; c == '-' || c == '=' || c == '.' {
			return c
		}
	}
	return 0
}

// classifyEdge turns an operator run into the connector properties it denotes.
func classifyEdge(run string) edgeInfo {
	info := edgeInfo{style: model.ConnectorSolid}
	info.arrowStart = strings.HasPrefix(run, "<")
	info.arrowEnd = strings.HasSuffix(run, ">")
	if strings.Contains(strings.Trim(run, "<>"), ".") {
		info.style = model.ConnectorDashed
	}
	return info
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// layoutAndBuild creates the shapes, positions them and wires up connectors.
//
// The layout is mermaid's layered layout: nodes are ranked, every rank an edge
// spans beyond the first gets a dummy node so the edge has a lane of its own,
// each rank is ordered to reduce crossings, edge ends are spread along the sides
// of their nodes, and every edge is routed through its own row of the gap
// between two ranks. See celllayout.go.
func (p *parser) layoutAndBuild() {
	p.dedupEdges()

	shapes := make([]*model.Shape, len(p.nodes))
	for i, n := range p.nodes {
		shapes[i] = p.buildShape(n)
	}

	// The layout runs in a fixed order: rank, order and place the nodes across
	// the flow axis, spread the edge ports (so straight edges can be recognised
	// by the columns they land on), measure the rank gaps, place the nodes along
	// the flow axis, then route every edge through its track, lane or dummy
	// column.
	l := p.buildLayered(shapes)
	l.spreadPorts(shapes)
	l.sizeGaps()
	l.position(shapes)
	l.routeEdges(shapes)

	for _, s := range shapes {
		p.doc.AddShape(s)
	}
	for ei, e := range p.edges {
		from, to := shapes[e.from], shapes[e.to]
		fp, tp := l.ports[ei][0], l.ports[ei][1]
		if fp < 0 || tp < 0 {
			fp, tp = preferredPoints(from, to, p.dir)
		}
		c := model.NewConnector(from.ID, fp, to.ID, tp)
		c.Style = e.style
		c.ArrowStart = e.arrowStart
		c.ArrowEnd = e.arrowEnd
		c.Label = e.label
		if pts := l.waypoints(ei, from, to); len(pts) > 0 {
			c.Waypoints = pts
			// The layout engine already produced the final orthogonal route;
			// the renderer must draw it verbatim rather than re-route it around
			// obstacles, which fragments the computed geometry.
			c.Verbatim = true
		}
		p.doc.AddConnector(c)
	}
	p.growCanvas(l)
}

// dedupEdges drops edges that repeat one another exactly. It runs before the
// layout so a diagram that states the same link fifty times is laid out once:
// fifty copies would otherwise crowd fifty ports onto one side of a node.
func (p *parser) dedupEdges() {
	if len(p.edges) < 2 {
		return
	}
	seen := make(map[string]bool, len(p.edges))
	out := p.edges[:0]
	for _, e := range p.edges {
		key := fmt.Sprintf("%d>%d:%d:%v:%v:%s", e.from, e.to, e.style,
			e.arrowStart, e.arrowEnd, e.label)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	p.edges = out
}

// buildShape turns a parsed node into a model shape with its label.
func (p *parser) buildShape(n *nodeRec) *model.Shape {
	lines := nodeLabel(n)
	w, h := fitSize(n.spec, lines)
	s := model.NewShape(n.spec.shapeType, cellMargin, cellMargin, w, h)
	s.BorderStyle = n.spec.border
	s.Content = lines
	// The four default points come first so a diagram with one edge per side
	// needs no extra points, and so the layout engine can append its spread
	// ports after them.
	s.Connections = s.DefaultConnectionPoints()
	return s
}

// growCanvas enlarges the document to cover the diagram, including any side
// lane a back edge was given: ExpandToFit only measures shapes, and a lane
// reaches past all of them.
func (p *parser) growCanvas(l *layered) {
	maxX, maxY := 0, 0
	for i := range p.doc.Shapes {
		s := &p.doc.Shapes[i]
		if v := s.X + s.Width; v > maxX {
			maxX = v
		}
		if v := s.Y + s.Height; v > maxY {
			maxY = v
		}
	}
	p.doc.ExpandToFit()
	if l.lanes > 0 {
		vertical := p.dir == DirTopDown || p.dir == DirBottomUp
		lane := maxX + cellLaneSep*(1+l.lanes) + cellMargin
		if vertical {
			if lane > p.doc.Width {
				p.doc.Width = lane
			}
		} else if lane > p.doc.Height {
			p.doc.Height = lane
		}
	}
	if w := maxX + cellMargin; w > p.doc.Width {
		p.doc.Width = w
	}
	if h := maxY + cellMargin; h > p.doc.Height {
		p.doc.Height = h
	}
}

// fitSize returns the smallest size that holds lines without going below the
// shape's default floor.
func fitSize(sp shapeSpec, lines []string) (int, int) {
	textW := 0
	for _, line := range lines {
		if w := runewidth.StringWidth(line); w > textW {
			textW = w
		}
	}
	border := sp.border.BorderThickness() * 2
	w := max(sp.minW, textW+border+sp.padX)
	h := max(sp.minH, len(lines)+border+sp.padY)
	// Shapes whose sides slant inwards (hexagon, trapezoid) give up columns
	// on each side to keep their text clear of the outline. Widen the box
	// until the label fits the narrowed text area; the slant grows with the
	// width more slowly than the width itself, so this terminates quickly.
	for sp.shapeType == model.ShapeHexagon || sp.shapeType == model.ShapeTrapezoid {
		probe := model.NewShape(sp.shapeType, 0, 0, w, h)
		if textW <= probe.InnerWidth()-2*probe.ContentInset() {
			break
		}
		w++
	}
	return max(w, 3), max(h, 3)
}

// preferredPoints chooses which connection points an edge uses, based on where
// the two shapes ended up. Points that face away from the other shape are
// avoided, so arrows always leave and arrive on the sensible side.
func preferredPoints(from, to *model.Shape, dir Direction) (int, int) {
	if from == to {
		// A self-loop leaves and returns on adjacent sides to stay readable.
		if dir == DirLeftRight || dir == DirRightLeft {
			return 2, 1
		}
		return 1, 0
	}
	switch dir {
	case DirLeftRight, DirRightLeft:
		if from.X == to.X {
			if from.Y < to.Y {
				return 2, 0
			}
			return 0, 2
		}
		if from.X < to.X {
			return 1, 3
		}
		return 3, 1
	default:
		if from.Y == to.Y {
			if from.X < to.X {
				return 1, 3
			}
			return 3, 1
		}
		if from.Y < to.Y {
			return 2, 0
		}
		return 0, 2
	}
}
