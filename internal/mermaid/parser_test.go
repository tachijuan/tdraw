package mermaid

import (
	"strings"
	"testing"

	"github.com/mattn/go-runewidth"

	"github.com/juan/tdraw/internal/model"
)

// shapeWithLabel returns the first shape whose content is the given text.
func shapeWithLabel(t *testing.T, doc *model.Document, label string) model.Shape {
	t.Helper()
	for _, s := range doc.Shapes {
		if strings.Join(s.Content, "\n") == label {
			return s
		}
	}
	t.Fatalf("no shape labelled %q (shapes: %s)", label, labels(doc))
	return model.Shape{}
}

func labels(doc *model.Document) string {
	parts := make([]string, 0, len(doc.Shapes))
	for _, s := range doc.Shapes {
		parts = append(parts, strings.Join(s.Content, "|"))
	}
	return strings.Join(parts, ", ")
}

// findShape returns the shape whose content is the given text, or nil.
func findShape(doc *model.Document, label string) *model.Shape {
	for i := range doc.Shapes {
		if strings.Join(doc.Shapes[i].Content, "\n") == label {
			return &doc.Shapes[i]
		}
	}
	return nil
}

func mustParse(t *testing.T, src string) *model.Document {
	t.Helper()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q) failed: %v", src, err)
	}
	return doc
}

func TestParseSimpleFlowchart(t *testing.T) {
	doc := mustParse(t, "graph TD; A-->B;")

	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2 (%s)", len(doc.Shapes), labels(doc))
	}
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}

	a := shapeWithLabel(t, doc, "A")
	b := shapeWithLabel(t, doc, "B")

	if a.Type != model.ShapeRect || b.Type != model.ShapeRect {
		t.Errorf("unlabelled nodes should be rects, got %v and %v", a.Type, b.Type)
	}
	if a.Width != 15 || a.Height != 5 {
		t.Errorf("rect default size = %dx%d, want 15x5", a.Width, a.Height)
	}

	c := doc.Connectors[0]
	if c.FromShape != a.ID || c.ToShape != b.ID {
		t.Errorf("connector runs %s -> %s, want %s -> %s",
			c.FromShape, c.ToShape, a.ID, b.ID)
	}
	if !c.ArrowEnd {
		t.Error("--> should produce an arrowhead at the target")
	}
	if c.ArrowStart {
		t.Error("--> should not produce an arrowhead at the source")
	}
	if c.Style != model.ConnectorSolid {
		t.Errorf("style = %v, want solid", c.Style)
	}
}

func TestParseNodeShapes(t *testing.T) {
	doc := mustParse(t, `graph TD
  A[rect]
  B(round)
  C{decision}
  D((circle))
  E[[subroutine]]
  F>flag]
  G[(cylinder)]
  H["quoted label"]
  I([stadium])
  J{{hexagon}}
  K[/trapezoid\]
  L[\inverse trapezoid/]
`)

	tests := []struct {
		label  string
		shape  model.ShapeType
		border model.BorderStyle
	}{
		{"rect", model.ShapeRect, model.BorderSingle},
		{"round", model.ShapeRect, model.BorderRounded},
		{"decision", model.ShapeDiamond, model.BorderSingle},
		{"circle", model.ShapeCircle, model.BorderSingle},
		{"subroutine", model.ShapeSubroutine, model.BorderDouble},
		{"flag", model.ShapeRect, model.BorderSingle},
		{"cylinder", model.ShapeCylinder, model.BorderSingle},
		{"quoted label", model.ShapeRect, model.BorderSingle},
		{"stadium", model.ShapeRect, model.BorderRounded},
		{"hexagon", model.ShapeHexagon, model.BorderSingle},
		{"trapezoid", model.ShapeTrapezoid, model.BorderSingle},
		{"inverse trapezoid", model.ShapeTrapezoid, model.BorderSingle},
	}
	if len(doc.Shapes) != len(tests) {
		t.Fatalf("got %d shapes, want %d (%s)", len(doc.Shapes), len(tests), labels(doc))
	}
	for _, tc := range tests {
		s := shapeWithLabel(t, doc, tc.label)
		if s.Type != tc.shape {
			t.Errorf("%q: shape type = %v, want %v", tc.label, s.Type, tc.shape)
		}
		if s.BorderStyle != tc.border {
			t.Errorf("%q: border = %v, want %v", tc.label, s.BorderStyle, tc.border)
		}
		if s.Width < 3 || s.Height < 3 {
			t.Errorf("%q: degenerate size %dx%d", tc.label, s.Width, s.Height)
		}
	}

	// Diamonds and circles are drawn smaller than their bounding box, so they
	// get more room than a plain rect for the same label.
	d := shapeWithLabel(t, doc, "decision")
	if d.Width < minDiamondW || d.Height < minDiaH {
		t.Errorf("diamond default size = %dx%d, want at least %dx%d",
			d.Width, d.Height, minDiamondW, minDiaH)
	}
}

