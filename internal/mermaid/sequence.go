// Sequence diagrams (mermaid "sequenceDiagram") are laid out the way mermaid
// draws them: the participants in a row across the top, a vertical lifeline
// hanging under each one, and the messages as horizontal arrows between the
// lifelines, one row per message, each carrying its text.
//
//	tdraw has no line primitive, so a lifeline is a connector that runs from the
//
// participant's own bottom edge down to a connection point further down the
// same shape, and a message is a connector between two connection points that
// sit at the message's row on the two participants. Both are straight lines by
// construction, which is what makes the result read as a sequence diagram.
//
// The participant boxes are the only visible shapes; the message rows and the
// lifelines are connectors, and the message text rides on the connector's label
// (the renderer draws it above the line).
//
//	sequenceDiagram
//	    actor User
//	    participant App as Web App
//	    User->>App: Confirm order
//	    App-->>User: Receipt ready
//
// Supported statements: participant/actor declarations with the "as" alias,
// every message arrow mermaid defines, notes ("Note over A,B:", "Note right of
// A:") and the block keywords loop/alt/opt/par/critical/break/else, which are
// drawn as a labelled band across the diagram because tdraw has no frame
// primitive. activate/deactivate and the other styling statements are dropped.
package mermaid

import (
	"strings"

	"github.com/juan/tdraw/internal/model"
	"github.com/mattn/go-runewidth"
)

// Sequence-diagram layout spacing, in cells.
const (
	seqColGap  = 12 // minimum horizontal space between two lifelines
	seqRowGap  = 3  // rows one message occupies (its label row, its arrow, a blank)
	seqLeadGap = 2  // blank rows between the participant boxes and the first row
	seqTail    = 2  // rows of lifeline left below the last row
	seqNotePad = 2  // padding inside a note box
)

// seqParticipant is one lifeline of a sequence diagram, in declaration order.
type seqParticipant struct {
	id    string
	label string
	actor bool
}

// seqRow is one line of the diagram body: either a message arrow or a note.
type seqRow struct {
	note bool
	// note fields, set when note is true.
	noteSide int    // -1 left of, 0 over, +1 right of
	noteFrom int    // first participant of the span (note only)
	noteTo   int    // last participant of the span (note only)
	text     string // message text, or the note/block label
	// message fields, set when note is false.
	from       int
	to         int
	style      model.ConnectorStyle
	arrowStart bool
	arrowEnd   bool
}

// seqBuilder accumulates a sequence diagram while it is parsed and turns it
// into a document once the whole source has been read.
type seqBuilder struct {
	parts  []*seqParticipant
	byName map[string]int
	rows   []seqRow
	doc    *model.Document
}

// parseSequence converts mermaid sequence-diagram source into a tdraw document.
func parseSequence(src string) (*model.Document, error) {
	b := &seqBuilder{byName: make(map[string]int)}
	b.parse(src)
	if len(b.parts) == 0 {
		return nil, errNoContent(src, "participants")
	}
	b.build()
	return b.doc, nil
}

// parse reads every statement of the source. Statements the diagram type does
// not use are skipped, never fatal.
func (b *seqBuilder) parse(src string) {
	stmts := splitStatements(src)
	for i, stmt := range stmts {
		fields := strings.Fields(stmt)
		if len(fields) == 0 {
			continue
		}
		keyword := strings.ToLower(fields[0])
		if i == 0 {
			// "sequenceDiagram" and its "sequence" alias only name the diagram.
			if keyword == "sequencediagram" || keyword == "sequence" {
				continue
			}
		}
		switch keyword {
		case "participant", "actor":
			b.declare(stmt)
		case "note":
			b.addNote(stmt)
		case "loop", "alt", "opt", "par", "critical", "break", "else":
			// The block's condition is kept as a labelled band.
			if text := blockLabel(stmt); text != "" {
				b.rows = append(b.rows, b.bandRow(text))
			}
		case "end", "activate", "deactivate", "autonumber", "title",
			"acc_title", "acc_desc", "acc_descr", "link", "links",
			"properties", "details", "rect", "participants":
			// Nothing tdraw can draw.
		default:
			b.message(stmt)
		}
	}
}

