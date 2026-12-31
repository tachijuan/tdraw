package mermaid

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// The tests here check the *shape* of a layout rather than its exact text.
//
// Mermaid's own goldens record the drawing down to the last cell, and a port of
// its geometry into tdraw's shapes will never match them cell for cell: tdraw
// draws a different border set, sizes boxes from its own minimums and routes
// around obstacles with its own router. What has to hold is the structure —
// every label inside a box, every edge connected at both ends, one connector
// per statement with the arrowheads the source asked for, and nothing drawn
// outside the canvas or on top of anything else.

// goldenCase is one mermaid conformance case copied into testdata.
type goldenCase struct {
	kind string
	name string
	src  string
}

// testdataCases returns the "kind/case" directories under testdata.
func testdataCases(t *testing.T) []goldenCase {
	t.Helper()
	var out []goldenCase
	for _, kind := range []string{"flowchart", "sequence", "architecture"} {
		dirs, err := filepath.Glob(filepath.Join("testdata", kind, "*"))
		if err != nil {
			t.Fatal(err)
		}
		for _, dir := range dirs {
			src, err := os.ReadFile(filepath.Join(dir, "input.mmd"))
			if err != nil {
				t.Errorf("%s: %v", dir, err)
				continue
			}
			out = append(out, goldenCase{kind, filepath.Base(dir), string(src)})
		}
	}
	if len(out) == 0 {
		t.Fatal("no testdata cases found")
	}
	return out
}

// TestLayoutGoldensAreStructurallySound parses every golden case and checks the
// structural invariants a mermaid layout has to satisfy.
func TestLayoutGoldensAreStructurallySound(t *testing.T) {
	for _, tc := range testdataCases(t) {
		t.Run(tc.kind+"/"+tc.name, func(t *testing.T) {
			doc, err := Parse(tc.src)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if len(doc.Shapes) == 0 {
				t.Fatal("the diagram produced no shapes")
			}
			checkCanvas(t, doc)
			checkNoOverlap(t, doc)
			// A sequence diagram hangs its message arrows off connection points
			// that sit on the lifeline below the participant's box, so only a
			// flowchart's and an architecture diagram's points have to land on
			// the shape they belong to.
			checkConnectorsResolve(t, doc, tc.kind != "sequence")
		})
	}
}

// checkCanvas reports any shape that lands outside the canvas the parser sized
// for the diagram, which would be clipped away when the file is opened.
func checkCanvas(t *testing.T, doc *model.Document) {
	t.Helper()
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.X < 0 || s.Y < 0 || s.X+s.Width > doc.Width || s.Y+s.Height > doc.Height {
			t.Errorf("%q at (%d,%d) %dx%d escapes the %dx%d canvas",
				strings.Join(s.Content, "|"), s.X, s.Y, s.Width, s.Height, doc.Width, doc.Height)
		}
	}
}

// checkNoOverlap reports any two non-container shapes drawn on top of each
// other. A container marked PassThrough legitimately encloses its members.
func checkNoOverlap(t *testing.T, doc *model.Document) {
	t.Helper()
	for i := range doc.Shapes {
		for j := i + 1; j < len(doc.Shapes); j++ {
			a, b := &doc.Shapes[i], &doc.Shapes[j]
			if a.Type == model.ShapeText || b.Type == model.ShapeText {
				continue
			}
			if a.PassThrough || b.PassThrough {
				continue
			}
			if a.X < b.X+b.Width && b.X < a.X+a.Width &&
				a.Y < b.Y+b.Height && b.Y < a.Y+a.Height {
				t.Errorf("%q and %q overlap",
					strings.Join(a.Content, "|"), strings.Join(b.Content, "|"))
			}
		}
	}
}

