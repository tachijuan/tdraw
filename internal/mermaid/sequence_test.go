package mermaid

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// lifelineCount counts the connectors that run down a participant's own box,
// which is what a lifeline is in tdraw: a connector whose two ends are both on
// the same shape.
func lifelineCount(doc *model.Document) int {
	n := 0
	for _, c := range doc.Connectors {
		if c.FromShape != c.ToShape {
			continue
		}
		if c.Label == "" && !c.ArrowStart && !c.ArrowEnd {
			n++
		}
	}
	return n
}

// messageConnector returns the labelled connector carrying the given text.
func messageConnector(t *testing.T, doc *model.Document, label string) model.Connector {
	t.Helper()
	for _, c := range doc.Connectors {
		if c.Label == label {
			return c
		}
	}
	t.Fatalf("no connector labelled %q", label)
	return model.Connector{}
}

func TestParseSequenceParticipants(t *testing.T) {
	doc := mustParse(t, `sequenceDiagram
  actor User
  participant App as Web App
  participant Pay as Billing API
`)
	if len(doc.Shapes) != 3 {
		t.Fatalf("got %d shapes, want 3 (%s)", len(doc.Shapes), labels(doc))
	}
	for _, label := range []string{"User", "Web App", "Billing API"} {
		shapeWithLabel(t, doc, label)
	}
	// The "as" alias replaces the identifier: the raw ids must not show up.
	for _, id := range []string{"App", "Pay"} {
		if findShape(doc, id) != nil {
			t.Errorf("participant id %q leaked into the drawing", id)
		}
	}
	if n := lifelineCount(doc); n != 3 {
		t.Errorf("got %d lifelines, want one per participant", n)
	}
}

func TestParseSequenceMessages(t *testing.T) {
	doc := mustParse(t, `sequenceDiagram
  participant A as Alice
  participant B as Bob
  Alice->>Bob: request
  Bob-->>A: response
`)
	if len(doc.Connectors) != 4 {
		t.Fatalf("got %d connectors, want 2 messages and 2 lifelines", len(doc.Connectors))
	}
	req := messageConnector(t, doc, "request")
	if req.ArrowEnd != true || req.ArrowStart {
		t.Errorf("'->>' should be a solid arrow pointing at the receiver: %+v", req)
	}
	if req.Style != model.ConnectorSolid {
		t.Errorf("'->>' style = %v, want solid", req.Style)
	}
	res := messageConnector(t, doc, "response")
	if res.Style != model.ConnectorDashed {
		t.Errorf("'-->>' style = %v, want dashed", res.Style)
	}
	if !res.ArrowEnd || res.ArrowStart {
		t.Errorf("'-->>' should point at the receiver: %+v", res)
	}
}

func TestParseSequenceArrowStyles(t *testing.T) {
	tests := []struct {
		stmt       string
		style      model.ConnectorStyle
		arrowStart bool
		arrowEnd   bool
	}{
		{"A->B: open", model.ConnectorSolid, false, false},
		{"A-->B: dotted", model.ConnectorDashed, false, false},
		{"A->>B: solid", model.ConnectorSolid, false, true},
		{"A-->>B: dashed", model.ConnectorDashed, false, true},
		{"A<<->>B: both", model.ConnectorSolid, true, true},
		{"A-xB: cross", model.ConnectorSolid, false, false},
	}
	for _, tc := range tests {
		doc := mustParse(t, "sequenceDiagram\n  participant A\n  participant B\n  "+tc.stmt+"\n")
		label := strings.SplitN(tc.stmt, ":", 2)[1]
		label = strings.TrimSpace(label)
		c := messageConnector(t, doc, label)
		if c.Style != tc.style || c.ArrowStart != tc.arrowStart || c.ArrowEnd != tc.arrowEnd {
			t.Errorf("%q: style=%v arrows=%v/%v, want %v %v/%v",
				tc.stmt, c.Style, c.ArrowStart, c.ArrowEnd, tc.style, tc.arrowStart, tc.arrowEnd)
		}
	}
}

func TestParseSequenceImplicitParticipants(t *testing.T) {
	// Mermaid declares participants on first use; so does this parser.
	doc := mustParse(t, "sequenceDiagram\n  Alice->>Bob: hi\n")
	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2 (%s)", len(doc.Shapes), labels(doc))
	}
	shapeWithLabel(t, doc, "Alice")
	shapeWithLabel(t, doc, "Bob")
}

