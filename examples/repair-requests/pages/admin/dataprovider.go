package admin

import (
	"context"
	"errors"
	"strconv"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/web"
	"aicoded.dev/framework/web/form"

	"repair-requests/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides every request to the workshop, and the form that gives a visitor priority repairs.
type DP struct{ d *deps.Deps }

// NewDP returns the page's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data lists every request.
func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
	requests, err := p.d.AllRequests(ctx)
	if err != nil {
		return err
	}
	data.Requests = requests
	return nil
}

// InitPriority offers the visitors who sent a request, and to give or take priority repairs.
func (p *DP) InitPriority(ctx context.Context, _ *web.Request, _ web.ResponseWriter, f *FormPriorityValues) error {
	requests, err := p.d.AllRequests(ctx)
	if err != nil {
		return err
	}
	f.Visitor.SetOptions(visitorOptions(requests))
	f.Priority.SetOptions([]form.SelectOptionElement[bool]{
		form.SelectOption[bool]{Value: true, Label: "Give"},
		form.SelectOption[bool]{Value: false, Label: "Take away"},
	})
	return nil
}

// ProcessPriority replaces the roles of the chosen visitor. An employee is signed in here, so the
// runner accepts the change.
func (p *DP) ProcessPriority(ctx context.Context, _ *web.Request, _ web.ResponseWriter, f *FormPriorityValues) error {
	var roles []string
	if f.Priority.GetValue() {
		roles = []string{deps.Priority}
	}
	err := auth.SetVisitorRoles(ctx, f.Visitor.GetValue(), roles...)
	if errors.Is(err, auth.ErrNoVisitor) {
		f.Visitor.SetError("This visitor's account no longer exists.")
		return nil
	}
	if err != nil {
		return err
	}
	return web.Redirect("/admin")
}

// visitorOptions offers each visitor of requests, newest first, once, as they were in their latest
// request. The label starts with that request's number, which no visitor chooses: two visitors may
// have the same name and address, and a name may be long or look like another visitor's label.
func visitorOptions(requests []deps.Request) []form.SelectOptionElement[string] {
	var options []form.SelectOptionElement[string]
	seen := map[string]bool{}
	for _, r := range requests {
		if !seen[r.Visitor] {
			seen[r.Visitor] = true
			options = append(options, form.SelectOption[string]{Value: r.Visitor, Label: "Request " + strconv.FormatInt(r.ID, 10) + ": " + r.From()})
		}
	}
	return options
}
