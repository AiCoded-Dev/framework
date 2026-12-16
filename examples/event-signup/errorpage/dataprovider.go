package errorpage

import (
	"context"

	"aicoded.dev/framework/web"

	"event-signup/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the app's error page. Anyone on the internet may get it, so it shows nothing from
// the database or the viewer.
type DP struct{ d *deps.Deps }

// NewDP returns the error page's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data needs nothing: the template reads the error itself, as failure.
func (p *DP) Data(context.Context, *web.Request, web.Failure, *RouteData) error { return nil }