// checkConnectorsResolve verifies that every connector ends on a real shape at
// a connection point that lies on that shape's outline.
func checkConnectorsResolve(t *testing.T, doc *model.Document, onShape bool) {
	t.Helper()
	for i, c := range doc.Connectors {
		from, to := doc.GetShape(c.FromShape), doc.GetShape(c.ToShape)
		if from == nil || to == nil {
			t.Errorf("connector %d references a missing shape", i)
			continue
		}
		for _, end := range []struct {
			shape *model.Shape
			point int
			name  string
		}{{from, c.FromPoint, "source"}, {to, c.ToPoint, "target"}} {
			if end.point < 0 || end.point >= len(end.shape.Connections) {
				t.Errorf("connector %d %s point %d is off the end of shape %q",
					i, end.name, end.point, strings.Join(end.shape.Content, "|"))
				continue
			}
			x, y := end.shape.ConnectionPointWorldPos(end.point)
			// A point always sits in the column of the shape it belongs to and
			// never above it.
			if x < end.shape.X || x > end.shape.X+end.shape.Width || y < end.shape.Y {
				t.Errorf("connector %d %s point (%d,%d) is off shape %q",
					i, end.name, x, y, strings.Join(end.shape.Content, "|"))
				continue
			}
			if onShape {
				// A flowchart's points sit on the outline of the shape they
				// belong to, on the side they declare. Shapes whose sides slant
				// inwards carry their left and right points on the drawn
				// outline, inset row by row, so the expected column follows the
				// point's own row.
				cp := end.shape.Connections[end.point]
				_, _, w, _ := end.shape.Bounds()
				onSide := false
				switch cp.Side {
				case model.SideTop:
					onSide = y == end.shape.Y
				case model.SideBottom:
					onSide = y == end.shape.Y+end.shape.Height
				case model.SideLeft:
					onSide = x == end.shape.X+end.shape.RowLeftInset(cp.OffsetY)
				case model.SideRight:
					onSide = x == end.shape.X+w-end.shape.RowRightInset(cp.OffsetY)
				}
				if !onSide || x < end.shape.X || x > end.shape.X+end.shape.Width ||
					y < end.shape.Y || y > end.shape.Y+end.shape.Height {
					t.Errorf("connector %d %s point (%d,%d) is not on the %v side of %q",
						i, end.name, x, y, cp.Side, strings.Join(end.shape.Content, "|"))
				}
			}
		}
	}
}

// TestLayoutPreservesEveryStatement checks that each edge in the source becomes
// exactly one connector carrying the arrowheads and the label the source asked
// for, and that every node becomes a shape holding its label.
func TestLayoutPreservesEveryStatement(t *testing.T) {
	doc := mustParse(t, `flowchart TD
  Start((Request)) --> Auth{Authenticated?}
  Auth -->|No| Login[Login Page]
  Login --> Auth
  Auth -->|Yes| Router[Route Request]
  Router --> API[/API Endpoint\]
  Router --> Web[/Web Interface\]
  API --> Validate[[Validate Input]]
  Web --> Validate
  Validate --> Check{Valid?}
  Check -->|No| Error[Return 400]
  Check -->|Yes| Process[Business Logic]
  Process -.->|async| Notify[Send Notification]
  Process --> Cache{{Cache Layer}}
  Cache <--> DB[(Database)]
`)
	// Every node the source names is drawn.
	for _, label := range []string{
		"Request", "Authenticated?", "Login Page", "Route Request",
		"API Endpoint", "Web Interface", "Validate Input", "Valid?",
		"Return 400", "Business Logic", "Send Notification", "Cache Layer",
		"Database",
	} {
		if findShape(doc, label) == nil {
			t.Errorf("node %q is missing (%s)", label, labels(doc))
		}
	}
	// 13 nodes, and the edge count is the number of distinct links written.
	if len(doc.Shapes) != 13 {
		t.Errorf("got %d shapes, want 13 (%s)", len(doc.Shapes), labels(doc))
	}
	if len(doc.Connectors) != 14 {
		t.Errorf("got %d connectors, want 14", len(doc.Connectors))
	}
	// The two pipe labels survive, and no other connector is labelled.
	labelled := map[string]int{}
	for _, c := range doc.Connectors {
		labelled[c.Label]++
	}
	// "No" labels two different links (Auth->Login and Check->Error), and so
	// does "Yes"; only "async" is used once.
	if labelled["No"] != 2 || labelled["Yes"] != 2 || labelled["async"] != 1 {
		t.Errorf("edge labels lost: %v", labelled)
	}
	// "Cache <--> DB" carries an arrowhead at both ends.
	cache, db := findShape(doc, "Cache Layer"), findShape(doc, "Database")
	found := false
	for _, c := range doc.Connectors {
		if (c.FromShape == cache.ID && c.ToShape == db.ID) ||
			(c.FromShape == db.ID && c.ToShape == cache.ID) {
			found = true
			if !c.ArrowStart || !c.ArrowEnd {
				t.Errorf("<--> should carry arrowheads at both ends: %+v", c)
			}
		}
	}
	if !found {
		t.Error("the Cache<->DB link is missing")
	}
	checkConnectorsResolve(t, doc, true)
}

