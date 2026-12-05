package pages

import (
	"context"

	"aicoded.dev/framework/web"

	"event-signup/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the layout of every page. The layout is public, so it shows only what anyone on
// the internet may see, also above the organisers' page: here, nothing from the database or the
// viewer.
type DP struct{ d *deps.Deps }

// NewDP returns the layout's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data needs nothing: the layout is the same for everyone.
func (p *DP) Data(context.Context, *web.Request, web.ResponseWriter, *RouteData) error { return nil }