// declare records a participant or actor. Both the identifier and the "as"
// label resolve to the same participant, so a message may use either.
func (b *seqBuilder) declare(stmt string) {
	rest := strings.TrimSpace(stmt[len(strings.Fields(stmt)[0]):])
	if rest == "" {
		return
	}
	id, label := rest, rest
	if k := indexWord(rest, "as"); k > 0 {
		id = strings.TrimSpace(rest[:k])
		label = cleanLabel(rest[k+len("as"):])
	}
	if id == "" {
		return
	}
	actor := strings.EqualFold(strings.Fields(stmt)[0], "actor")
	if i, found := b.byName[strings.ToLower(id)]; found {
		b.parts[i].label = label
		b.parts[i].actor = b.parts[i].actor || actor
		return
	}
	b.byName[strings.ToLower(id)] = len(b.parts)
	b.byName[strings.ToLower(label)] = len(b.parts)
	b.parts = append(b.parts, &seqParticipant{id: id, label: label, actor: actor})
}

// indexWord returns the byte offset of the standalone word w in s, or -1.
func indexWord(s, w string) int {
	low := strings.ToLower(s)
	from := 0
	for {
		k := strings.Index(low[from:], w)
		if k < 0 {
			return -1
		}
		k += from
		before := k == 0 || !isIDRune(rune(s[k-1]))
		after := k+len(w) >= len(s) || !isIDRune(rune(s[k+len(w)]))
		if before && after {
			return k
		}
		from = k + len(w)
	}
}

// message parses one "A->>B: text" statement and records it as a row.
func (b *seqBuilder) message(stmt string) {
	m, ok := scanSeqMessage(stmt)
	if !ok {
		return
	}
	b.rows = append(b.rows, seqRow{
		from:       b.resolve(m.from),
		to:         b.resolve(m.to),
		text:       m.text,
		style:      m.style,
		arrowStart: m.arrowStart,
		arrowEnd:   m.arrowEnd,
	})
}

// addNote records a "Note over A,B: text" / "Note right of A: text" row.
func (b *seqBuilder) addNote(stmt string) {
	side, ids, text, ok := parseSeqNote(stmt)
	if !ok {
		return
	}
	row := seqRow{note: true, noteSide: side, text: text}
	first, last := -1, -1
	for _, name := range ids {
		i := b.resolve(name)
		if first < 0 || i < first {
			first = i
		}
		if last < 0 || i > last {
			last = i
		}
	}
	row.noteFrom, row.noteTo = first, last
	b.rows = append(b.rows, row)
}

// bandRow records a loop/alt/opt label as a note spanning the whole diagram.
func (b *seqBuilder) bandRow(text string) seqRow {
	return seqRow{note: true, noteSide: 0, noteFrom: 0, noteTo: len(b.parts) - 1, text: text}
}

// resolve maps a participant name (identifier or label) onto its index,
// declaring a new participant when the name has not been seen before.
func (b *seqBuilder) resolve(name string) int {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0
	}
	if i, found := b.byName[strings.ToLower(name)]; found {
		return i
	}
	b.byName[strings.ToLower(name)] = len(b.parts)
	b.parts = append(b.parts, &seqParticipant{id: name, label: name})
	return len(b.parts) - 1
}

// seqArrow is one mermaid message operator and what it means.
type seqArrow struct {
	tok        string
	style      model.ConnectorStyle
	arrowStart bool
	arrowEnd   bool
}

// seqArrows lists the message operators, longest first: the scanner tries them
// in this order at each position, so a longer operator always wins over a
// shorter one that shares its prefix.
var seqArrows = []seqArrow{
	{"<<-->>", model.ConnectorDashed, true, true},
	{"<<->>", model.ConnectorSolid, true, true},
	{"-->>", model.ConnectorDashed, false, true},
	{"->>", model.ConnectorSolid, false, true},
	{"-->", model.ConnectorDashed, false, false},
	{"--)", model.ConnectorDashed, false, true},
	{"-|/", model.ConnectorSolid, false, true},
	{"-|\\", model.ConnectorSolid, false, true},
	{"-x", model.ConnectorSolid, false, false},
	{"-)", model.ConnectorSolid, false, true},
	{"->", model.ConnectorSolid, false, false},
	{"--", model.ConnectorDashed, false, false},
	{"-", model.ConnectorSolid, false, false},
}