// TestLayoutSpreadsCrowdedPorts checks mermaid's port spreading: a side of a
// node carrying several edges gives each of them its own connection point, at
// the port pitch and ordered by the rank position of the node it leads to.
func TestLayoutSpreadsCrowdedPorts(t *testing.T) {
	doc := mustParse(t, `flowchart TB
  A -->|alpha| B
  A -->|beta| C
  A -->|gamma| D
`)
	a := shapeWithLabel(t, doc, "A")
	if len(a.Connections) <= 4 {
		t.Fatalf("a fan of three edges left A with %d connection points, want spread ports",
			len(a.Connections))
	}
	// The spread points come after the four defaults, all on the bottom side,
	// and none of them sits on a corner.
	var xs []int
	for _, cp := range a.Connections[4:] {
		if cp.Side != model.SideBottom {
			t.Errorf("a fan port landed on side %v, want bottom", cp.Side)
		}
		xs = append(xs, cp.OffsetX)
		if cp.OffsetX < cellCorner || cp.OffsetX > a.Width-1-cellCorner {
			t.Errorf("port at %d is on a corner of a %d wide box", cp.OffsetX, a.Width)
		}
	}
	for i := 1; i < len(xs); i++ {
		if gap := xs[i] - xs[i-1]; gap < cellPortPitch {
			t.Errorf("ports %d and %d are %d apart, want at least %d",
				xs[i-1], xs[i], gap, cellPortPitch)
		}
	}
	// Each of the three edges leaves through a different port.
	seen := map[int]bool{}
	for _, c := range doc.Connectors {
		if c.FromShape != a.ID {
			continue
		}
		if seen[c.FromPoint] {
			t.Errorf("two edges of the fan share source port %d", c.FromPoint)
		}
		seen[c.FromPoint] = true
	}
	if len(seen) != 3 {
		t.Errorf("the fan uses %d distinct ports, want 3", len(seen))
	}
}

// TestLayoutLongEdgesGetTheirOwnLane checks that an edge spanning more than one
// rank is routed through the rank it skips rather than straight across the
// nodes in it.
func TestLayoutLongEdgesGetTheirOwnLane(t *testing.T) {
	// D is three ranks below A, with B and C in between.
	doc := mustParse(t, `flowchart TD
  A --> D
  A --> B
  B --> C
  C --> D
`)
	a, d := shapeWithLabel(t, doc, "A"), shapeWithLabel(t, doc, "D")
	var long *model.Connector
	for i := range doc.Connectors {
		if c := &doc.Connectors[i]; (c.FromShape == a.ID && c.ToShape == d.ID) ||
			(c.FromShape == d.ID && c.ToShape == a.ID) {
			long = c
		}
	}
	if long == nil {
		t.Fatal("the A->D edge is missing")
	}
	if len(long.Waypoints) == 0 {
		t.Error("an edge spanning three ranks was routed with no waypoints")
	}
	// Every waypoint has to sit in a rank the edge is allowed to pass through,
	// never inside the shape of a node it is not attached to.
	for _, s := range doc.Shapes {
		if s.ID == a.ID || s.ID == d.ID {
			continue
		}
		for _, wp := range long.Waypoints {
			if wp.X >= s.X && wp.X < s.X+s.Width && wp.Y >= s.Y && wp.Y < s.Y+s.Height {
				t.Errorf("a waypoint at (%d,%d) lands inside %q",
					wp.X, wp.Y, strings.Join(s.Content, "|"))
			}
		}
	}
}

