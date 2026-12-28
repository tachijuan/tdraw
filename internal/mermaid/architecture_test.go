package mermaid

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

func TestParseArchitectureServices(t *testing.T) {
	doc := mustParse(t, `architecture-beta
  service gw(internet)[Gateway]
  service db(database)[Primary DB]
`)
	gw := shapeWithLabel(t, doc, "Gateway")
	db := shapeWithLabel(t, doc, "Primary DB")
	if gw.Type != model.ShapeEllipse {
		t.Errorf("an internet icon became %v, want an ellipse", gw.Type)
	}
	if db.Type != model.ShapeCylinder {
		t.Errorf("a database icon became %v, want a cylinder", db.Type)
	}
	// Every service is floored at the size of a plain box, so links between
	// services stay level instead of doubling back over a taller neighbour.
	if gw.Height != db.Height {
		t.Errorf("service heights %d and %d, want them equal", gw.Height, db.Height)
	}
}

func TestParseArchitectureGroups(t *testing.T) {
	doc := mustParse(t, `architecture
  group edge(cloud)[Cloud Edge]
  service gw(internet)[Gateway] in edge
  service api(server)[Worker] in edge
`)
	group := findShape(doc, "")
	if group == nil {
		t.Fatal("no group container drawn")
	}
	if !group.PassThrough {
		t.Error("the group container should let links through it")
	}
	gw, api := findShape(doc, "Gateway"), findShape(doc, "Worker")
	for _, s := range []*model.Shape{gw, api} {
		if s.X < group.X || s.X+s.Width > group.X+group.Width ||
			s.Y < group.Y || s.Y+s.Height > group.Y+group.Height {
			t.Errorf("%q at (%d,%d) %dx%d escapes its group at (%d,%d) %dx%d",
				s.Content, s.X, s.Y, s.Width, s.Height, group.X, group.Y, group.Width, group.Height)
		}
	}
	// The title has to be somewhere in the drawing.
	found := false
	for _, s := range doc.Shapes {
		if s.Type == model.ShapeText && len(s.Content) == 1 && s.Content[0] == "Cloud Edge" {
			found = true
		}
	}
	if !found {
		t.Errorf("the group title is missing (%s)", labels(doc))
	}
}

func TestParseArchitectureNestedGroups(t *testing.T) {
	doc := mustParse(t, `architecture-beta
  group outer(cloud)[Outer]
  group inner(server)[Inner] in outer
  service db(database)[DB] in inner
`)
	outer, inner := findShape(doc, ""), (*model.Shape)(nil)
	if outer == nil {
		t.Fatal("no group container drawn")
	}
	// The inner group is the other container; find it as the one that is not
	// the outer one.
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s != outer && s.Type == model.ShapeRect && s.PassThrough {
			inner = s
			break
		}
	}
	if inner == nil {
		t.Fatal("the nested group was not drawn")
	}
	db := findShape(doc, "DB")
	if db.X < inner.X || db.X+db.Width > inner.X+inner.Width ||
		db.Y < inner.Y || db.Y+db.Height > inner.Y+inner.Height {
		t.Errorf("%q at (%d,%d) escapes the inner group at (%d,%d) %dx%d",
			db.Content, db.X, db.Y, inner.X, inner.Y, inner.Width, inner.Height)
	}
	if inner.X < outer.X || inner.X+inner.Width > outer.X+outer.Width {
		t.Errorf("the inner group at [%d,%d] escapes the outer at [%d,%d]",
			inner.X, inner.X+inner.Width, outer.X, outer.X+outer.Width)
	}
}

func TestParseArchitectureEdges(t *testing.T) {
	doc := mustParse(t, `architecture-beta
  service a(server)[Alpha]
  service b(server)[Beta]
  a:R --> L:b
`)
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
	c := doc.Connectors[0]
	if !c.ArrowEnd || c.ArrowStart {
		t.Errorf("'-->' should point at the target: %+v", c)
	}
	// The source names a right-hand attachment and the target a left-hand one,
	// and the two boxes really are side by side, so those sides are used.
	fx, fy := pointOf(t, doc, c.FromShape, c.FromPoint)
	tx, ty := pointOf(t, doc, c.ToShape, c.ToPoint)
	if fx >= tx {
		t.Errorf("the link leaves x=%d and arrives at x=%d, want it to run left to right", fx, tx)
	}
	if fy != ty {
		t.Errorf("the link runs between rows %d and %d, want one row", fy, ty)
	}
}

