package priority

import (
	"context"

	"aicoded.dev/framework/web"

	"repair-requests/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the page of priority repairs, which opens to visitors with the role priority.
type DP struct{}

// NewDP returns the page's data provider.
func NewDP(*deps.Deps) *DP { return &DP{} }

// Data needs nothing: the page is the same for every visitor it opens to.
func (p *DP) Data(context.Context, *web.Request, web.ResponseWriter, *RouteData) error { return nil }