// TestLayoutRanksFollowDirection checks the ranking itself: in a top-down graph
// every forward edge points downwards, and in a left-to-right graph every
// forward edge points rightwards.
func TestLayoutRanksFollowDirection(t *testing.T) {
	const src = `flowchart %s
  A --> B
  B --> C
  C --> D
  C --> E
`
	for _, dir := range []Direction{DirTopDown, DirBottomUp, DirLeftRight, DirRightLeft} {
		doc := mustParse(t, strings.Replace(src, "%s", dir.String(), 1))
		nodes := map[string]*model.Shape{}
		for _, name := range []string{"A", "B", "C", "D", "E"} {
			nodes[name] = findShape(doc, name)
		}
		vertical := dir == DirTopDown || dir == DirBottomUp
		forward := func(a, b *model.Shape) bool {
			if vertical {
				if dir == DirTopDown {
					return a.Y < b.Y
				}
				return a.Y > b.Y
			}
			if dir == DirLeftRight {
				return a.X < b.X
			}
			return a.X > b.X
		}
		for _, pair := range [][2]string{{"A", "B"}, {"B", "C"}, {"C", "D"}, {"C", "E"}} {
			a, b := nodes[pair[0]], nodes[pair[1]]
			if !forward(a, b) {
				t.Errorf("%v: %s -> %s does not step forwards (%d,%d) -> (%d,%d)",
					dir, pair[0], pair[1], a.X, a.Y, b.X, b.Y)
			}
		}
		// D and E share a rank, so they sit on one row (or one column).
		d, e := nodes["D"], nodes["E"]
		if vertical && d.Y != e.Y {
			t.Errorf("%v: siblings on rows %d and %d", dir, d.Y, e.Y)
		}
		if !vertical && d.X != e.X {
			t.Errorf("%v: siblings on columns %d and %d", dir, d.X, e.X)
		}
	}
}

// TestLayoutRightToLeftFlowsBackwards checks mermaid RL in detail: the layout
// is built forwards and mirrored onto the canvas, so the ranks step leftwards,
// every edge leaves its source on the left and arrives at its target on the
// right, and the port it leaves and arrives at sits on the edge of its box that
// faces the node it is going to.
func TestLayoutRightToLeftFlowsBackwards(t *testing.T) {
	doc := mustParse(t, `flowchart RL
  Input --> Validate
  Validate --> Decision
`)
	input := shapeWithLabel(t, doc, "Input")
	validate := shapeWithLabel(t, doc, "Validate")
	decision := shapeWithLabel(t, doc, "Decision")

	// The ranks step leftwards: the source of the graph is on the right.
	if input.X <= validate.X || validate.X <= decision.X {
		t.Errorf("RL ranks do not step leftwards: Input at x=%d, Validate at x=%d, Decision at x=%d",
			input.X, validate.X, decision.X)
	}
	checkNoOverlap(t, doc)
	checkConnectorsResolve(t, doc, true)

	for _, pair := range []struct{ from, to model.Shape }{
		{input, validate}, {validate, decision},
	} {
		var edge *model.Connector
		for i := range doc.Connectors {
			if c := &doc.Connectors[i]; c.FromShape == pair.from.ID && c.ToShape == pair.to.ID {
				edge = c
			}
		}
		if edge == nil {
			t.Fatalf("the %q->%q edge is missing", pair.from.Content, pair.to.Content)
		}
		// The edge leaves on the left and arrives on the right, the two sides a
		// right-to-left flow runs through, and each end sits on the edge of its
		// box that faces the node it is linked to.
		for _, end := range []struct {
			shape model.Shape
			point int
			want  model.Side
			other model.Shape
			name  string
		}{
			{pair.from, edge.FromPoint, model.SideLeft, pair.to, "source"},
			{pair.to, edge.ToPoint, model.SideRight, pair.from, "target"},
		} {
			s, cp := end.shape, end.shape.Connections[end.point]
			if cp.Side != end.want {
				t.Errorf("%q->%q %s point is on the %v side, want the %v",
					pair.from.Content, pair.to.Content, end.name, cp.Side, end.want)
				continue
			}
			x := s.X + s.RowLeftInset(cp.OffsetY)
			if _, _, w, _ := s.Bounds(); cp.Side == model.SideRight {
				x = s.X + w - s.RowRightInset(cp.OffsetY)
			}
			if got, _ := s.ConnectionPointWorldPos(end.point); got != x {
				t.Errorf("%q->%q %s point is at x=%d, not on the %v edge x=%d of %q",
					pair.from.Content, pair.to.Content, end.name, got, cp.Side, x,
					strings.Join(s.Content, "|"))
			}
			// The other node lies on the side the point faces: left for the
			// source, right for the target.
			facing := end.other.X < s.X
			if cp.Side == model.SideRight {
				facing = end.other.X > s.X
			}
			if !facing {
				t.Errorf("%q->%q %s point faces away from the node it is linked to",
					pair.from.Content, pair.to.Content, end.name)
			}
		}
	}
}