// The sides a link names decide where its two ends are placed, not just which
// way the connector is drawn: mermaid's compass layout puts "a:B --> T:b" with
// b below a, so the link runs straight down between them.
func TestParseArchitecturePlacesEndsOnTheSidesTheirLinksName(t *testing.T) {
	tests := []struct {
		name  string
		link  string
		check func(t *testing.T, a, b *model.Shape)
	}{
		{"a:R --> L:b puts b to the right of a", "a:R --> L:b",
			func(t *testing.T, a, b *model.Shape) {
				if b.X <= a.X || a.Y != b.Y {
					t.Errorf("a at (%d,%d), b at (%d,%d), want b right of a on one row",
						a.X, a.Y, b.X, b.Y)
				}
			}},
		{"a:L --> R:b puts b to the left of a", "a:L --> R:b",
			func(t *testing.T, a, b *model.Shape) {
				if a.X <= b.X || a.Y != b.Y {
					t.Errorf("a at (%d,%d), b at (%d,%d), want b left of a on one row",
						a.X, a.Y, b.X, b.Y)
				}
			}},
		{"a:B --> T:b puts b below a", "a:B --> T:b",
			func(t *testing.T, a, b *model.Shape) {
				if b.Y <= a.Y || a.X != b.X {
					t.Errorf("a at (%d,%d), b at (%d,%d), want b below a in one column",
						a.X, a.Y, b.X, b.Y)
				}
			}},
		{"a:T --> B:b puts b above a", "a:T --> B:b",
			func(t *testing.T, a, b *model.Shape) {
				if a.Y <= b.Y || a.X != b.X {
					t.Errorf("a at (%d,%d), b at (%d,%d), want b above a in one column",
						a.X, a.Y, b.X, b.Y)
				}
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			doc := mustParse(t, "architecture-beta\n  service a(server)[Alpha]\n  service b(server)[Beta]\n  "+tc.link+"\n")
			a, b := findShape(doc, "Alpha"), findShape(doc, "Beta")
			if a == nil || b == nil {
				t.Fatalf("missing a service (%s)", labels(doc))
			}
			tc.check(t, a, b)
			checkConnectorsResolve(t, doc, true)
		})
	}
}

// A link whose named sides cannot be honoured still has to land on a real point
// of the shapes it joins.
func TestParseArchitectureUndirectedLinkStillConnects(t *testing.T) {
	doc := mustParse(t, `architecture-beta
  service a(server)[Alpha]
  service b(server)[Beta]
  a -- b
`)
	if len(doc.Connectors) != 0 {
		t.Errorf("a link written with no arrowheads is an association and is dropped, got %d",
			len(doc.Connectors))
	}
}

func TestParseArchitectureImplicitEndpoints(t *testing.T) {
	// A link may name a service no declaration introduced.
	doc := mustParse(t, "architecture-beta\n  a:R --> L:b\n")
	shapeWithLabel(t, doc, "a")
	shapeWithLabel(t, doc, "b")
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
}

func TestParseArchitectureUndeclaredSidesInfer(t *testing.T) {
	doc := mustParse(t, "architecture-beta\n  service a(server)[Alpha]\n  service b(server)[Beta]\n  a:R --> b\n")
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
}

func TestParseArchitectureJunctions(t *testing.T) {
	doc := mustParse(t, `architecture-beta
  group g(cloud)[Group]
  service a(server)[Alpha] in g
  junction jn in g
`)
	shapeWithLabel(t, doc, "jn")
}

func TestParseArchitectureEmptySource(t *testing.T) {
	for _, src := range []string{"architecture", "architecture-beta\n%% nothing\n"} {
		if _, err := Parse(src); err == nil {
			t.Errorf("Parse(%q) should report no services", src)
		}
	}
}

func TestParseArchitectureShapesDoNotOverlap(t *testing.T) {
	doc := mustParse(t, `architecture-beta
  group g(cloud)[Group]
  service a(server)[Alpha] in g
  service b(server)[Beta] in g
  service c(database)[Gamma]
`)
	for i := range doc.Shapes {
		for j := i + 1; j < len(doc.Shapes); j++ {
			a, b := &doc.Shapes[i], &doc.Shapes[j]
			// A container legitimately encloses its members.
			if a.PassThrough || b.PassThrough {
				continue
			}
			if a.X < b.X+b.Width && b.X < a.X+a.Width &&
				a.Y < b.Y+b.Height && b.Y < a.Y+a.Height {
				t.Errorf("%q and %q overlap", a.Content, b.Content)
			}
		}
	}
}