// A label longer than mermaid's wrap width is wrapped onto several lines rather
// than allowed to run the box off the end of the terminal, and the box grows
// tall enough to hold every line.
func TestParseShapesGrowToFitLongLabels(t *testing.T) {
	doc := mustParse(t, `graph TD
  A[short]
  B[a very much longer label than the default box width]
`)
	short := shapeWithLabel(t, doc, "short")
	if len(short.Content) != 1 {
		t.Errorf("a short label was wrapped into %d lines", len(short.Content))
	}

	long := findShape(doc, "")
	for i := range doc.Shapes {
		if strings.Join(doc.Shapes[i].Content, "\n") != strings.Join(short.Content, "\n") &&
			len(doc.Shapes[i].Content) > 1 {
			long = &doc.Shapes[i]
		}
	}
	if long == nil || len(long.Content) < 2 {
		t.Fatalf("the long label was not wrapped (%s)", labels(doc))
	}
	// Every wrapped line has to respect the wrap width ...
	for _, line := range long.Content {
		if runewidth.StringWidth(line) > cellLabelWrap {
			t.Errorf("line %q is %d cells, want at most %d",
				line, runewidth.StringWidth(line), cellLabelWrap)
		}
	}
	// ... and the box has to be big enough to hold all of them.
	if long.InnerHeight() < len(long.Content) {
		t.Errorf("long label does not fit: inner height %d < %d lines",
			long.InnerHeight(), len(long.Content))
	}
	if long.InnerWidth() < long.TextWidth() {
		t.Errorf("long label does not fit: inner %d < text %d",
			long.InnerWidth(), long.TextWidth())
	}
	if long.Height <= short.Height {
		t.Errorf("long label box (%d) should be taller than short label box (%d)",
			long.Height, short.Height)
	}
}

// Shapes whose sides slant inwards give up columns to keep their text clear
// of the outline; the parser must widen them so the label is not truncated.
func TestParseTaperedLabelsAreNotTruncated(t *testing.T) {
	doc := mustParse(t, `graph TD
  A[/API Endpoint\]
  B{{Cache Layer}}
`)
	for _, label := range []string{"API Endpoint", "Cache Layer"} {
		s := shapeWithLabel(t, doc, label)
		avail := s.InnerWidth() - 2*s.ContentInset()
		if avail < s.TextWidth() {
			t.Errorf("%q truncated: text area %d < label %d (box %dx%d)",
				label, avail, s.TextWidth(), s.Width, s.Height)
		}
	}
}