// seqMsg is a parsed message statement.
type seqMsg struct {
	from       string
	to         string
	text       string
	style      model.ConnectorStyle
	arrowStart bool
	arrowEnd   bool
}

// scanSeqMessage splits "A->>B: text". It returns false when the statement
// holds no operator with a participant on each side, so an unparseable line is
// skipped rather than mis-read.
func scanSeqMessage(stmt string) (seqMsg, bool) {
	for i := 1; i < len(stmt); i++ {
		if c := stmt[i]; c != '-' && c != '/' && c != '\\' && c != '<' {
			continue
		}
		for _, a := range seqArrows {
			if !strings.HasPrefix(stmt[i:], a.tok) {
				continue
			}
			if m, ok := splitSeqMessage(stmt, i, len(a.tok), a); ok {
				return m, true
			}
		}
	}
	return seqMsg{}, false
}

// splitSeqMessage reads the two sides of the operator that starts at stmt[at].
func splitSeqMessage(stmt string, at, n int, a seqArrow) (seqMsg, bool) {
	head := trimActivation(strings.TrimRight(stmt[:at], " \t"))
	if head == "" || !isSeqID(head) {
		return seqMsg{}, false
	}
	rest := strings.TrimLeft(stmt[at+n:], " \t")
	// "A->>+B" activates B, and "B-->>-A" deactivates it after the fact.
	rest = strings.TrimLeft(rest, "+-")
	j := 0
	for j < len(rest) && isIDRune(rune(rest[j])) {
		j++
	}
	if j == 0 {
		return seqMsg{}, false
	}
	to := rest[:j]
	tail := strings.TrimLeft(rest[j:], "+- \t")
	text := ""
	if strings.HasPrefix(tail, ":") {
		text = strings.TrimSpace(tail[1:])
	} else if tail != "" {
		// Something other than a message follows the participant: this operator
		// is not a message arrow after all.
		return seqMsg{}, false
	}
	return seqMsg{from: head, to: to, text: text, style: a.style,
		arrowStart: a.arrowStart, arrowEnd: a.arrowEnd}, true
}

// trimActivation drops the "+" activation marker mermaid allows after an
// arrow, and a "-" that trails a participant name.
func trimActivation(s string) string {
	s = strings.TrimRight(s, "+")
	if strings.HasSuffix(s, "-") && len(s) > 1 {
		return s[:len(s)-1]
	}
	return s
}

// isSeqID reports whether s is a bare participant identifier.
func isSeqID(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !isIDRune(r) {
			return false
		}
	}
	return true
}

// parseSeqNote splits "Note over A,B: text" and its left/right variants. The
// returned side is -1 (left of), 0 (over) or 1 (right of).
func parseSeqNote(stmt string) (int, []string, string, bool) {
	rest := strings.TrimSpace(stmt[len(strings.Fields(stmt)[0]):])
	side := 0
	for _, v := range []struct {
		word string
		side int
	}{{"over", 0}, {"right of", 1}, {"left of", -1}} {
		if strings.HasPrefix(strings.ToLower(rest), v.word) {
			side = v.side
			rest = strings.TrimSpace(rest[len(v.word):])
			break
		}
	}
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return side, nil, "", false
	}
	actors := strings.Split(rest[:colon], ",")
	text := strings.TrimSpace(rest[colon+1:])
	ids := make([]string, 0, len(actors))
	for _, a := range actors {
		if a = strings.TrimSpace(a); a != "" {
			ids = append(ids, a)
		}
	}
	if len(ids) == 0 {
		return side, nil, "", false
	}
	return side, ids, text, true
}

// blockLabel returns the condition carried by a loop/alt/opt/par/critical/
// break/else statement, or "" when the statement carries none.
func blockLabel(stmt string) string {
	rest := strings.TrimSpace(stmt[len(strings.Fields(stmt)[0]):])
	if strings.HasPrefix(strings.ToLower(rest), "and ") {
		rest = strings.TrimSpace(rest[len("and "):])
	}
	return cleanLabel(rest)
}

// seqMaxGap caps how wide a column gap grows to fit a message label, so one
// long message cannot stretch the whole diagram.
const seqMaxGap = 48

