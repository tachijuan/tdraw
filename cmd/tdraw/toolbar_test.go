package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// labelCell finds the terminal cell at which a tool's label is painted in the
// tool bar, and the row that label wrapped onto. It reads the rendered bar
// rather than the layout code, so the click coordinates a test uses are the
// cells the user actually sees.
func labelCell(t *testing.T, m *appModel, label string) (row, col int) {
	t.Helper()
	lines := m.toolBarLines()
	for row, line := range lines {
		plain := stripANSI(line)
		if i := strings.Index(plain, label); i >= 0 {
			return row, i + len(label)/2
		}
	}
	t.Fatalf("label %q not in tool bar:\n%s", label, strings.Join(lines, "\n"))
	return -1, -1
}

// TestAppToolBarClickActivatesTool verifies that clicking a tool label in the
// tool bar switches to that tool, the same as pressing its shortcut key.
func TestAppToolBarClickActivatesTool(t *testing.T) {
	m := newApp(t)
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool = %q, want the select tool", m.tm.Active().Key())
	}

	// The tool bar occupies screen row 0; a click anywhere inside the
	// "r:Rectangle" label must reach the rectangle tool.
	row, col := labelCell(t, m, "r:Rectangle")
	if row != 0 {
		t.Fatalf("label is on row %d, want the first row on a wide terminal", row)
	}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, col, row)
	if m.tm.Active().Key() != "r" {
		t.Errorf("clicking the tool bar activated %q, want %q", m.tm.Active().Key(), "r")
	}

	// The press belongs to the tool bar, not the canvas: no shape may be
	// started under the click.
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, col, row)
	if len(m.doc.Shapes) != 0 {
		t.Errorf("got %d shapes, want 0", len(m.doc.Shapes))
	}

	// A second label, now that the rectangle tool is the active one.
	row, col = labelCell(t, m, "p:Pencil")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, col, row)
	if m.tm.Active().Key() != "p" {
		t.Errorf("clicking the tool bar activated %q, want %q", m.tm.Active().Key(), "p")
	}
}

// TestAppToolBarClickActiveToolIsNoOp verifies that clicking the label of the
// tool that is already active leaves it alone: re-activating a tool would
// cancel the drag it is in the middle of.
func TestAppToolBarClickActiveToolIsNoOp(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "r")

	// Start a drag so the rectangle tool holds a live preview.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 14, 9)
	if m.rect.Preview() == nil {
		t.Fatal("expected a live preview during the drag")
	}

	row, col := labelCell(t, m, "[r:Rectangle]")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, col, row)
	if m.tm.Active().Key() != "r" {
		t.Fatalf("active tool = %q, want %q", m.tm.Active().Key(), "r")
	}
	if m.rect.Preview() == nil {
		t.Error("clicking the active tool's label reset the in-progress drag")
	}
}

// TestAppToolBarClickTitleAndGapDoesNothing verifies that the "tdraw" title and
// the gaps between labels select no tool, and that such a click does not fall
// through to the canvas: a selected shape stays where it is.
func TestAppToolBarClickTitleAndGapDoesNothing(t *testing.T) {
	m := newApp(t)

	// A selected rectangle, to be dragged by a header click that must be
	// swallowed rather than passed to the select tool.
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 9, 7)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want 1", len(m.doc.Shapes))
	}
	m = sendKey(t, m, "v")
	before := *m.doc.GetShape(m.doc.Shapes[0].ID)

	title := m.toolBarLines()[0]
	plain := stripANSI(title)
	if !strings.HasPrefix(plain, " tdraw") {
		t.Fatalf("tool bar does not start with the title: %q", plain)
	}
	// The leading space, the title itself and the gap after it.
	for _, col := range []int{0, 3, plainIndex(t, plain, "tdraw") + 1, plainIndex(t, plain, "v:Select") - 1} {
		got := sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, col, 0)
		if got.tm.Active().Key() != "v" {
			t.Errorf("click at column %d activated %q, want no switch", col, got.tm.Active().Key())
		}
		got = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, col+3, 0)
		if after := got.doc.GetShape(before.ID); after.X != before.X || after.Y != before.Y {
			t.Errorf("click at column %d reached the canvas: shape moved to (%d,%d)",
				col, after.X, after.Y)
		}
	}
}

func plainIndex(t *testing.T, s, sub string) int {
	t.Helper()
	i := strings.Index(s, sub)
	if i < 0 {
		t.Fatalf("%q not in %q", sub, s)
	}
	return i
}

// TestAppToolBarClickWrappedRow verifies the click-to-tool mapping through the
// wrap: on a narrow terminal the labels span several rows and a click on the
// second row still activates the tool it names.
func TestAppToolBarClickWrappedRow(t *testing.T) {
	m := newApp(t)
	m.winW, m.winH = 40, 30
	// Render once so headerH reflects the wrapped tool bar.
	m.View()
	lines := m.toolBarLines()
	if len(lines) < 2 {
		t.Fatalf("narrow terminal: %d tool bar rows, want more than 1", len(lines))
	}
	if m.headerH != len(lines) {
		t.Fatalf("headerH = %d, want %d", m.headerH, len(lines))
	}

	// Find a tool label the wrap pushed onto a later row.
	wrappedRow, label := -1, ""
	for _, key := range []string{"e:Eraser", "f:Fill", "c:Connector", "w:Figlet"} {
		for row, line := range lines {
			if strings.Contains(stripANSI(line), key) {
				wrappedRow, label = row, key
				break
			}
		}
		if wrappedRow > 0 {
			break
		}
	}
	if wrappedRow < 1 {
		t.Fatalf("no label wrapped below the first row: %q", strings.Join(lines, "\n"))
	}

	_, col := labelCell(t, m, label)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, col, wrappedRow)
	want := strings.SplitN(label, ":", 2)[0]
	if m.tm.Active().Key() != want {
		t.Errorf("clicking row %d at column %d activated %q, want %q",
			wrappedRow, col, m.tm.Active().Key(), want)
	}
}

// TestAppToolBarWheelStillScrolls verifies that a wheel notch over the tool bar
// scrolls the canvas instead of switching tools.
func TestAppToolBarWheelStillScrolls(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "r")

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonWheelDown, 3, 0)
	if m.cv.ViewportY <= 0 {
		t.Errorf("viewport y = %d, want the wheel over the tool bar to scroll down", m.cv.ViewportY)
	}
	if m.tm.Active().Key() != "r" {
		t.Errorf("wheel over the tool bar activated %q, want no switch", m.tm.Active().Key())
	}

	// Buttons other than the left one do not switch tools either.
	row, col := labelCell(t, m, "p:Pencil")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonRight, col, row)
	if m.tm.Active().Key() != "r" {
		t.Errorf("right-click on a label activated %q, want no switch", m.tm.Active().Key())
	}
}
