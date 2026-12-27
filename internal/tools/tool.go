package tools

import (
	"github.com/juan/tdraw/internal/model"
)

// Tool is the interface all drawing tools must implement.
type Tool interface {
	// Name returns the display name of the tool.
	Name() string
	// Key returns the single-key shortcut for this tool.
	Key() string
	// Activate is called when the tool becomes active.
	Activate(doc *model.Document)
	// Deactivate is called when the tool is replaced by another.
	Deactivate(doc *model.Document)
	// HandleKey processes a key press. Returns the next tool (or nil to stay).
	HandleKey(key string, doc *model.Document) Tool
	// HandleMouse processes a mouse event. Returns the next tool (or nil to stay).
	HandleMouse(evt MouseEvent, doc *model.Document) Tool
	// CursorShape returns the cursor character for this tool.
	CursorShape() rune
}

// MouseEvent describes a mouse interaction.
type MouseEvent struct {
	Type   MouseEventType
	X      int // world coordinates
	Y      int
	Button int // 0=left, 1=middle, 2=right
	// Shift reports whether the Shift modifier was held for this event.
	// Terminals using SGR mouse reporting (mode 1006) convey Shift+click in
	// the button code's modifier bits, so Shift is the modifier that toggles
	// a shape in or out of the selection.
	Shift bool
	// Alt reports whether the Alt modifier was held for this event. Alt is
	// accepted as an alternative selection-toggle modifier.
	Alt bool
	// Double reports whether this press is the second half of a double-click:
	// a press at the same cell as the previous one within the double-click
	// window. Tools use it to give single clicks and double clicks different
	// meanings (e.g. selecting versus adding a connector waypoint).
	Double bool
}

// MouseEventType enumerates mouse event types.
type MouseEventType int

const (
	MousePress MouseEventType = iota
	MouseRelease
	MouseMove
	MouseWheel
)

// ToolManager manages the active tool and tool switching.
type ToolManager struct {
	tools  map[string]Tool
	order  []string
	active Tool
}

// NewToolManager creates a tool manager with the given tools.
func NewToolManager(tools ...Tool) *ToolManager {
	tm := &ToolManager{
		tools: make(map[string]Tool),
		order: make([]string, 0, len(tools)),
	}
	for _, t := range tools {
		tm.tools[t.Key()] = t
		tm.order = append(tm.order, t.Key())
	}
	return tm
}

// Active returns the currently active tool.
func (tm *ToolManager) Active() Tool {
	return tm.active
}

// SetActive switches to the tool with the given key.
func (tm *ToolManager) SetActive(key string, doc *model.Document) {
	if t, ok := tm.tools[key]; ok {
		if tm.active != nil {
			tm.active.Deactivate(doc)
		}
		tm.active = t
		t.Activate(doc)
	}
}

// GetTool returns the tool with the given key.
func (tm *ToolManager) GetTool(key string) Tool {
	return tm.tools[key]
}

// Tools returns all registered tools in order.
func (tm *ToolManager) Tools() []Tool {
	result := make([]Tool, 0, len(tm.order))
	for _, k := range tm.order {
		result = append(result, tm.tools[k])
	}
	return result
}