// TestLayoutRightToLeftMirrorsLeftToRight checks the whole of the right-to-left
// layout against the same graph laid out left-to-right: an RL diagram is an LR
// one turned through half a turn, so every box lands at the mirrored coordinate
// of its LR counterpart. The check is on the boxes alone because a direction
// that mirrors the ranks but not the geometry the ranks carry — the ports an
// edge leaves and arrives at, the row a track sits on inside a rank gap — still
// draws every box in the right place.
//
// It also checks in every direction that no edge's route wanders past the two
// boxes it links: a track measured in the layout's own direction and never
// mirrored lands on the far side of the diagram, off the canvas, drawing a line
// across boxes the edge never touches.
func TestLayoutRightToLeftMirrorsLeftToRight(t *testing.T) {
	const src = `flowchart %s
  Input[/User Input\] --> Validate[[Validation Logic]]
  Validate --> Decision{Valid?}
  Decision -->|Yes| Store[(Database)]
  Decision -->|No| Transform{{Transform Data}}
  Transform --> Validate
  Store --> Output>Result Flag]
  Output --> End((Done))
`
	boxes := func(dir string) map[string][4]int {
		doc := mustParse(t, strings.Replace(src, "%s", dir, 1))
		out := make(map[string][4]int, len(doc.Shapes))
		for i := range doc.Shapes {
			s := &doc.Shapes[i]
			out[strings.Join(s.Content, "|")] = [4]int{s.X, s.Y, s.X + s.Width, s.Y + s.Height}
		}
		return out
	}
	lr, rl := boxes("LR"), boxes("RL")
	if len(lr) != len(rl) {
		t.Fatalf("RL laid out %d shapes, LR %d", len(rl), len(lr))
	}
	// Half a turn about a point maps a box onto another box of the same size:
	// one direction's far edge plus the other's near edge is the same constant
	// for every box.
	var cx, cy int
	seeded := false
	for name, a := range lr {
		b, ok := rl[name]
		if !ok {
			t.Errorf("%q is drawn in the LR layout and missing from the RL one", name)
			continue
		}
		if !seeded {
			cx, cy, seeded = a[2]+b[0], a[3]+b[1], true
		}
		if a[0]+b[2] != cx || a[2]+b[0] != cx || a[1]+b[3] != cy || a[3]+b[1] != cy {
			t.Errorf("%q: LR x=%d..%d y=%d..%d but RL x=%d..%d y=%d..%d is not the half-turn "+
				"image of it (x sums %d and %d, want %d; y sums %d and %d, want %d)",
				name, a[0], a[2], a[1], a[3], b[0], b[2], b[1], b[3],
				a[0]+b[2], a[2]+b[0], cx, a[1]+b[3], a[3]+b[1], cy)
		}
	}

	// No route wanders outside the span of the boxes it links, in any direction.
	for _, dir := range []Direction{DirTopDown, DirBottomUp, DirLeftRight, DirRightLeft} {
		doc := mustParse(t, strings.Replace(src, "%s", dir.String(), 1))
		byID := make(map[string]*model.Shape, len(doc.Shapes))
		for i := range doc.Shapes {
			byID[doc.Shapes[i].ID] = &doc.Shapes[i]
		}
		vertical := dir == DirTopDown || dir == DirBottomUp
		for i := range doc.Connectors {
			c := &doc.Connectors[i]
			from, to := byID[c.FromShape], byID[c.ToShape]
			if from == nil || to == nil {
				continue
			}
			// A track or a lane runs between the two ranks the edge spans, so it
			// may only reach a rank gap or two past the boxes at either end.
			fa, fb, ta, tb := from.X, from.X+from.Width, to.X, to.X+to.Width
			if vertical {
				fa, fb, ta, tb = from.Y, from.Y+from.Height, to.Y, to.Y+to.Height
			}
			lo, hi := min(fa, ta)-cellRankSep*2, max(fb, tb)+cellRankSep*2
			seen := map[int]bool{}
			for _, wp := range c.Waypoints {
				at := wp.X
				if vertical {
					at = wp.Y
				}
				if (at < lo || at > hi) && !seen[at] {
					seen[at] = true
					t.Errorf("%v: the %q->%q edge turns at %d, outside the %d..%d span of the "+
						"boxes it links", dir, from.Content, to.Content, at, lo, hi)
				}
			}
		}
	}
}

