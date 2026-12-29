package render

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// These tests pin the connector colour rules: in plain-ASCII mode a connector
// draws in the colour of the diagram items it links — the source shape's
// FGColor when there is one, the shapes' own uncoloured default otherwise —
// while the extended mode keeps the connector's blue default and the
// source-shape colour rule that predates the ASCII mode.

// colorDoc returns a document with two 3x3 boxes at (0,0) and (7,0) joined by
// a right-to-left connector — the same geometry the straight-connector tests
// use: the route runs along row 1 from (3,1) to (7,1), the arrowhead sits on
// the line cell (6,1) and (7,1) merges into the target's border. The shapes'
// FGColors are set before AddShape, which stores a copy.
func colorDoc(t *testing.T, sourceFG, targetFG string) *model.Document {
	t.Helper()
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	a.FGColor = sourceFG
	b := model.NewShape(model.ShapeRect, 7, 0, 3, 3)
	b.FGColor = targetFG
	doc.AddShape(a)
	doc.AddShape(b)
	doc.AddConnector(model.NewConnector(a.ID, 1, b.ID, 3)) // right -> left
	doc.Width, doc.Height = 10, 3
	return doc
}

// TestConnectorTakesSourceColorInASCII checks that with both endpoints
// carrying an explicit FGColor the connector takes the SOURCE shape's colour
// in plain-ASCII mode: its line cells and its arrowhead all carry it, while
// each shape's own border keeps its colour.
func TestConnectorTakesSourceColorInASCII(t *testing.T) {
	model.SetASCIIOnly(true)
	defer model.SetASCIIOnly(false)

	doc := colorDoc(t, "196", "39")
	buf := renderDoc(t, doc)

	// The source's own border draws in its colour...
	if c, _ := buf.Get(0, 1); c.Rune != '|' || c.FGColor != "196" {
		t.Errorf("source border (0,1) = %q/%q, want |/196\n%s", c.Rune, c.FGColor, buf.ToText())
	}
	// ...the target's border keeps its colour...
	if c, _ := buf.Get(8, 0); c.FGColor != "39" {
		t.Errorf("target border (8,0) fg = %q, want 39\n%s", c.FGColor, buf.ToText())
	}
	// ...and the connector — line and arrowhead — takes the source's colour,
	// not the target's.
	for _, x := range []int{3, 4, 5} {
		c, ok := buf.Get(x, 1)
		if !ok {
			t.Fatalf("cell (%d,1) is off the buffer", x)
		}
		if c.Rune != '-' {
			t.Errorf("line cell (%d,1) = %q, want '-' in ASCII mode\n%s", x, c.Rune, buf.ToText())
		}
		if c.FGColor != "196" {
			t.Errorf("line cell (%d,1) fg = %q, want the source colour 196\n%s", x, c.FGColor, buf.ToText())
		}
	}
	c, _ := buf.Get(6, 1)
	if c.Rune != '>' {
		t.Errorf("arrowhead cell (6,1) = %q, want '>' in ASCII mode\n%s", c.Rune, buf.ToText())
	}
	if c.FGColor != "196" {
		t.Errorf("arrowhead cell (6,1) fg = %q, want the source colour 196\n%s", c.FGColor, buf.ToText())
	}
}

// TestConnectorFallsBackToShapeDefaultInASCII checks the uncoloured case: a
// shape drawn without an FGColor renders with no colour of its own (the
// terminal default), and a connector between two such shapes falls back to
// that same default — it must not carry the extended mode's blue.
func TestConnectorFallsBackToShapeDefaultInASCII(t *testing.T) {
	model.SetASCIIOnly(true)
	defer model.SetASCIIOnly(false)

	doc := colorDoc(t, "", "")
	buf := renderDoc(t, doc)

	// The shapes render uncoloured...
	border, _ := buf.Get(0, 1)
	if border.Rune != '|' {
		t.Errorf("source border (0,1) = %q, want '|'\n%s", border.Rune, buf.ToText())
	}
	if border.FGColor != "" {
		t.Errorf("source border (0,1) fg = %q, want the uncoloured default\n%s", border.FGColor, buf.ToText())
	}
	// ...and the connector matches them exactly.
	for _, x := range []int{3, 4, 5} {
		if c, _ := buf.Get(x, 1); c.FGColor != "" {
			t.Errorf("line cell (%d,1) fg = %q, want the uncoloured default matching the shapes\n%s",
				x, c.FGColor, buf.ToText())
		}
	}
	if c, _ := buf.Get(6, 1); c.FGColor != "" {
		t.Errorf("arrowhead cell (6,1) fg = %q, want the uncoloured default matching the shapes\n%s",
			c.FGColor, buf.ToText())
	}
}

