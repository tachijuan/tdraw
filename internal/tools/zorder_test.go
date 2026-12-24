package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

func TestBringToFrontAndSendToBack(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	low := addRect(doc, 0, 0, 5, 4)
	high := addRect(doc, 2, 2, 5, 4)
	low.ZIndex = 1
	high.ZIndex = 5

	st.SetSelected(low.ID)
	st.BringToFront(doc)
	if z := doc.GetShape(low.ID).ZIndex; z <= doc.GetShape(high.ID).ZIndex {
		t.Errorf("BringToFront: ZIndex = %d, want > %d", z, doc.GetShape(high.ID).ZIndex)
	}

	st.SendToBack(doc)
	if z := doc.GetShape(low.ID).ZIndex; z >= doc.GetShape(high.ID).ZIndex {
		t.Errorf("SendToBack: ZIndex = %d, want < %d", z, doc.GetShape(high.ID).ZIndex)
	}
}

func TestZOrderKeysInHandleKey(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	low := addRect(doc, 0, 0, 5, 4)
	high := addRect(doc, 2, 2, 5, 4)
	low.ZIndex = 0
	high.ZIndex = 3

	st.SetSelected(low.ID)
	st.HandleKey("]", doc)
	// "]" sets ZIndex to one above the maximum, which is high's 3.
	if z := doc.GetShape(low.ID).ZIndex; z != 4 {
		t.Errorf("key \"]\": ZIndex = %d, want 4", z)
	}
	// Now low is on top, so the minimum over all shapes is high's 3 and "["
	// puts low one below it.
	st.HandleKey("[", doc)
	if z := doc.GetShape(low.ID).ZIndex; z != 2 {
		t.Errorf("key \"[\": ZIndex = %d, want 2", z)
	}
}

func TestZOrderMultiSelect(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	a := addRect(doc, 0, 0, 5, 4)
	b := addRect(doc, 2, 2, 5, 4)
	c := addRect(doc, 4, 4, 5, 4)
	a.ZIndex = 0
	b.ZIndex = 1
	c.ZIndex = 2

	// SetSelected replaces the selection, so build the multi-selection
	// directly: the app does this through alt-click and drag-select.
	st.selectedIDs = []string{a.ID, b.ID}

	st.BringToFront(doc)
	az, bz := doc.GetShape(a.ID).ZIndex, doc.GetShape(b.ID).ZIndex
	if az <= c.ZIndex || bz <= c.ZIndex {
		t.Errorf("BringToFront: a=%d b=%d, want both > %d", az, bz, c.ZIndex)
	}

	st.SendToBack(doc)
	az, bz = doc.GetShape(a.ID).ZIndex, doc.GetShape(b.ID).ZIndex
	if az >= c.ZIndex || bz >= c.ZIndex {
		t.Errorf("SendToBack: a=%d b=%d, want both < %d", az, bz, c.ZIndex)
	}
}

func TestZOrderNoSelection(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	a := addRect(doc, 0, 0, 5, 4)
	b := addRect(doc, 2, 2, 5, 4)
	a.ZIndex = 0
	b.ZIndex = 2

	st.HandleKey("]", doc)
	st.HandleKey("[", doc)
	st.BringToFront(doc)
	st.SendToBack(doc)

	if z := doc.GetShape(a.ID).ZIndex; z != 0 {
		t.Errorf("no selection: a ZIndex = %d, want 0", z)
	}
	if z := doc.GetShape(b.ID).ZIndex; z != 2 {
		t.Errorf("no selection: b ZIndex = %d, want 2", z)
	}
}

func TestZOrderEmptyDocument(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	// Selecting an ID that is not in the document must not panic.
	st.SetSelected("missing")
	st.BringToFront(doc)
	st.SendToBack(doc)
}
