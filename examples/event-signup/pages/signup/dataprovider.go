package signup

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"aicoded.dev/framework/mailer"
	"aicoded.dev/framework/web"
	"aicoded.dev/framework/web/form"

	"event-signup/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the sign-up form, which anyone on the internet may send. It never reads the
// viewer: a public page has none.
type DP struct{ d *deps.Deps }

// NewDP returns the page's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data shows the banner after a sign-up, and describes the open day for search engines.
func (p *DP) Data(_ context.Context, r *web.Request, _ web.ResponseWriter, data *RouteData) error {
	data.Sent = r.URL.Query().Get("sent") == "1"
	page, err := web.AbsURL(r, "/signup")
	if err != nil {
		return err
	}
	e := deps.OpenDay
	data.Event = EventData{
		Context: "https://schema.org", Type: "Event",
		Name: e.Name, Description: e.Summary, StartDate: e.Start, EndDate: e.End, URL: page,
		Location: Place{Type: "Place", Name: e.Place, Address: e.Address},
	}
	return nil
}

// InitSignup offers the sessions.
func (p *DP) InitSignup(_ context.Context, _ *web.Request, _ web.ResponseWriter, f *FormSignupValues) error {
	var options []form.SelectOptionElement[string]
	for _, s := range deps.Sessions {
		options = append(options, form.SelectOption[string]{Value: string(s), Label: s.Label()})
	}
	f.Session.SetOptions(options)
	return nil
}

// ProcessSignup stores the sign-up, then mails the organisers once it is stored, and shows the
// banner. It logs nothing about the form.
func (p *DP) ProcessSignup(ctx context.Context, _ *web.Request, _ web.ResponseWriter, f *FormSignupValues) error {
	name := strings.TrimSpace(f.Name.GetValue())
	email := strings.TrimSpace(f.Email.GetValue())
	nameProblem, emailProblem := deps.SignupProblems(name, email)
	f.Name.SetError(nameProblem)
	f.Email.SetError(emailProblem)
	if f.HasError() {
		return nil
	}
	session := deps.Session(f.Session.GetValue())
	id, err := p.d.AddSignup(ctx, name, email, session)
	if err != nil {
		return err
	}
	_, err = mailer.Send(ctx, mailer.Message{
		IdempotencyKey: "signup-" + strconv.FormatInt(id, 10),
		To:             []mailer.Address{{Address: p.d.TeamAddress}},
		Subject:        "New sign-up for the open day",
		Text:           fmt.Sprintf("%s <%s> signed up for the %s session.\n", name, email, session),
	})
	if err != nil {
		return err
	}
	return web.Redirect("/signup?sent=1")
}
