package n_id

import (
	"context"
	"errors"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/web"

	"repair-requests/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides a request to the visitor who sent it.
type DP struct{ d *deps.Deps }

// NewDP returns the page's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Guard lets in only the visitor who sent the request. Another visitor's request answers 404, as
// one that does not exist, so that no one can tell which requests exist.
func (p *DP) Guard(ctx context.Context, r *web.Request) error {
	request, err := p.d.Request(ctx, r.URLParamInt("id"))
	if errors.Is(err, deps.ErrNoRequest) {
		return web.NotFound()
	}
	if err != nil {
		return err
	}
	if !deps.CanOpen(auth.Visitor(ctx), request) {
		return web.NotFound()
	}
	return nil
}

// Data shows the request.
func (p *DP) Data(ctx context.Context, r *web.Request, _ web.ResponseWriter, data *RouteData) error {
	request, err := p.d.Request(ctx, r.URLParamInt("id"))
	if err != nil {
		return err
	}
	data.Request = request
	return nil
}
