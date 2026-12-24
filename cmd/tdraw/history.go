package main

import (
	"reflect"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

// snapshotCmd records a pair of states (document plus freehand canvas cells)
// so any editing gesture is one undo step. Execute re-applies the after state
// (a no-op when called right after the gesture); Undo restores the before
// state. Canvas points at the app's canvas, whose identity is stable across
// gestures (it is only replaced when a file is loaded, which clears the
// history).
type snapshotCmd struct {
	Before *model.Document
	After  *model.Document
	// Canvas is the canvas the snapshot belongs to. It may be nil (no
	// freehand layer to restore) or stale after a file load — callers clear
	// the history on load.
	Canvas      *canvas.Canvas
	CellsBefore map[canvas.Point]canvas.CellData
	CellsAfter  map[canvas.Point]canvas.CellData
	Desc        string
}

func (c *snapshotCmd) Execute(doc *model.Document) {
	applyDocState(doc, c.After)
	applyCellState(c.Canvas, c.CellsAfter)
}

func (c *snapshotCmd) Undo(doc *model.Document) {
	applyDocState(doc, c.Before)
	applyCellState(c.Canvas, c.CellsBefore)
}

func (c *snapshotCmd) Description() string { return c.Desc }

// applyDocState copies src's contents into dst, keeping dst's identity so the
// app's pointer stays valid.
func applyDocState(dst, src *model.Document) {
	if dst == nil || src == nil {
		return
	}
	dst.Shapes = cloneShapes(src.Shapes)
	dst.Connectors = cloneConnectors(src.Connectors)
	dst.Groups = cloneGroups(src.Groups)
	dst.Width, dst.Height = src.Width, src.Height
	dst.Dirty = true
}

func cloneShapes(in []model.Shape) []model.Shape {
	out := make([]model.Shape, len(in))
	for i, s := range in {
		out[i] = *s.Clone()
	}
	return out
}

func cloneConnectors(in []model.Connector) []model.Connector {
	out := make([]model.Connector, len(in))
	for i, c := range in {
		out[i] = *c.Clone()
	}
	return out
}

func cloneGroups(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for k, v := range in {
		g := make([]string, len(v))
		copy(g, v)
		out[k] = g
	}
	return out
}

// docsEqual reports whether two documents hold the same content. The Dirty
// flag is excluded: tools flip it opportunistically (the eraser marks the
// document dirty even when it erases nothing), and it is not content.
func docsEqual(a, b *model.Document) bool {
	x, y := a.Clone(), b.Clone()
	x.Dirty, y.Dirty = false, false
	return reflect.DeepEqual(x, y)
}

// cloneCells deep-copies a freehand cell map; the result is never nil so it
// compares equal (via reflect.DeepEqual) to another empty map.
func cloneCells(in map[canvas.Point]canvas.CellData) map[canvas.Point]canvas.CellData {
	out := make(map[canvas.Point]canvas.CellData, len(in))
	for p, cd := range in {
		out[p] = cd
	}
	return out
}

// applyCellState restores cells into cv's freehand layer, keeping the
// canvas's identity. A nil canvas (e.g. a snapshot from before a file load)
// is ignored.
func applyCellState(cv *canvas.Canvas, cells map[canvas.Point]canvas.CellData) {
	if cv == nil {
		return
	}
	cv.Cells = cloneCells(cells)
}

// beginTransaction snapshots the document and the freehand canvas cells
// before an editing gesture. Freehand strokes live on canvas.Canvas.Cells,
// not on the document, so both must be captured for the gesture to be one
// undo step.
func (m *appModel) beginTransaction() {
	m.txBefore = m.doc.Clone()
	if m.cv != nil {
		m.txCellsBefore = cloneCells(m.cv.Cells)
	} else {
		m.txCellsBefore = map[canvas.Point]canvas.CellData{}
	}
}

// commitTransaction pushes the gesture onto the undo history when the
// document or the freehand canvas actually changed. Gestures that changed
// nothing (a click on empty space, a cancelled drag) leave no trace.
func (m *appModel) commitTransaction() {
	if m.txBefore == nil {
		return
	}
	before, beforeCells := m.txBefore, m.txCellsBefore
	m.txBefore, m.txCellsBefore = nil, nil
	if beforeCells == nil {
		beforeCells = map[canvas.Point]canvas.CellData{}
	}
	afterCells := currentCells(m)
	if docsEqual(before, m.doc) && reflect.DeepEqual(beforeCells, afterCells) {
		return
	}
	m.pushSnapshot(before, m.doc.Clone(), beforeCells, afterCells, "Edit")
}

// currentCells returns the live freehand cells, never nil.
func currentCells(m *appModel) map[canvas.Point]canvas.CellData {
	if m.cv == nil {
		return map[canvas.Point]canvas.CellData{}
	}
	return m.cv.Cells
}

// pushSnapshot records a before/after pair (document plus freehand cells) as
// one undo step.
func (m *appModel) pushSnapshot(before, after *model.Document, beforeCells, afterCells map[canvas.Point]canvas.CellData, desc string) {
	cmd := &snapshotCmd{
		Before:      before,
		After:       after,
		Canvas:      m.cv,
		CellsBefore: cloneCells(beforeCells),
		CellsAfter:  cloneCells(afterCells),
		Desc:        desc,
	}
	m.history.Execute(cmd, m.doc)
}