func TestParseSequenceMessagesRunStraight(t *testing.T) {
	// A message is a horizontal arrow between two lifelines: both endpoints must
	// share a row, or the "arrow" turns into a detour.
	doc := mustParse(t, `sequenceDiagram
  participant A as Alice
  participant B as Bob
  Alice->>Bob: hello
`)
	c := messageConnector(t, doc, "hello")
	fx, fy := pointOf(t, doc, c.FromShape, c.FromPoint)
	tx, ty := pointOf(t, doc, c.ToShape, c.ToPoint)
	if fy != ty {
		t.Errorf("message endpoints on rows %d and %d, want the same row", fy, ty)
	}
	if fx == tx {
		t.Error("message endpoints share a column")
	}
}

func TestParseSequenceNotes(t *testing.T) {
	doc := mustParse(t, `sequenceDiagram
  participant A as Alice
  participant B as Bob
  Note over Alice,Bob: a typical interaction
  Note right of Bob: rational thoughts
`)
	over := shapeWithLabel(t, doc, "a typical interaction")
	right := shapeWithLabel(t, doc, "rational thoughts")

	// "over" spans from the first participant to the second; "right of" sits
	// beside the one participant it names.
	alice, bob := findShape(doc, "Alice"), findShape(doc, "Bob")
	if over.X > alice.X || over.X+over.Width < bob.X+bob.Width {
		t.Errorf("note over Alice,Bob spans [%d,%d], want it to cover both boxes",
			over.X, over.X+over.Width)
	}
	if right.X <= bob.X+bob.Width {
		t.Errorf("note right of Bob starts at %d, want it past Bob's box ending at %d",
			right.X, bob.X+bob.Width)
	}
}

func TestParseSequenceNoteSpanCoversEveryNamedParticipant(t *testing.T) {
	// "Note over A,C" with three participants in between must span all three,
	// not collapse onto the last one named.
	doc := mustParse(t, `sequenceDiagram
  participant A
  participant B
  participant C
  Note over A,C: spanning
`)
	note := shapeWithLabel(t, doc, "spanning")
	first, last := findShape(doc, "A"), findShape(doc, "C")
	if note.X > first.X || note.X+note.Width < last.X+last.Width {
		t.Errorf("note spans [%d,%d], want it to cover [%d,%d]",
			note.X, note.X+note.Width, first.X, last.X+last.Width)
	}
}

func TestParseSequenceActivationAndBlocks(t *testing.T) {
	doc := mustParse(t, `sequenceDiagram
  participant A as Alice
  participant B as Bob
  Alice->>+B: activate me
  activate B
  B-->>-A: deactivate me
  loop Every minute
    B->>A: tick
  end
`)
	// The activation markers are not part of the participant's name, and the
	// loop's condition is kept as a labelled band.
	shapeWithLabel(t, doc, "Alice")
	shapeWithLabel(t, doc, "Bob")
	shapeWithLabel(t, doc, "Every minute")
	messageConnector(t, doc, "activate me")
	messageConnector(t, doc, "deactivate me")
	messageConnector(t, doc, "tick")
}

func TestParseSequenceLifelinesFitTheCanvas(t *testing.T) {
	// A lifeline reaches below the last shape, so the canvas has to be grown to
	// cover it or the bottom of the diagram is clipped away.
	doc := mustParse(t, `sequenceDiagram
  participant A
  Alice->>A: one
`)
	lowest := 0
	for _, s := range doc.Shapes {
		if v := s.Y + s.Height; v > lowest {
			lowest = v
		}
	}
	for _, c := range doc.Connectors {
		for _, idx := range []int{c.FromPoint, c.ToPoint} {
			if s := doc.GetShape(c.FromShape); s != nil {
				_, y := s.ConnectionPointWorldPos(idx)
				if y > lowest {
					lowest = y
				}
			}
		}
	}
	if lowest >= doc.Height {
		t.Errorf("lowest content at row %d, canvas height %d", lowest, doc.Height)
	}
}

func TestParseSequenceEmptySource(t *testing.T) {
	for _, src := range []string{"sequenceDiagram", "sequenceDiagram\n%% only a comment\n"} {
		if _, err := Parse(src); err == nil {
			t.Errorf("Parse(%q) should report no participants", src)
		}
	}
}

func TestParseSequenceAliasHeader(t *testing.T) {
	// "sequence" is mermaid's older header for the same diagram.
	doc := mustParse(t, "sequence\n  participant A\n  participant B\n  A->>B: hi\n")
	if len(doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2 (%s)", len(doc.Shapes), labels(doc))
	}
}

// pointOf returns the world coordinates of a shape's connection point.
func pointOf(t *testing.T, doc *model.Document, shapeID string, idx int) (int, int) {
	t.Helper()
	s := doc.GetShape(shapeID)
	if s == nil {
		t.Fatalf("no shape %q", shapeID)
	}
	return s.ConnectionPointWorldPos(idx)
}
