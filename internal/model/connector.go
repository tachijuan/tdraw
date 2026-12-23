package model

import "github.com/google/uuid"

// Connector links two shapes via connection points.
type Connector struct {
	ID         string         `json:"id"`
	FromShape  string         `json:"fromShape"`
	FromPoint  int            `json:"fromPoint"`
	ToShape    string         `json:"toShape"`
	ToPoint    int            `json:"toPoint"`
	Style      ConnectorStyle `json:"style"`
	ArrowStart bool           `json:"arrowStart"`
	ArrowEnd   bool           `json:"arrowEnd"`
	Label      string         `json:"label,omitempty"`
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
	return &cl
}