// Within a layer, nodes are ordered to reduce edge crossings: children end
// up near the parents that feed them, not in declaration order.
func TestParseLayerOrderReducesCrossings(t *testing.T) {
	doc := mustParse(t, `graph TD
  A[alpha]
  B[beta]
  C[gamma]
  D[delta]
  A --> D
  B --> C
`)
	alpha := shapeWithLabel(t, doc, "alpha")
	beta := shapeWithLabel(t, doc, "beta")
	gamma := shapeWithLabel(t, doc, "gamma")
	delta := shapeWithLabel(t, doc, "delta")

	// alpha is left of beta, so delta (fed by alpha) must sit left of gamma
	// (fed by beta); the declaration order would have put them the other way.
	if !(alpha.X < beta.X) {
		t.Errorf("top layer not ordered: alpha.X = %d, beta.X = %d", alpha.X, beta.X)
	}
	if !(delta.X < gamma.X) {
		t.Errorf("crossing not untangled: delta.X = %d, gamma.X = %d", delta.X, gamma.X)
	}
}

func TestParseEdgeLabelsPipeForm(t *testing.T) {
	doc := mustParse(t, "graph TD; A -->|yes| B;")

	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2; the label must not become a node (%s)",
			len(doc.Shapes), labels(doc))
	}
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
	if got := doc.Connectors[0].Label; got != "yes" {
		t.Errorf("label = %q, want %q", got, "yes")
	}
}

func TestParseEdgeLabelsInlineForm(t *testing.T) {
	tests := []string{
		"graph TD; A -- yes --> B;",
		"graph TD; A --yes--> B;",
		"graph TD; A -- a longer phrase --> B;",
		"graph TD; A --x-->|pipe| B;",
	}
	for _, src := range tests {
		doc := mustParse(t, src)
		if len(doc.Shapes) != 2 {
			t.Errorf("%q: got %d shapes, want 2 (%s)", src, len(doc.Shapes), labels(doc))
			continue
		}
		if len(doc.Connectors) != 1 {
			t.Errorf("%q: got %d connectors, want 1", src, len(doc.Connectors))
			continue
		}
		if doc.Connectors[0].Label == "" {
			t.Errorf("%q: label was lost", src)
		}
	}

	doc := mustParse(t, "graph TD; A -- yes --> B;")
	if got := doc.Connectors[0].Label; got != "yes" {
		t.Errorf("label = %q, want %q", got, "yes")
	}
}

func TestParseEdgeTypes(t *testing.T) {
	tests := []struct {
		src        string
		style      model.ConnectorStyle
		arrowStart bool
		arrowEnd   bool
	}{
		{"graph TD; A-->B;", model.ConnectorSolid, false, true},
		{"graph TD; A---B;", model.ConnectorSolid, false, false},
		{"graph TD; A-.->B;", model.ConnectorDashed, false, true},
		{"graph TD; A==>B;", model.ConnectorSolid, false, true},
		{"graph TD; A==B;", model.ConnectorSolid, false, false},
		{"graph TD; A<-->B;", model.ConnectorSolid, true, true},
	}
	for _, tc := range tests {
		doc := mustParse(t, tc.src)
		if len(doc.Connectors) != 1 {
			t.Errorf("%q: got %d connectors, want 1", tc.src, len(doc.Connectors))
			continue
		}
		c := doc.Connectors[0]
		if c.Style != tc.style {
			t.Errorf("%q: style = %v, want %v", tc.src, c.Style, tc.style)
		}
		if c.ArrowStart != tc.arrowStart || c.ArrowEnd != tc.arrowEnd {
			t.Errorf("%q: arrows = (%v,%v), want (%v,%v)", tc.src,
				c.ArrowStart, c.ArrowEnd, tc.arrowStart, tc.arrowEnd)
		}
	}
}

