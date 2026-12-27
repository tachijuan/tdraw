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
	"math"
	"regexp"
	"sort"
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

// Layout spacing, in cells.
const (
	marginX  = 6
	marginY  = 3
	layerGap = 5
	nodeGap  = 8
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

// primaryExtent returns the size of s along the layout's main axis.
func (d Direction) primaryExtent(s *model.Shape) int {
	if d == DirLeftRight || d == DirRightLeft {
		return s.Width
	}
	return s.Height
}

// crossExtent returns the size of s along the layout's secondary axis.
func (d Direction) crossExtent(s *model.Shape) int {
	if d == DirLeftRight || d == DirRightLeft {
		return s.Height
	}
	return s.Width
}

// primaryNegated reports whether the main axis runs against the coordinate.
func (d Direction) primaryNegated() bool {
	return d == DirBottomUp || d == DirRightLeft
}

// layers groups node indices by depth, so every edge points from a lower
// layer to a higher one. Depth is the longest path from a root, computed with
// Kahn's algorithm; nodes caught in a cycle are placed by best effort.
func (p *parser) layers() [][]int {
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
	// Nodes in or downstream of a cycle never settle; park them just below the
	// deepest node pointing at them.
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
	maxDepth := 0
	for _, d := range depth {
		if d > maxDepth {
			maxDepth = d
		}
	}
	byLayer := make([][]int, maxDepth+1)
	// Nodes were appended in declaration order, so each layer starts in the
	// order the diagram declared them in.
	for i, d := range depth {
		byLayer[d] = append(byLayer[d], i)
	}
	untangle(byLayer, preds, succs)
	return byLayer
}

// untangle reorders the nodes inside each layer to reduce edge crossings and
// keep children near their parents, the way mermaid's dagre layout does. Each
// layer is sorted by the mean position ("barycenter") of its neighbours in
// the adjacent layer, sweeping downwards and then upwards for a few rounds.
// Nodes with no neighbour in the reference layer keep their current relative
// (declaration) order.
func untangle(byLayer [][]int, preds, succs [][]int) {
	n := 0
	for _, layer := range byLayer {
		n += len(layer)
	}
	layerOf := make([]int, n)
	pos := make([]int, n)
	for l, layer := range byLayer {
		for i, node := range layer {
			layerOf[node] = l
			pos[node] = i
		}
	}
	for round := 0; round < 4; round++ {
		// Downwards sweep: order each layer after its predecessors' row.
		for l := 1; l < len(byLayer); l++ {
			sortLayer(byLayer[l], pos, layerOf, l-1, preds)
		}
		// Upwards sweep: order each layer after its successors' row, which
		// pulls merge targets under the nodes that feed them.
		for l := len(byLayer) - 2; l >= 0; l-- {
			sortLayer(byLayer[l], pos, layerOf, l+1, succs)
		}
	}
}

// sortLayer stably sorts one layer by the barycenter of its neighbours'
// positions in reference layer ref, and refreshes pos with the new order.
func sortLayer(layer []int, pos, layerOf []int, ref int, adj [][]int) {
	type entry struct {
		key    float64
		linked bool
		node   int
		order  int
	}
	entries := make([]entry, len(layer))
	for i, node := range layer {
		e := entry{node: node, order: i}
		sum, count := 0, 0
		for _, u := range adj[node] {
			if layerOf[u] == ref {
				sum += pos[u]
				count++
			}
		}
		if count > 0 {
			e.key = float64(sum) / float64(count)
			e.linked = true
		}
		entries[i] = e
	}
	keyOf := func(e entry) float64 {
		if e.linked {
			return e.key
		}
		// Unlinked nodes keep their current slot: their key is their own
		// position, so the stable sort interleaves them with linked ones.
		return float64(e.order)
	}
	sort.SliceStable(entries, func(a, b int) bool {
		return keyOf(entries[a]) < keyOf(entries[b])
	})
	for i, e := range entries {
		layer[i] = e.node
		pos[e.node] = i
	}
}

// layoutAndBuild creates the shapes, positions them and wires up connectors.
func (p *parser) layoutAndBuild() {
	shapes := make([]*model.Shape, len(p.nodes))
	for i, n := range p.nodes {
		shapes[i] = p.buildShape(n)
	}
	p.position(shapes)

	for _, s := range shapes {
		p.doc.AddShape(s)
	}
	seen := make(map[string]bool, len(p.edges))
	for _, e := range p.edges {
		key := fmt.Sprintf("%d>%d:%d:%v:%v:%s", e.from, e.to, e.style, e.arrowStart, e.arrowEnd, e.label)
		if seen[key] {
			continue
		}
		seen[key] = true
		from, to := shapes[e.from], shapes[e.to]
		fp, tp := preferredPoints(from, to, p.dir)
		c := model.NewConnector(from.ID, fp, to.ID, tp)
		c.Style = e.style
		c.ArrowStart = e.arrowStart
		c.ArrowEnd = e.arrowEnd
		c.Label = e.label
		p.doc.AddConnector(c)
	}
	p.doc.ExpandToFit()
}

// buildShape turns a parsed node into a model shape with its label.
func (p *parser) buildShape(n *nodeRec) *model.Shape {
	lines := contentLines(n)
	w, h := fitSize(n.spec, lines)
	s := model.NewShape(n.spec.shapeType, marginX, marginY, w, h)
	s.BorderStyle = n.spec.border
	s.Content = lines
	return s
}

// contentLines returns the text a node's shape should display. A node with no
// label shows its id, as mermaid does.
func contentLines(n *nodeRec) []string {
	src := n.label
	if src == "" {
		src = n.id
	}
	lines := strings.Split(src, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return lines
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

// position assigns X/Y so that each layer sits one step further along the
// layout's main axis and nodes within a layer are spread across the other.
func (p *parser) position(shapes []*model.Shape) {
	prim := make([]int, len(shapes))
	cross := make([]int, len(shapes))
	cursor := 0
	for _, layer := range p.layers() {
		if len(layer) == 0 {
			continue
		}
		// Size the layer's band and the row of nodes it holds.
		band := 0
		rowWidth := 0
		for _, i := range layer {
			s := shapes[i]
			band = max(band, p.dir.primaryExtent(s))
			rowWidth += p.dir.crossExtent(s)
		}
		rowWidth += nodeGap * (len(layer) - 1)

		offset := -rowWidth / 2
		for _, i := range layer {
			s := shapes[i]
			centre := cursor + (band-p.dir.primaryExtent(s))/2
			if p.dir.primaryNegated() {
				centre = -(centre + p.dir.primaryExtent(s))
			}
			prim[i] = centre
			cross[i] = offset
			offset += p.dir.crossExtent(s) + nodeGap
		}
		cursor += band + layerGap
	}

	minPrim, minCross := math.MaxInt, math.MaxInt
	for i := range shapes {
		minPrim = min(minPrim, prim[i])
		minCross = min(minCross, cross[i])
	}
	vertical := p.dir == DirTopDown || p.dir == DirBottomUp
	for i, s := range shapes {
		if vertical {
			s.X = cross[i] - minCross + marginX
			s.Y = prim[i] - minPrim + marginY
		} else {
			s.X = prim[i] - minPrim + marginX
			s.Y = cross[i] - minCross + marginY
		}
	}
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
