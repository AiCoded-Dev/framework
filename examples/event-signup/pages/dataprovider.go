package pages

import (
	"context"

	"aicoded.dev/framework/web"

	"event-signup/deps"
)

var _ RouteDataProvider = &DP{}

// DP provides the layout of every page. The layout is public, so it shows only what anyone on
// the internet may see, also above the organisers' page: here, the open day, and nothing from the
// database or the viewer.
type DP struct{ d *deps.Deps }

// NewDP returns the layout's data provider.
func NewDP(d *deps.Deps) *DP { return &DP{d: d} }

// Data fills the tags that search engines and sharing previews read: the open day, and the
// address of the sign-up page on the host the request came to. The organisers' page carries them
// too, but no crawler opens it: it needs the sign-in.
func (p *DP) Data(_ context.Context, r *web.Request, _ web.ResponseWriter, data *RouteData) error {
	page, err := web.AbsURL(r, "/signup")
	if err != nil {
		return err
	}
	data.Event, data.Page = deps.OpenDay, page
	return nil
}

// Sitemap lists the public pages for search engines: the sign-up page, as / only leads to it.
func (p *DP) Sitemap(context.Context, *web.Request, web.ResponseWriter) ([]web.SitemapURL, error) {
	return []web.SitemapURL{{Path: "/signup"}}, nil
}