// noteSpec is the box a note or a loop/alt band is drawn in.
func noteSpec() shapeSpec {
	return shapeSpec{
		shapeType: model.ShapeRect,
		border:    model.BorderRounded,
		minW:      13,
		minH:      3,
		padX:      seqNotePad,
		padY:      1,
	}
}

// participantSpec is the box drawn over a participant. An "actor" is mermaid's
// person glyph; tdraw has no such shape, so it gets a rounded border to tell
// the two kinds apart.
func participantSpec(actor bool) shapeSpec {
	if actor {
		return roundedSpec()
	}
	return boxSpec(model.ShapeRect, model.BorderSingle)
}

// seqBodyRow is one laid-out row of the diagram body: either a note box or a
// message arrow. Exactly one of the two fields is meaningful.
type seqBodyRow struct {
	shape *model.Shape // set for a note
	arrow int          // world Y of a message arrow, -1 for a note
	row   seqRow
}

// build lays the diagram out and fills the document.
func (b *seqBuilder) build() {
	b.doc = model.NewDocument()

	n := len(b.parts)
	colW := make([]int, n)
	colH := make([]int, n)
	colX := make([]int, n)
	headerH := 0
	for i, p := range b.parts {
		sp := participantSpec(p.actor)
		lines := []string{p.label}
		colW[i], colH[i] = fitSize(sp, lines)
		if colH[i] > headerH {
			headerH = colH[i]
		}
	}
	b.placeColumns(colX, colW, n)

	boxes := make([]*model.Shape, n)
	for i, p := range b.parts {
		sp := participantSpec(p.actor)
		s := model.NewShape(sp.shapeType, colX[i], marginY, colW[i], colH[i])
		s.BorderStyle = sp.border
		s.Content = []string{p.label}
		// The four default points stay available for hand-editing; the message
		// and lifeline points are appended after them.
		s.Connections = s.DefaultConnectionPoints()
		boxes[i] = s
	}

	// Give every body row its band of rows. Message rows are seqRowGap tall: a
	// row for the text, a row for the arrow, and a blank one between.
	var body []seqBodyRow
	y := marginY + headerH + seqLeadGap
	for _, r := range b.rows {
		if r.note {
			shape, h := b.noteShape(r, colX, colW, n, y)
			body = append(body, seqBodyRow{shape: shape, arrow: -1, row: r})
			y += h + 1
			continue
		}
		body = append(body, seqBodyRow{arrow: y + 1, row: r})
		y += seqRowGap
	}
	// The lifelines run to just below the last row of the body.
	lifeBottom := y + seqTail

	// A note placed left of its participant can hang off the left edge; shift
	// the whole diagram back so nothing is lost.
	minX := marginX
	for _, s := range boxes {
		if s.X < minX {
			minX = s.X
		}
	}
	for _, p := range body {
		if p.shape != nil && p.shape.X < minX {
			minX = p.shape.X
		}
	}
	if d := marginX - minX; d != 0 {
		for _, s := range boxes {
			s.X += d
		}
		for i := range colX {
			colX[i] += d
		}
		for i := range body {
			if body[i].shape != nil {
				body[i].shape.X += d
			}
		}
	}

	// Lifelines: a dashed connector running down the middle of each box. It
	// ends on a connection point of the same shape, which is what lets a
	// connector stand in for a line tdraw has no primitive for.
	for i := range boxes {
		cx := boxes[i].X + boxes[i].Width/2
		idx := addPoint(boxes[i], cx, lifeBottom, model.SideBottom)
		c := model.NewConnector(boxes[i].ID, 2, boxes[i].ID, idx)
		c.Style = model.ConnectorDashed
		// A lifeline is a plain line: NewConnector defaults to an arrowhead.
		c.ArrowStart = false
		c.ArrowEnd = false
		b.doc.AddConnector(c)
	}

	// Messages come first so the participant boxes, drawn last, sit on top of
	// the arrows they carry.
	for _, p := range body {
		if p.shape != nil {
			b.doc.AddShape(p.shape)
			continue
		}
		b.addMessage(boxes, p)
	}
	for i := range boxes {
		b.doc.AddShape(boxes[i])
	}

	b.growCanvas(lifeBottom)
}

