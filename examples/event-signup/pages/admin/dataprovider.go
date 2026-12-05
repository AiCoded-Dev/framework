package admin

import (
	"context"

	"aicoded.dev/framework/web"

	"event-signup/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the organisers' list of sign-ups. Its access rule, role="organisers", keeps
// everyone else out, the public layout above it included.
type DP struct{ d *deps.Deps }

// NewDP returns the page's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data lists every sign-up.
func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
	signups, err := p.d.Signups(ctx)
	if err != nil {
		return err
	}
	data.Signups = signups
	return nil
}