// TestLayoutLabelWrap checks that a label longer than mermaid's wrap width is
// broken up rather than run off the edge of the drawing.
func TestLayoutLabelWrap(t *testing.T) {
	doc := mustParse(t, "flowchart TD\n  A[a label far too long to sit on one line of a terminal diagram]\n")
	s := doc.Shapes[0]
	if len(s.Content) < 2 {
		t.Fatalf("the long label was left on %d line(s)", len(s.Content))
	}
	for _, line := range s.Content {
		if w := runewidthWidth(line); w > cellLabelWrap {
			t.Errorf("line %q is %d cells, want at most %d", line, w, cellLabelWrap)
		}
	}
}

// TestLayoutBidirectionalEdgesStaySideBySide checks that a double-headed edge
// carries no flow direction: it must not push its target a rank below its
// source, so two nodes joined only by "<-->" stay on one row and the arrow is
// drawn between them.
func TestLayoutBidirectionalEdgesStaySideBySide(t *testing.T) {
	doc := mustParse(t, `flowchart TD
  Root --> A
  Root --> B
  A <==> B
`)
	a, b := shapeWithLabel(t, doc, "A"), shapeWithLabel(t, doc, "B")
	if a.Y != b.Y {
		t.Errorf("A is on row %d and B on row %d; a bidirectional edge must not rank them apart", a.Y, b.Y)
	}
	// The link itself survives with arrowheads at both ends.
	found := false
	for _, c := range doc.Connectors {
		if (c.FromShape == a.ID && c.ToShape == b.ID) || (c.FromShape == b.ID && c.ToShape == a.ID) {
			found = true
			if !c.ArrowStart || !c.ArrowEnd {
				t.Errorf("A<==>B should carry arrowheads at both ends: %+v", c)
			}
		}
	}
	if !found {
		t.Error("the A<==>B link is missing")
	}
}

// TestLayoutLongEdgesRunDownOneColumn checks that a multi-rank edge drops
// straight down a single lane and that the lane connects its two shapes: the
// route is a stub out of the source, a run across to the lane, the run down
// the lane — every waypoint of it in the one column the dummies mark — and a
// run across into the target, whose first and last waypoints sit in the
// columns of the connection points the edge leaves and arrives at.
func TestLayoutLongEdgesRunDownOneColumn(t *testing.T) {
	doc := mustParse(t, `flowchart TD
  A --> B
  B --> C
  C --> D
  D --> E
  E --> F
  A --> F
  A --> G
  G --> F
`)
	// A->F spans every rank between; find it and check its lane.
	a, f := shapeWithLabel(t, doc, "A"), shapeWithLabel(t, doc, "F")
	var long *model.Connector
	for i := range doc.Connectors {
		if c := &doc.Connectors[i]; c.FromShape == a.ID && c.ToShape == f.ID {
			long = c
		}
	}
	if long == nil {
		t.Fatal("the A->F edge is missing")
	}
	if len(long.Waypoints) < 4 {
		t.Fatalf("an edge spanning five ranks got %d waypoints, want an orthogonal lane route",
			len(long.Waypoints))
	}
	// The lane itself: every waypoint between the two elbows sits in one column.
	laneX := long.Waypoints[1].X
	for _, wp := range long.Waypoints[1 : len(long.Waypoints)-1] {
		if wp.X != laneX {
			t.Errorf("the A->F lane zigzags: waypoint at x=%d after x=%d", wp.X, laneX)
		}
	}
	// The elbows: the first turns towards the source's connection point and
	// the last towards the target's, so the lane touches both shapes.
	fx, _ := a.ConnectionPointWorldPos(long.FromPoint)
	tx, _ := f.ConnectionPointWorldPos(long.ToPoint)
	if long.Waypoints[0].X != fx {
		t.Errorf("the A->F lane's first waypoint is at x=%d, not the source port's column %d",
			long.Waypoints[0].X, fx)
	}
	if last := long.Waypoints[len(long.Waypoints)-1]; last.X != tx {
		t.Errorf("the A->F lane's last waypoint is at x=%d, not the target port's column %d",
			last.X, tx)
	}
	// Every leg of the route is orthogonal: consecutive points share a row or
	// a column, so the renderer never has to draw a diagonal jump.
	fx2, fy := a.ConnectionPointWorldPos(long.FromPoint)
	pts := make([][2]int, 0, len(long.Waypoints)+2)
	pts = append(pts, [2]int{fx2, fy})
	for _, wp := range long.Waypoints {
		pts = append(pts, [2]int{wp.X, wp.Y})
	}
	tx2, ty := f.ConnectionPointWorldPos(long.ToPoint)
	pts = append(pts, [2]int{tx2, ty})
	for i := 1; i < len(pts); i++ {
		if pts[i][0] != pts[i-1][0] && pts[i][1] != pts[i-1][1] {
			t.Errorf("the A->F route jumps diagonally from %v to %v", pts[i-1], pts[i])
		}
	}
}

