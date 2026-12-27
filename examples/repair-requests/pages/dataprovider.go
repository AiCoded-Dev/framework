package pages

import (
	"context"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/web"

	"repair-requests/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the home page, which anyone opens and which greets a visitor who is signed in.
type DP struct{}

// NewDP returns the page's data provider.
func NewDP(*deps.Deps) *DP { return &DP{} }

// Data says who the visitor is. With no one signed in, also for an employee, it stays empty.
func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
	visitor := auth.Visitor(ctx)
	data.SignedIn = visitor.Authenticated()
	data.Name = visitor.Name
	data.Priority = visitor.HasRole(deps.Priority)
	return nil
}