func TestParseChainedEdges(t *testing.T) {
	doc := mustParse(t, "graph TD; A-->B-->C-->D;")

	if len(doc.Shapes) != 4 {
		t.Fatalf("got %d shapes, want 4 (%s)", len(doc.Shapes), labels(doc))
	}
	if len(doc.Connectors) != 3 {
		t.Fatalf("got %d connectors, want 3", len(doc.Connectors))
	}

	a := shapeWithLabel(t, doc, "A")
	b := shapeWithLabel(t, doc, "B")
	c := shapeWithLabel(t, doc, "C")
	d := shapeWithLabel(t, doc, "D")

	want := []struct{ from, to model.Shape }{{a, b}, {b, c}, {c, d}}
	for i, w := range want {
		got := doc.Connectors[i]
		if got.FromShape != w.from.ID || got.ToShape != w.to.ID {
			t.Errorf("connector %d runs %s->%s, want %s->%s", i,
				got.FromShape, got.ToShape, w.from.ID, w.to.ID)
		}
	}
	// A chain must step downwards one layer at a time.
	if !(a.Y < b.Y && b.Y < c.Y && c.Y < d.Y) {
		t.Errorf("chain is not laid out top-down: y = %d %d %d %d", a.Y, b.Y, c.Y, d.Y)
	}
}

func TestParseDirection(t *testing.T) {
	tests := []struct {
		src   string
		check func(t *testing.T, from, to model.Shape)
	}{
		{"graph TD; A-->B;", func(t *testing.T, from, to model.Shape) {
			if from.X != to.X || !(from.Y < to.Y) {
				t.Errorf("TD: want target below source, got (%d,%d)->(%d,%d)",
					from.X, from.Y, to.X, to.Y)
			}
		}},
		{"graph TB; A-->B;", func(t *testing.T, from, to model.Shape) {
			if from.X != to.X || !(from.Y < to.Y) {
				t.Errorf("TB: want target below source, got (%d,%d)->(%d,%d)",
					from.X, from.Y, to.X, to.Y)
			}
		}},
		{"graph BT; A-->B;", func(t *testing.T, from, to model.Shape) {
			if from.X != to.X || !(from.Y > to.Y) {
				t.Errorf("BT: want target above source, got (%d,%d)->(%d,%d)",
					from.X, from.Y, to.X, to.Y)
			}
		}},
		{"graph LR; A-->B;", func(t *testing.T, from, to model.Shape) {
			if from.Y != to.Y || !(from.X < to.X) {
				t.Errorf("LR: want target right of source, got (%d,%d)->(%d,%d)",
					from.X, from.Y, to.X, to.Y)
			}
		}},
		{"graph RL; A-->B;", func(t *testing.T, from, to model.Shape) {
			if from.Y != to.Y || !(from.X > to.X) {
				t.Errorf("RL: want target left of source, got (%d,%d)->(%d,%d)",
					from.X, from.Y, to.X, to.Y)
			}
		}},
		{"flowchart LR; A-->B;", func(t *testing.T, from, to model.Shape) {
			if from.Y != to.Y || !(from.X < to.X) {
				t.Errorf("flowchart LR: want target right of source, got (%d,%d)->(%d,%d)",
					from.X, from.Y, to.X, to.Y)
			}
		}},
	}
	for _, tc := range tests {
		doc := mustParse(t, tc.src)
		tc.check(t, shapeWithLabel(t, doc, "A"), shapeWithLabel(t, doc, "B"))
	}

	if got := DirTopDown.String(); got != "TD" {
		t.Errorf("DirTopDown.String() = %q, want TD", got)
	}
}

func TestParseLayersSiblingsAndMerge(t *testing.T) {
	doc := mustParse(t, "graph TD; A-->B; A-->C; B-->D; C-->D;")

	if len(doc.Shapes) != 4 {
		t.Fatalf("got %d shapes, want 4 (%s)", len(doc.Shapes), labels(doc))
	}
	a := shapeWithLabel(t, doc, "A")
	b := shapeWithLabel(t, doc, "B")
	c := shapeWithLabel(t, doc, "C")
	d := shapeWithLabel(t, doc, "D")

	// B and C share a layer, so they sit side by side on the same row.
	if b.Y != c.Y {
		t.Errorf("siblings should share a row: y = %d and %d", b.Y, c.Y)
	}
	if b.X == c.X {
		t.Errorf("siblings should not overlap horizontally: x = %d", b.X)
	}
	if !(a.Y < b.Y && a.Y < c.Y && b.Y < d.Y && c.Y < d.Y) {
		t.Errorf("bad layering: y = A%d B%d C%d D%d", a.Y, b.Y, c.Y, d.Y)
	}
}