// TestConnectorStaysBlueWhenASCIIOff pins the extended mode: with no shape
// colour the connector keeps its blue default, exactly as it did before the
// ASCII-mode colour match.
func TestConnectorStaysBlueWhenASCIIOff(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	doc := colorDoc(t, "", "")
	buf := renderDoc(t, doc)

	for _, x := range []int{3, 4, 5} {
		if c, _ := buf.Get(x, 1); c.FGColor != ColorConnector {
			t.Errorf("line cell (%d,1) fg = %q, want %q\n%s", x, c.FGColor, ColorConnector, buf.ToText())
		}
	}
	if c, _ := buf.Get(6, 1); c.FGColor != ColorConnector {
		t.Errorf("arrowhead cell (6,1) fg = %q, want %q\n%s", c.FGColor, ColorConnector, buf.ToText())
	}
}

// TestConnectorKeepsSourceColorWhenASCIIOff pins that the ASCII-mode change
// did not alter the extended mode's other rule: a source shape with an
// explicit FGColor still tints its connector, as it always has.
func TestConnectorKeepsSourceColorWhenASCIIOff(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	doc := colorDoc(t, "196", "")
	buf := renderDoc(t, doc)

	for _, x := range []int{3, 4, 5} {
		if c, _ := buf.Get(x, 1); c.FGColor != "196" {
			t.Errorf("line cell (%d,1) fg = %q, want 196\n%s", x, c.FGColor, buf.ToText())
		}
	}
}

// TestConnectionPointsMatchShapeColorInASCII checks the connection-point
// markers follow the same rule as the connectors drawn from them: in
// plain-ASCII mode they draw in the shape's own colour — its FGColor when it
// carries one, the shapes' uncoloured default otherwise — while the hovered
// point keeps the selection colour.
func TestConnectionPointsMatchShapeColorInASCII(t *testing.T) {
	model.SetASCIIOnly(true)
	defer model.SetASCIIOnly(false)

	colored := model.NewShape(model.ShapeRect, 0, 0, 5, 5)
	colored.FGColor = "196"
	colored.EnsureDefaultConnections()
	plain := model.NewShape(model.ShapeRect, 10, 0, 5, 5)
	plain.EnsureDefaultConnections()

	buf := NewCellBuffer(20, 7)
	r := NewRenderer()
	r.RenderConnectionPoints(buf, colored, 1)
	r.RenderConnectionPoints(buf, plain, -1)

	for i := range colored.Connections {
		x, y := colored.ConnectionPointWorldPos(i)
		c, ok := buf.Get(x, y)
		if !ok {
			t.Fatalf("point %d of the coloured shape is off the buffer", i)
		}
		want := "196"
		if i == 1 {
			want = ColorSelected // the hovered point keeps the selection colour
		}
		if c.FGColor != want {
			t.Errorf("point %d of the coloured shape: fg = %q, want %q\n%s", i, c.FGColor, want, buf.ToText())
		}
	}
	for i := range plain.Connections {
		x, y := plain.ConnectionPointWorldPos(i)
		c, ok := buf.Get(x, y)
		if !ok {
			t.Fatalf("point %d of the plain shape is off the buffer", i)
		}
		if c.FGColor != "" {
			t.Errorf("point %d of the plain shape: fg = %q, want the uncoloured default matching the shape\n%s",
				i, c.FGColor, buf.ToText())
		}
	}
}