// growCanvas enlarges the document so it covers the diagram. ExpandToFit only
// measures shapes, and a sequence diagram's lifelines and arrows reach past
// them, so the extent of the connectors has to be accounted for as well.
func (b *seqBuilder) growCanvas(bottom int) {
	maxX, maxY := 0, bottom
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

// addMessage wires one message row up as a connector between the two
// participants' lifelines, carrying its text as the connector's label.
//
// A message to a participant draws an arrow that lands on that participant's
// lifeline, which is what mermaid does. A message to itself has nowhere to go
// horizontally, so it is drawn as a short stub beside its own lifeline.
func (b *seqBuilder) addMessage(boxes []*model.Shape, p seqBodyRow) {
	r := p.row
	from, to := boxes[r.from], boxes[r.to]
	cx := func(s *model.Shape) int { return s.X + s.Width/2 }

	var c *model.Connector
	switch {
	case r.from == r.to:
		x := cx(from) + 2
		a := addPoint(from, x, p.arrow-1, model.SideBottom)
		z := addPoint(from, x, p.arrow+1, model.SideBottom)
		c = model.NewConnector(from.ID, a, from.ID, z)
	case cx(from) < cx(to):
		a := addPoint(from, cx(from), p.arrow, model.SideRight)
		z := addPoint(to, cx(to), p.arrow, model.SideLeft)
		c = model.NewConnector(from.ID, a, to.ID, z)
	default:
		a := addPoint(from, cx(from), p.arrow, model.SideLeft)
		z := addPoint(to, cx(to), p.arrow, model.SideRight)
		c = model.NewConnector(from.ID, a, to.ID, z)
	}
	c.Style = r.style
	c.ArrowStart = r.arrowStart
	c.ArrowEnd = r.arrowEnd
	c.Label = r.text
	b.doc.AddConnector(c)
}

// placeColumns spreads the participant boxes across the top, widening the gap
// between two neighbouring columns far enough for the messages between them.
func (b *seqBuilder) placeColumns(colX, colW []int, n int) {
	gap := make([]int, max(n-1, 0))
	for i := range gap {
		gap[i] = seqColGap
	}
	for _, r := range b.rows {
		if r.note {
			continue
		}
		a, z := r.from, r.to
		if a == z || a >= n || z >= n {
			continue
		}
		if a > z {
			a, z = z, a
		}
		if z-a != 1 {
			continue
		}
		if need := runewidth.StringWidth(r.text)/2 + seqNotePad; need > gap[a] {
			gap[a] = min(need, seqMaxGap)
		}
	}
	x := marginX
	for i := 0; i < n; i++ {
		colX[i] = x
		x += colW[i]
		if i < len(gap) {
			x += gap[i]
		}
	}
}

// noteShape builds and places the box a note or block band is drawn in, and
// returns it with the height it occupies.
func (b *seqBuilder) noteShape(r seqRow, colX, colW []int, n, y int) (*model.Shape, int) {
	sp := noteSpec()
	lines := strings.Split(r.text, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	w, h := fitSize(sp, lines)

	from, to := r.noteFrom, r.noteTo
	if from < 0 || from >= n {
		from = 0
	}
	if to < 0 || to >= n {
		to = n - 1
	}
	var x int
	switch r.noteSide {
	case 1: // right of the participant's box
		x = colX[from] + colW[from] + 2
	case -1: // left of the participant's box
		x = colX[from] - 2 - w
	default: // over the span between the two
		left, right := colX[from], colX[to]+colW[to]
		if right-left > w {
			w = right - left
		}
		x = left + (right-left-w)/2
	}
	s := model.NewShape(sp.shapeType, x, y, w, h)
	s.BorderStyle = sp.border
	// A note is drawn over the lifeline in mermaid, and a lifeline runs straight
	// through it here: treating the note as an obstacle would send the lifeline
	// scrunken around the outside of the diagram instead.
	s.PassThrough = true
	s.Content = lines
	return s, h
}

// addPoint appends a connection point at an absolute world position and
// returns its index.
func addPoint(s *model.Shape, x, y int, side model.Side) int {
	s.Connections = append(s.Connections, model.ConnectionPoint{
		Side:    side,
		OffsetX: x - s.X,
		OffsetY: y - s.Y,
	})
	return len(s.Connections) - 1
}