func TestParseConnectorsUseFacingSides(t *testing.T) {
	doc := mustParse(t, "graph TD; A-->B;")
	c := doc.Connectors[0]
	// Top-down layout: leave the source's bottom, arrive at the target's top.
	if c.FromPoint != 2 || c.ToPoint != 0 {
		t.Errorf("connection points = %d,%d, want 2,0", c.FromPoint, c.ToPoint)
	}

	// Connection points must resolve to real positions on their shapes.
	from := doc.GetShape(c.FromShape)
	to := doc.GetShape(c.ToShape)
	if from == nil || to == nil {
		t.Fatal("connector references a missing shape")
	}
	fx, fy := from.ConnectionPointWorldPos(c.FromPoint)
	tx, ty := to.ConnectionPointWorldPos(c.ToPoint)
	if fx < from.X || fx > from.X+from.Width || fy < from.Y || fy > from.Y+from.Height {
		t.Errorf("source point (%d,%d) is off shape %s", fx, fy, from.ID)
	}
	if tx < to.X || tx > to.X+to.Width || ty < to.Y || ty > to.Y+to.Height {
		t.Errorf("target point (%d,%d) is off shape %s", tx, ty, to.ID)
	}
}

func TestParseNoOverlappingShapes(t *testing.T) {
	doc := mustParse(t, `graph TD
  A[Start] --> B{Check}
  B -->|yes| C[Done]
  B -->|no| D((Retry))
  C --> E[[Log]]
  D --> C
  A --> F[Also start]
`)
	for i := range doc.Shapes {
		for j := i + 1; j < len(doc.Shapes); j++ {
			x, y, w, h := doc.Shapes[i].Bounds()
			x2, y2, w2, h2 := doc.Shapes[j].Bounds()
			overlapX := x < x2+w2 && x2 < x+w
			overlapY := y < y2+h2 && y2 < y+h
			if overlapX && overlapY {
				t.Errorf("shapes %q and %q overlap",
					strings.Join(doc.Shapes[i].Content, "|"),
					strings.Join(doc.Shapes[j].Content, "|"))
			}
		}
	}
}

func TestParseDocumentFitsItsContent(t *testing.T) {
	doc := mustParse(t, "graph TD; A-->B-->C-->D-->E-->F-->G-->H;")
	minX, minY, maxX, maxY := doc.ContentBounds()
	if minX < 0 || minY < 0 {
		t.Errorf("content starts at (%d,%d), want non-negative", minX, minY)
	}
	if maxX > doc.Width || maxY > doc.Height {
		t.Errorf("content (%d,%d) exceeds canvas %dx%d", maxX, maxY, doc.Width, doc.Height)
	}
}

func TestParseCommentsAndBlankLines(t *testing.T) {
	doc := mustParse(t, `%%{init: {"theme": "dark"}}%%
%% a plain comment
graph TD

  A --> B   %% trailing comment

`)
	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2 (%s)", len(doc.Shapes), labels(doc))
	}
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
}

func TestParseIgnoresStylingAndSubgraphKeywords(t *testing.T) {
	doc := mustParse(t, `graph TD
  subgraph one
    A-->B
  end
  classDef foo fill:#f9f
  class A foo
  style A fill:#f9f
  linkStyle 0 stroke:#f00
  click A callback "x"
`)
	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2 (%s)", len(doc.Shapes), labels(doc))
	}
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
	// None of the directive keywords should have leaked in as a node.
	for _, kw := range []string{"subgraph", "one", "end", "classDef", "foo",
		"style", "fill:#f9f", "linkStyle", "0", "stroke:#f00", "click", "callback"} {
		if findShape(doc, kw) != nil {
			t.Errorf("keyword %q leaked in as a node", kw)
		}
	}
}