// TestLayoutBackEdgesUseTheClearSide checks which side of the diagram a back
// edge is routed around. The Login Page -> Authenticated? link ranks upwards
// with the Route Request box sitting beside its source on the busier side, so
// its lane has to run up the free left of the diagram — out of the left of its
// source, up a column clear of every box, and back into the left of its
// target — rather than crossing the box next door.
func TestLayoutBackEdgesUseTheClearSide(t *testing.T) {
	doc := mustParse(t, `flowchart TD
  Start((Request)) --> Auth{Authenticated?}
  Auth -->|No| Login[Login Page]
  Login --> Auth
  Auth -->|Yes| Router[Route Request]
`)
	login := shapeWithLabel(t, doc, "Login Page")
	auth := shapeWithLabel(t, doc, "Authenticated?")
	router := shapeWithLabel(t, doc, "Route Request")
	var back *model.Connector
	for i := range doc.Connectors {
		if c := &doc.Connectors[i]; c.FromShape == login.ID && c.ToShape == auth.ID {
			back = c
		}
	}
	if back == nil {
		t.Fatal("the Login->Auth back edge is missing")
	}
	// Both ends attach on the left of their shapes: the lane runs up the free
	// side of the diagram, not across the Route Request box on the busy one.
	if cp := login.Connections[back.FromPoint]; cp.Side != model.SideLeft {
		t.Errorf("the back edge leaves Login Page on the %v side, want the left", cp.Side)
	}
	if cp := auth.Connections[back.ToPoint]; cp.Side != model.SideLeft {
		t.Errorf("the back edge re-enters Authenticated? on the %v side, want the left", cp.Side)
	}
	if len(back.Waypoints) == 0 {
		t.Fatal("the back edge was routed with no waypoints")
	}
	// The lane itself sits in one column, clear of every box in the diagram.
	minX := maxInt
	for i := range doc.Shapes {
		if v := doc.Shapes[i].X; v < minX {
			minX = v
		}
	}
	laneX := back.Waypoints[0].X
	for _, wp := range back.Waypoints {
		if wp.X != laneX {
			t.Errorf("the back edge's lane zigzags: waypoint at x=%d after x=%d", wp.X, laneX)
		}
		if laneX >= minX {
			t.Errorf("the back edge's lane is at x=%d, not left of the diagram (leftmost box at x=%d)",
				laneX, minX)
			break
		}
	}
	// No horizontal leg of the route cuts through the Route Request box: the
	// full path is the source port, the waypoints and the target port, and
	// every leg that shares a row must miss the box's span on that row.
	fx, fy := login.ConnectionPointWorldPos(back.FromPoint)
	tx, ty := auth.ConnectionPointWorldPos(back.ToPoint)
	pts := []model.Point{{X: fx, Y: fy}}
	pts = append(pts, back.Waypoints...)
	pts = append(pts, model.Point{X: tx, Y: ty})
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		if a.Y != b.Y {
			continue
		}
		lo, hi := min(a.X, b.X), max(a.X, b.X)
		if b.Y >= router.Y && b.Y <= router.Y+router.Height-1 &&
			lo <= router.X+router.Width-1 && router.X <= hi {
			t.Errorf("a horizontal leg at y=%d from x=%d to x=%d crosses the Route Request box",
				b.Y, lo, hi)
		}
	}
}

