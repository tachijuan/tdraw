package fileio

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// TestGroupSurvivesSaveLoadRoundTrip is the grouping persistence contract:
// shapes are created, grouped, moved as a group, saved to a .tdraw file and
// loaded back; the grouping must survive every step, and the loaded document
// must still move and ungroup as a group.
func TestGroupSurvivesSaveLoadRoundTrip(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 2, 2, 8, 5)
	b := model.NewShape(model.ShapeRect, 14, 2, 8, 5)
	doc.AddShape(a)
	doc.AddShape(b)

	gid := doc.GroupShapes([]string{a.ID, b.ID})
	if gid == "" {
		t.Fatal("GroupShapes returned an empty group ID")
	}
	// AddShape stores copies, so the document's own shapes must carry the ID.
	if s := doc.GetShape(a.ID); s == nil || s.GroupID != gid {
		t.Fatalf("shape a missing or not grouped: %+v (want GroupID %q)", s, gid)
	}
	if s := doc.GetShape(b.ID); s == nil || s.GroupID != gid {
		t.Fatalf("shape b missing or not grouped: %+v (want GroupID %q)", s, gid)
	}
	if members := doc.Groups[gid]; len(members) != 2 {
		t.Fatalf("group members = %v, want 2", members)
	}

	// Moving one member moves the whole group by exactly the delta.
	doc.MoveShape(doc.GetShape(a.ID).ID, 3, 1)
	if s := doc.GetShape(a.ID); s.X != 5 || s.Y != 3 {
		t.Fatalf("a at (%d,%d), want (5,3)", s.X, s.Y)
	}
	if s := doc.GetShape(b.ID); s.X != 17 || s.Y != 3 {
		t.Fatalf("b at (%d,%d), want (17,3): the group must move together", s.X, s.Y)
	}

	// Save and load.
	path := filepath.Join(t.TempDir(), "grouped.tdraw")
	if err := Save(path, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	la, lb := loaded.GetShape(a.ID), loaded.GetShape(b.ID)
	if la == nil || lb == nil {
		t.Fatalf("shapes missing after load: a=%v b=%v", la != nil, lb != nil)
	}
	if la.GroupID != gid || lb.GroupID != gid {
		t.Errorf("GroupID lost after load: a=%q b=%q, want %q", la.GroupID, lb.GroupID, gid)
	}
	if members := loaded.Groups[gid]; len(members) != 2 {
		t.Errorf("group members after load = %v, want 2", members)
	}

	// The loaded document must still move as a group ...
	loaded.MoveShape(la.ID, 1, 0)
	if s := loaded.GetShape(lb.ID); s.X != 18 {
		t.Errorf("loaded group did not move together: b.X = %d, want 18", s.X)
	}
	// ... and still ungroup as a group.
	loaded.UngroupShapes(gid)
	if s := loaded.GetShape(a.ID); s.GroupID != "" {
		t.Errorf("a GroupID = %q after ungroup, want empty", s.GroupID)
	}
	if _, ok := loaded.Groups[gid]; ok {
		t.Error("group entry survived ungroup")
	}
}

// writeTdrawWithoutGroups writes a .tdraw file whose JSON omits the "groups"
// field entirely, as a foreign or hand-trimmed file might.
func writeTdrawWithoutGroups(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "nogroups.tdraw")
	content := `{
  "version": 1,
  "document": {
    "shapes": [
      {"id": "a", "type": 0, "x": 0, "y": 0, "width": 3, "height": 3, "content": null, "textAlign": 0, "border": 1, "fillChar": 32, "connections": null, "locked": false, "hidden": false, "zIndex": 0},
      {"id": "b", "type": 0, "x": 5, "y": 0, "width": 3, "height": 3, "content": null, "textAlign": 0, "border": 1, "fillChar": 32, "connections": null, "locked": false, "hidden": false, "zIndex": 0}
    ],
    "connectors": [],
    "width": 200,
    "height": 100
  }
}`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestLoadFileWithoutGroupsField checks that a .tdraw file with no "groups"
// field loads into a document whose Groups map is usable: grouping it must
// not panic on the nil map, and the group must work immediately.
func TestLoadFileWithoutGroupsField(t *testing.T) {
	doc, err := Load(writeTdrawWithoutGroups(t))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if doc.Groups == nil {
		t.Fatal("loaded document has a nil Groups map")
	}

	gid := doc.GroupShapes([]string{"a", "b"})
	if len(doc.Groups[gid]) != 2 {
		t.Fatalf("group members = %v, want 2", doc.Groups[gid])
	}
	doc.MoveShape("a", 2, 0)
	if s := doc.GetShape("b"); s.X != 7 {
		t.Errorf("b.X = %d, want 7: the new group must move together", s.X)
	}
}

// TestLoadStaleGroupIDMovesShape checks a shape whose "group" field names a
// group the document does not know (a stale reference): moving it must move
// the shape itself rather than swallow the move.
func TestLoadStaleGroupIDMovesShape(t *testing.T) {
	doc := model.NewDocument()
	s := model.NewShape(model.ShapeRect, 4, 4, 3, 3)
	doc.AddShape(s)
	doc.GetShape(s.ID).GroupID = "group-that-does-not-exist"

	doc.MoveShape(s.ID, 2, 1)
	got := doc.GetShape(s.ID)
	if got.X != 6 || got.Y != 5 {
		t.Errorf("shape at (%d,%d), want (6,5): a stale GroupID must not freeze the shape", got.X, got.Y)
	}
}