func TestParseRedeclaredNodeKeepsLastLabel(t *testing.T) {
	doc := mustParse(t, "graph TD; A[old]; A[new]; A; A-->B;")
	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2 (%s)", len(doc.Shapes), labels(doc))
	}
	// A is declared twice; the later label wins and the bare reference does
	// not erase it.
	a := shapeWithLabel(t, doc, "new")
	if findShape(doc, "old") != nil {
		t.Error("the earlier label should have been replaced")
	}
	if len(a.Content) != 1 {
		t.Errorf("content = %q, want one line", a.Content)
	}
	if len(doc.Connectors) != 1 || doc.Connectors[0].FromShape != a.ID {
		t.Errorf("got %d connectors, want one leaving A", len(doc.Connectors))
	}
}

func TestParseCyclesAndSelfLoops(t *testing.T) {
	doc := mustParse(t, "graph TD; A-->B; B-->A; A-->A;")
	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2 (%s)", len(doc.Shapes), labels(doc))
	}
	if len(doc.Connectors) != 3 {
		t.Fatalf("got %d connectors, want 3", len(doc.Connectors))
	}
	for _, c := range doc.Connectors {
		if c.FromShape == c.ToShape && (c.FromPoint == c.ToPoint) {
			t.Errorf("self-loop uses the same point %d twice", c.FromPoint)
		}
	}
}

func TestParseDuplicateEdgesCollapse(t *testing.T) {
	doc := mustParse(t, "graph TD; A-->B; A-->B; A-->B;")
	if len(doc.Connectors) != 1 {
		t.Errorf("got %d connectors for one repeated edge, want 1", len(doc.Connectors))
	}
}

func TestParseQuotedLabelsAndLineBreaks(t *testing.T) {
	doc := mustParse(t, "graph TD; A[\"line one<br/>line two\"]; B[`back ticked`];\n")

	a := shapeWithLabel(t, doc, "line one\nline two")
	if len(a.Content) != 2 {
		t.Errorf("content = %q, want two lines", a.Content)
	}
	if a.Height < 2 {
		t.Errorf("two-line label needs a taller box, got %d", a.Height)
	}
	if doc.GetShape(shapeWithLabel(t, doc, "back ticked").ID) == nil {
		t.Error("backtick-quoted label was not unwrapped")
	}
}

func TestParseSemicolonInsideQuotedLabel(t *testing.T) {
	doc := mustParse(t, `graph TD; A["first;second"] --> B;`)
	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2 (%s)", len(doc.Shapes), labels(doc))
	}
	if got := strings.Join(shapeWithLabel(t, doc, "first;second").Content, ""); got != "first;second" {
		t.Errorf("label = %q, want %q", got, "first;second")
	}
}

func TestParseMalformedInputDoesNotPanic(t *testing.T) {
	inputs := []string{
		"graph TD; ][ ; ??? ; @#$ ; A --> ; --> B ; A{{ ; A[unclosed",
		"graph TD; A-->; -->; ---; ==>",
		"graph TD; A[[ ]] ; B(( )) ; C{ } ; D(()) ; E( ; F) ; G{ ; H}",
		"graph TD; A---->B; A-----B; A-.->-.->B; A===>B; A<--->B;",
		"graph TD; A -- --> B;",
		"graph TD; A -- a > b --> C;",
		"graph TD; A --> B --> ; --> C;",
		"graph notadirection; A-->B;",
		"A-->B",
		"graph TD; A:::someClass-->B:::otherClass;",
		"graph TD; ünïcödé[æøå]-->B;",
		"graph TD; A-->B; graph LR; C-->D;",
		"graph TD; A[--x--]B;",
		"graph TD;",
		"graph TD\n\n\n",
		strings.Repeat("graph TD; ", 1) + "A-->B;" + strings.Repeat(" C-->D;", 50),
	}
	for _, src := range inputs {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("Parse(%q) panicked: %v", src, r)
				}
			}()
			doc, err := Parse(src)
			if err != nil {
				return
			}
			for _, s := range doc.Shapes {
				if s.Width < 3 || s.Height < 3 {
					t.Errorf("%q: shape %q has size %dx%d", src, s.Content, s.Width, s.Height)
				}
				// The four default points always come first; a side carrying more
				// than one edge gets extra spread ports appended after them.
				if len(s.Connections) < 4 {
					t.Errorf("%q: shape %q has %d connection points, want 4 or more",
						src, s.Content, len(s.Connections))
				}
			}
			for _, c := range doc.Connectors {
				if doc.GetShape(c.FromShape) == nil || doc.GetShape(c.ToShape) == nil {
					t.Errorf("%q: connector references a missing shape", src)
				}
			}
		}()
	}
}

