package errorpage

import (
	"context"

	"aicoded.dev/framework/web"
)

var _ RouteDataProvider = &DP{}

// DP provides the app's error page. Anyone on the internet may get it, so it shows only the error.
type DP struct{}

// NewDP returns the error page's data provider.
func NewDP() *DP { return &DP{} }

// Data needs nothing: the template reads the error itself, as failure.
func (p *DP) Data(context.Context, *web.Request, web.Failure, *RouteData) error { return nil }
