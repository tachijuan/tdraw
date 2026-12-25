package tools

import (
	"strings"
	"testing"
)

// TestDrawCharsCycleIsOrderedAndNamed checks the documented invariant of the
// character cycle: it has a name for every entry and the two default tools
// start on opposite ends of it, which is what makes "," and "." predictable.
func TestDrawCharsCycleIsOrderedAndNamed(t *testing.T) {
	if len(drawCharNames) != len(DrawChars) {
		t.Fatalf("%d names for %d characters", len(drawCharNames), len(DrawChars))
	}
	for i, r := range DrawChars {
		if drawCharNames[i] == "" {
			t.Errorf("DrawChars[%d] = %q has no name", i, r)
		}
		if drawCharIndex(r) != i {
			t.Errorf("drawCharIndex(%q) = %d, want %d", r, drawCharIndex(r), i)
		}
	}
	if DefaultFreehandChar != DrawChars[0] {
		t.Errorf("the pencil default %q is not the densest cycle entry %q",
			DefaultFreehandChar, DrawChars[0])
	}
	if NewFillTool().drawChar() != DrawChars[len(DrawChars)-1] {
		t.Errorf("the fill default %q is not the lightest cycle entry %q",
			NewFillTool().drawChar(), DrawChars[len(DrawChars)-1])
	}
	if n := DrawCharCount(); n != len(DrawChars) {
		t.Errorf("DrawCharCount() = %d, want %d", n, len(DrawChars))
	}
}

// TestNextDrawCharWalksBothDirections verifies the cycle moves one step per
// press in each direction, wraps at both ends, and is exactly invertible.
func TestNextDrawCharWalksBothDirections(t *testing.T) {
	for i, cur := range DrawChars {
		want := (i + 1) % len(DrawChars)
		if got := nextDrawChar(cur, 1); got != DrawChars[want] {
			t.Errorf("nextDrawChar(%q, +1) = %q, want %q", cur, got, DrawChars[want])
		}
		want = (i - 1 + len(DrawChars)) % len(DrawChars)
		if got := nextDrawChar(cur, -1); got != DrawChars[want] {
			t.Errorf("nextDrawChar(%q, -1) = %q, want %q", cur, got, DrawChars[want])
		}
		// One step forward then one step back is where it started.
		if back := nextDrawChar(nextDrawChar(cur, 1), -1); back != cur {
			t.Errorf("stepping %q forward then back landed on %q", cur, back)
		}
	}

	// Wrapping at both ends.
	last := DrawChars[len(DrawChars)-1]
	if got := nextDrawChar(last, 1); got != DrawChars[0] {
		t.Errorf("stepping past the lightest end gave %q, want %q", got, DrawChars[0])
	}
	if got := nextDrawChar(DrawChars[0], -1); got != last {
		t.Errorf("stepping past the densest end gave %q, want %q", got, last)
	}

	// A full turn in either direction returns to the starting character.
	for _, dir := range []int{-1, 1} {
		cur := DrawChars[3]
		for i := 0; i < len(DrawChars); i++ {
			cur = nextDrawChar(cur, dir)
		}
		if cur != DrawChars[3] {
			t.Errorf("%d steps of %+d from %q landed on %q", len(DrawChars), dir, DrawChars[3], cur)
		}
	}
}

// TestNextDrawCharEntersCycleFromOutside checks the fallback for a character
// that is not in the cycle: the press enters at the end it points at instead of
// snapping to the densest block.
func TestNextDrawCharEntersCycleFromOutside(t *testing.T) {
	if got := nextDrawChar('%', 1); got != DrawChars[0] {
		t.Errorf("forward from an outside character gave %q, want %q", got, DrawChars[0])
	}
	if got := nextDrawChar('%', -1); got != DrawChars[len(DrawChars)-1] {
		t.Errorf("backward from an outside character gave %q, want %q",
			got, DrawChars[len(DrawChars)-1])
	}
	// Once inside the cycle the normal walk applies.
	if got := nextDrawChar(nextDrawChar('%', 1), 1); got != DrawChars[1] {
		t.Errorf("the second press gave %q, want %q", got, DrawChars[1])
	}
}

// TestDrawCharStatus covers the status-bar fragment: it names the character,
// shows its place in the cycle and repeats the keys that change it.
func TestDrawCharStatus(t *testing.T) {
	got := DrawCharStatus("fill", DrawChars[1])
	for _, want := range []string{"fill", string(DrawChars[1]), drawCharNames[1], "2/9", "[,.]"} {
		if !strings.Contains(got, want) {
			t.Errorf("DrawCharStatus(%q, %q) = %q, want it to contain %q",
				"fill", DrawChars[1], got, want)
		}
	}

	// A character outside the cycle shows the glyph but claims no position.
	odd := DrawCharStatus("draw", '%')
	if !strings.Contains(odd, "%") || !strings.Contains(odd, "[,.]") {
		t.Errorf("DrawCharStatus for an unknown character = %q", odd)
	}
	if strings.Contains(odd, "/") {
		t.Errorf("DrawCharStatus for an unknown character should not show a position: %q", odd)
	}
}
