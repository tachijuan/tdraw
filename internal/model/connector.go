package model

import "github.com/google/uuid"

// ConnectorRouter selects how a connector is routed between its endpoints.
type ConnectorRouter int

const (
	// RouterOrthogonal routes with right-angle segments.
	RouterOrthogonal ConnectorRouter = iota
	// RouterStaircase routes with single-cell diagonal steps.
	RouterStaircase
)

// String returns the name of the router.
func (c ConnectorRouter) String() string {
	switch c {
	case RouterOrthogonal:
		return "orthogonal"
	case RouterStaircase:
		return "staircase"
	default:
		return "unknown"
	}
}

// Point is a 2D cell coordinate in world space.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Connector links two shapes via connection points.
type Connector struct {
	ID         string          `json:"id"`
	FromShape  string          `json:"fromShape"`
	FromPoint  int             `json:"fromPoint"`
	ToShape    string          `json:"toShape"`
	ToPoint    int             `json:"toPoint"`
	Style      ConnectorStyle  `json:"style"`
	Router     ConnectorRouter `json:"router,omitempty"`
	ArrowStart bool            `json:"arrowStart"`
	ArrowEnd   bool            `json:"arrowEnd"`
	Label      string          `json:"label,omitempty"`
	// Waypoints are user-dragged reroute corners: the routed path is forced
	// through them in order. Empty for automatically routed connectors that
	// have not been reshaped. Dragging a router-computed corner of an
	// auto-routed connector (the select tool's corner drag) captures the bend
	// here with Verbatim left false: the route is then recomputed through the
	// stored waypoints on every render and every load, so saving and loading
	// the document keeps the reshaped route.
	Waypoints []Point `json:"waypoints,omitempty"`
	// Verbatim marks connectors whose waypoints came from a layout engine
	// (mermaid import) that already produced the final orthogonal route: the
	// path is drawn through the waypoints as-is instead of being re-routed
	// around obstacles, which would fragment the computed geometry.
	Verbatim bool `json:"verbatim,omitempty"`
}

// NewConnector creates a new connector with a generated UUID.
func NewConnector(fromShape string, fromPoint int, toShape string, toPoint int) *Connector {
	return &Connector{
		ID:        uuid.New().String(),
		FromShape: fromShape,
		FromPoint: fromPoint,
		ToShape:   toShape,
		ToPoint:   toPoint,
		Style:     ConnectorSolid,
		ArrowEnd:  true,
	}
}

// Clone returns a deep copy of the connector.
func (c *Connector) Clone() *Connector {
	cl := *c
	if c.Waypoints != nil {
		cl.Waypoints = make([]Point, len(c.Waypoints))
		copy(cl.Waypoints, c.Waypoints)
	}
	return &cl
}

// CloneWith returns a deep copy of the connector translated by (dx, dy),
// including its waypoints.
func (c *Connector) CloneWith(dx, dy int) *Connector {
	cl := c.Clone()
	for i := range cl.Waypoints {
		cl.Waypoints[i].X += dx
		cl.Waypoints[i].Y += dy
	}
	return cl
}
