package main

import (
	"reflect"

	"github.com/juan/tdraw/internal/model"
)

// snapshotCmd records a pair of document states so any editing gesture is one
// undo step. Execute re-applies the after state (a no-op when called right
// after the gesture); Undo restores the before state.
type snapshotCmd struct {
	Before *model.Document
	After  *model.Document
	Desc   string
}

func (c *snapshotCmd) Execute(doc *model.Document) { applyDocState(doc, c.After) }
func (c *snapshotCmd) Undo(doc *model.Document)    { applyDocState(doc, c.Before) }
func (c *snapshotCmd) Description() string         { return c.Desc }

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

// docsEqual reports whether two documents hold the same content.
func docsEqual(a, b *model.Document) bool {
	return reflect.DeepEqual(a, b)
}

// beginTransaction snapshots the document before an editing gesture.
func (m *appModel) beginTransaction() {
	m.txBefore = m.doc.Clone()
}

// commitTransaction pushes the gesture onto the undo history when the
// document actually changed. Gestures that changed nothing (a click on empty
// space, a cancelled drag) leave no trace.
func (m *appModel) commitTransaction() {
	if m.txBefore == nil {
		return
	}
	before := m.txBefore
	m.txBefore = nil
	if docsEqual(before, m.doc) {
		return
	}
	m.pushSnapshot(before, m.doc.Clone(), "Edit")
}

// pushSnapshot records a before/after pair as one undo step.
func (m *appModel) pushSnapshot(before, after *model.Document, desc string) {
	m.history.Execute(&snapshotCmd{Before: before, After: after, Desc: desc}, m.doc)
}
