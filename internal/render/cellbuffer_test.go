package render

import (
	"strings"
	"testing"
)

func TestNewCellBufferIsBlank(t *testing.T) {
	b := NewCellBuffer(3, 2)
	if b.Width != 3 || b.Height != 2 {
		t.Fatalf("got size %dx%d, want 3x2", b.Width, b.Height)
	}
	if len(b.Cells) != 6 {
		t.Fatalf("got %d cells, want 6", len(b.Cells))
	}
	for i := range b.Cells {
		if b.Cells[i] != (Cell{Rune: BlankRune}) {
			t.Fatalf("cell %d = %#v, want blank", i, b.Cells[i])
		}
	}
}

func TestNewCellBufferNegativeSize(t *testing.T) {
	b := NewCellBuffer(-4, -2)
	if b.Width != 0 || b.Height != 0 || len(b.Cells) != 0 {
		t.Fatalf("got %#v, want empty buffer", b)
	}
}

func TestCellBufferSetGet(t *testing.T) {
	b := NewCellBuffer(4, 3)
	c := Cell{Rune: 'x', FGColor: "196", BGColor: "17"}
	b.Set(2, 1, c)

	got, ok := b.Get(2, 1)
	if !ok {
		t.Fatal("Get(2,1) reported out of bounds")
	}
	if got != c {
		t.Fatalf("got %#v, want %#v", got, c)
	}
}

func TestCellBufferOutOfBounds(t *testing.T) {
	b := NewCellBuffer(2, 2)

	for _, p := range [][2]int{{-1, 0}, {0, -1}, {2, 0}, {0, 2}, {9, 9}} {
		if _, ok := b.Get(p[0], p[1]); ok {
			t.Errorf("Get(%d,%d) should be out of bounds", p[0], p[1])
		}
	}
	// Setting out of bounds must not panic and must not grow the buffer.
	b.Set(-1, -1, Cell{Rune: 'q'})
	b.Set(7, 7, Cell{Rune: 'q'})
	if len(b.Cells) != 4 {
		t.Fatalf("buffer grew to %d cells, want 4", len(b.Cells))
	}
	if !b.IsBlank(-5, -5) {
		t.Error("out-of-bounds cell should report blank")
	}
}

func TestCellBufferSetNilRuneBecomesSpace(t *testing.T) {
	b := NewCellBuffer(1, 1)
	b.Set(0, 0, Cell{Rune: 0})
	got, _ := b.Get(0, 0)
	if got.Rune != BlankRune {
		t.Fatalf("got rune %q, want space", got.Rune)
	}
}

func TestCellBufferClear(t *testing.T) {
	b := NewCellBuffer(2, 2)
	b.Set(0, 0, Cell{Rune: 'A', FGColor: "1", BGColor: "2"})
	b.Set(1, 1, Cell{Rune: 'B'})
	b.Clear()

	for i := range b.Cells {
		if b.Cells[i] != (Cell{Rune: BlankRune}) {
			t.Fatalf("cell %d = %#v after Clear", i, b.Cells[i])
		}
	}
}

func TestCellBufferIsBlank(t *testing.T) {
	b := NewCellBuffer(2, 1)
	b.Set(0, 0, Cell{Rune: BlankRune, BGColor: "4"})
	if b.IsBlank(0, 0) {
		t.Error("space with a background color should not be blank")
	}
	b.Set(1, 0, Cell{Rune: BlankRune})
	if !b.IsBlank(1, 0) {
		t.Error("plain space should be blank")
	}
}

func TestCellBufferToLines(t *testing.T) {
	b := NewCellBuffer(4, 2)
	b.At(0, 0, 'a')
	b.At(1, 0, 'b')
	b.At(2, 1, 'c')

	want := []string{"ab", "  c"}
	got := b.ToLines()
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestCellBufferToLinesTrimsTrailingSpaces(t *testing.T) {
	b := NewCellBuffer(5, 1)
	b.At(0, 0, 'x')
	if got := b.ToLines()[0]; got != "x" {
		t.Fatalf("got %q, want %q", got, "x")
	}
}

func TestCellBufferToLinesMultiByteRunes(t *testing.T) {
	b := NewCellBuffer(3, 1)
	b.At(0, 0, '┌')
	b.At(1, 0, '─')
	b.At(2, 0, '┐')
	if got := b.ToLines()[0]; got != "┌─┐" {
		t.Fatalf("got %q", got)
	}
}

func TestCellBufferToText(t *testing.T) {
	b := NewCellBuffer(2, 2)
	b.At(0, 0, 'a')
	b.At(1, 1, 'b')
	want := "a\n b\n"
	if got := b.ToText(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := NewCellBuffer(0, 0).ToText(); got != "" {
		t.Fatalf("empty buffer rendered %q, want empty", got)
	}
}

func TestCellBufferStyledOutput(t *testing.T) {
	b := NewCellBuffer(2, 1)
	b.Set(0, 0, Cell{Rune: 'x', FGColor: "196"})
	b.Set(1, 0, Cell{Rune: 'y', BGColor: "21"})

	out := b.Render()
	if !strings.Contains(out, "\x1b[38;5;196mx") {
		t.Errorf("foreground color missing from %q", out)
	}
	if !strings.Contains(out, "\x1b[48;5;21my") {
		t.Errorf("background color missing from %q", out)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Errorf("rendered output should end in a newline: %q", out)
	}
}

func TestCellBufferStyledOutputIgnoresBadColors(t *testing.T) {
	b := NewCellBuffer(1, 1)
	b.Set(0, 0, Cell{Rune: 'x', FGColor: "not-a-color"})
	if got := b.Render(); got != "x\n" {
		t.Fatalf("got %q, want %q", got, "x\n")
	}
}

func TestColorIndex(t *testing.T) {
	for _, s := range []string{"", " ", "red", "256", "-1", "abc"} {
		if _, ok := colorIndex(s); ok {
			t.Errorf("colorIndex(%q) should not resolve", s)
		}
	}
	for _, s := range []string{"0", "17", "255"} {
		if _, ok := colorIndex(s); !ok {
			t.Errorf("colorIndex(%q) should resolve", s)
		}
	}
}