func TestParseUnsupportedDiagramType(t *testing.T) {
	tests := []string{
		"classDiagram\n  Animal <|-- Dog",
		"gantt\n  title Ops",
		"pie title Pies\n  \"a\": 1",
		"stateDiagram-v2\n  [*] --> A",
	}
	for _, src := range tests {
		if _, err := Parse(src); err == nil {
			t.Errorf("Parse(%q) should report an unsupported diagram type", src)
		}
	}
}

func TestParseEmptyAndNodelessSource(t *testing.T) {
	for _, src := range []string{"", "   \n\t ", "\n\n"} {
		if _, err := Parse(src); err == nil {
			t.Errorf("Parse(%q) should fail", src)
		}
	}
	if _, err := Parse("graph TD"); err == nil {
		t.Error("Parse(\"graph TD\") should report no nodes")
	}
}

func TestParseSingleNodeIsFine(t *testing.T) {
	doc := mustParse(t, "graph TD; A[only];")
	if len(doc.Shapes) != 1 || len(doc.Connectors) != 0 {
		t.Fatalf("got %d shapes and %d connectors, want 1 and 0",
			len(doc.Shapes), len(doc.Connectors))
	}
}

func TestParseRealisticFlowchart(t *testing.T) {
	doc := mustParse(t, `flowchart TD
  %% intake pipeline
  Start([Receive order]) --> Validate{Order valid?}
  Validate -->|no| Reject[Reject order]
  Validate -->|yes| Charge[[Charge card]]
  Charge --> Store[(Orders DB)]
  Charge -.-> Notify((Send email))
  Store ==> Done((Shipped))
  Reject --> Log[audit log]
`)
	if len(doc.Shapes) != 8 {
		t.Fatalf("got %d shapes, want 8 (%s)", len(doc.Shapes), labels(doc))
	}
	if len(doc.Connectors) != 7 {
		t.Fatalf("got %d connectors, want 7", len(doc.Connectors))
	}
	labelsWanted := []string{
		"Receive order", "Order valid?", "Reject order", "Charge card",
		"Orders DB", "Send email", "Shipped", "audit log",
	}
	for _, l := range labelsWanted {
		shapeWithLabel(t, doc, l)
	}

	var labelled int
	for _, c := range doc.Connectors {
		if c.Label != "" {
			labelled++
		}
	}
	if labelled != 2 {
		t.Errorf("got %d labelled connectors, want 2", labelled)
	}

	// "Ship==>Done" is a thick arrow: tdraw renders it solid but arrowed.
	ship := shapeWithLabel(t, doc, "Shipped")
	for _, c := range doc.Connectors {
		if c.ToShape == ship.ID && !c.ArrowEnd {
			t.Error("==> should produce an arrowhead")
		}
	}

	// Validate must sit below Start and above both of its branches.
	start := shapeWithLabel(t, doc, "Receive order")
	validate := shapeWithLabel(t, doc, "Order valid?")
	reject := shapeWithLabel(t, doc, "Reject order")
	if !(start.Y < validate.Y && validate.Y < reject.Y) {
		t.Errorf("bad layering: start=%d validate=%d reject=%d",
			start.Y, validate.Y, reject.Y)
	}
}
