package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/tools"
)

// TestAppDrawCharCycleWorksFromSelectMode verifies that "," and "." answer
// from any tool, not just the pencil and fill: every creation tool hands back
// to select when its gesture finishes, so the keys must work there too or they
// read as disconnected. Both freehand tools step together and the status line
// names the new character.
func TestAppDrawCharCycleWorksFromSelectMode(t *testing.T) {
	m := newApp(t)
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool = %q, want select", m.tm.Active().Key())
	}

	pBefore, _, _ := m.pencil.Style()
	fBefore, _, _ := m.fill.Style()

	m = sendKey(t, m, ".")
	pAfter, _, _ := m.pencil.Style()
	fAfter, _, _ := m.fill.Style()
	if pAfter == pBefore {
		t.Error("'.' did not step the pencil's drawing character from select mode")
	}
	if fAfter == fBefore {
		t.Error("'.' did not step the fill tool's drawing character from select mode")
	}
	if !strings.Contains(m.err, string(pAfter)) || !strings.Contains(m.err, "[,.]") {
		t.Errorf("status message = %q, want it to name the selected character and the keys", m.err)
	}

	// "," walks both tools back to where they started.
	m = sendKey(t, m, ",")
	if p, _, _ := m.pencil.Style(); p != pBefore {
		t.Errorf("',' gave the pencil %q, want it back at %q", p, pBefore)
	}
	if f, _, _ := m.fill.Style(); f != fBefore {
		t.Errorf("',' gave the fill %q, want it back at %q", f, fBefore)
	}
}

// TestAppDrawCharCyclePencilToolStatus is the pencil-tool half of the same
// contract: pressing "." with the pencil active cycles its character, the
// status line shows the choice, and the next stroke is drawn with it.
func TestAppDrawCharCyclePencilToolStatus(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")

	start, _, _ := m.pencil.Style()
	m = sendKey(t, m, ".")
	now, _, _ := m.pencil.Style()
	if now == start {
		t.Fatal("'.' should change the pencil's draw character")
	}
	if !strings.Contains(m.err, string(now)) {
		t.Errorf("status message = %q, want it to name the selected character", m.err)
	}
	// The message replaces the status line, so the rendered frame carries it.
	if view := m.View(); !strings.Contains(view, "[,.]") {
		t.Errorf("the frame does not show the character choice:\n%s", view)
	}

	// The next stroke is drawn with the selected character.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 4, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 4, 3)
	if cd, ok := m.cv.GetCell(4, 2); !ok || cd.Rune != now {
		t.Errorf("cell = %+v ok=%v, want the selected character %q", cd, ok, now)
	}

	// "," walks back to where the pencil started.
	m = sendKey(t, m, ",")
	if back, _, _ := m.pencil.Style(); back != start {
		t.Errorf("',' gave %q, want %q", back, start)
	}
}

// TestAppDrawCharCycleFollowsTheDocumentedOrder checks the app-level cycle is
// the documented one: it walks tools.DrawChars and wraps at both ends.
func TestAppDrawCharCycleFollowsTheDocumentedOrder(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")
	if c, _, _ := m.pencil.Style(); c != tools.DrawChars[0] {
		t.Fatalf("the pencil starts on %q, want the densest entry %q", c, tools.DrawChars[0])
	}
	for i := 1; i < len(tools.DrawChars); i++ {
		m = sendKey(t, m, ".")
		if c, _, _ := m.pencil.Style(); c != tools.DrawChars[i] {
			t.Fatalf("'.' step %d gave %q, want %q", i, c, tools.DrawChars[i])
		}
	}
	// Wraps at the light end back to the densest.
	m = sendKey(t, m, ".")
	if c, _, _ := m.pencil.Style(); c != tools.DrawChars[0] {
		t.Errorf("'.' past the lightest entry gave %q, want the cycle to wrap to %q",
			c, tools.DrawChars[0])
	}
}
