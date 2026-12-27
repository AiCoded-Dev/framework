package new

import (
	"context"
	"strconv"
	"strings"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/web"

	"repair-requests/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the form that asks for a repair.
type DP struct{ d *deps.Deps }

// NewDP returns the page's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data needs nothing: the page is its form.
func (p *DP) Data(context.Context, *web.Request, web.ResponseWriter, *RouteData) error { return nil }

// InitRequest needs nothing: the form starts empty.
func (p *DP) InitRequest(context.Context, *web.Request, web.ResponseWriter, *FormRequestValues) error {
	return nil
}

// ProcessRequest stores the request as the visitor's and opens it.
func (p *DP) ProcessRequest(ctx context.Context, _ *web.Request, _ web.ResponseWriter, f *FormRequestValues) error {
	title := strings.TrimSpace(f.Title.GetValue())
	details := strings.TrimSpace(f.Details.GetValue())
	titleProblem, detailsProblem := deps.TextProblems(title, details)
	f.Title.SetError(titleProblem)
	f.Details.SetError(detailsProblem)
	if f.HasError() {
		return nil
	}
	id, err := p.d.AddRequest(ctx, auth.Visitor(ctx), title, details)
	if err != nil {
		return err
	}
	return web.Redirect("/requests/" + strconv.FormatInt(id, 10))
}