// TestLayoutSampleFlowchartsAreSound parses every shipped example and checks
// the structural invariants of a good drawing: no two node boxes on top of
// each other and every connector attached to a point on its shapes' outlines.
func TestLayoutSampleFlowchartsAreSound(t *testing.T) {
	for _, name := range []string{
		"mermaid-advanced", "mermaid-basic-flowchart", "mermaid-complex-system",
		"mermaid-shapes", "mermaid-shapes-rl", "mermaid-simple",
	} {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("..", "..", "examples", name+".mmd"))
			if err != nil {
				t.Skipf("no example %s: %v", name, err)
			}
			doc, err := Parse(string(src))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			checkNoOverlap(t, doc)
			checkConnectorsResolve(t, doc, true)
		})
	}
}

// runewidthWidth is the display width of a line.
func runewidthWidth(s string) int {
	w := 0
	for _, r := range s {
		if r == '\t' {
			continue
		}
		w++
	}
	return w
}

// TestLayoutLongEdgeRoutesAreOrthogonal checks that in every layout direction
// a multi-rank edge's route is fully orthogonal — every leg shares a row or a
// column — and turns towards the connection points it leaves and arrives at,
// so the lane touches both shapes instead of fragmenting at each end.
func TestLayoutLongEdgeRoutesAreOrthogonal(t *testing.T) {
	const src = `flowchart %s
  A --> B
  B --> C
  C --> D
  D --> E
  A --> E
  A --> F
  F --> E
`
	for _, dir := range []Direction{DirTopDown, DirBottomUp, DirLeftRight, DirRightLeft} {
		doc := mustParse(t, strings.Replace(src, "%s", dir.String(), 1))
		a, e := shapeWithLabel(t, doc, "A"), shapeWithLabel(t, doc, "E")
		var long *model.Connector
		for i := range doc.Connectors {
			if c := &doc.Connectors[i]; c.FromShape == a.ID && c.ToShape == e.ID {
				long = c
			}
		}
		if long == nil {
			t.Fatalf("%v: the A->E edge is missing", dir)
		}
		if len(long.Waypoints) < 4 {
			t.Fatalf("%v: an edge spanning four ranks got %d waypoints, want an orthogonal lane route",
				dir, len(long.Waypoints))
		}
		fx, fy := a.ConnectionPointWorldPos(long.FromPoint)
		tx, ty := e.ConnectionPointWorldPos(long.ToPoint)
		vertical := dir == DirTopDown || dir == DirBottomUp

		// The route: the source port, the waypoints, the target port.
		type pt struct{ x, y int }
		pts := []pt{{fx, fy}}
		for _, wp := range long.Waypoints {
			pts = append(pts, pt{wp.X, wp.Y})
		}
		pts = append(pts, pt{tx, ty})
		for i := 1; i < len(pts); i++ {
			if pts[i].x != pts[i-1].x && pts[i].y != pts[i-1].y {
				t.Errorf("%v: the A->E route jumps diagonally from (%d,%d) to (%d,%d)",
					dir, pts[i-1].x, pts[i-1].y, pts[i].x, pts[i].y)
			}
		}
		// The elbows turn towards the ports: the first waypoint shares the
		// source port's cross-axis coordinate and the last the target's.
		if vertical {
			if long.Waypoints[0].X != fx {
				t.Errorf("%v: the first waypoint is at x=%d, not the source port's column %d",
					dir, long.Waypoints[0].X, fx)
			}
			if last := long.Waypoints[len(long.Waypoints)-1]; last.X != tx {
				t.Errorf("%v: the last waypoint is at x=%d, not the target port's column %d",
					dir, last.X, tx)
			}
		} else {
			if long.Waypoints[0].Y != fy {
				t.Errorf("%v: the first waypoint is at y=%d, not the source port's row %d",
					dir, long.Waypoints[0].Y, fy)
			}
			if last := long.Waypoints[len(long.Waypoints)-1]; last.Y != ty {
				t.Errorf("%v: the last waypoint is at y=%d, not the target port's row %d",
					dir, last.Y, ty)
			}
		}
		// The lane itself: every waypoint between the elbows shares one column.
		laneX := long.Waypoints[1].X
		if !vertical {
			laneX = long.Waypoints[1].Y
		}
		for _, wp := range long.Waypoints[1 : len(long.Waypoints)-1] {
			c := wp.X
			if !vertical {
				c = wp.Y
			}
			if c != laneX {
				t.Errorf("%v: the A->E lane zigzags: waypoint at %d after %d", dir, c, laneX)
			}
		}
	}
}
