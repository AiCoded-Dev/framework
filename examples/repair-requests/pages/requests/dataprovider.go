package requests

import (
	"context"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/web"

	"repair-requests/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the visitor's own requests.
type DP struct{ d *deps.Deps }

// NewDP returns the page's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data lists the requests the visitor sent.
func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
	requests, err := p.d.RequestsOf(ctx, auth.Visitor(ctx))
	if err != nil {
		return err
	}
	data.Requests = requests
	return nil
}
