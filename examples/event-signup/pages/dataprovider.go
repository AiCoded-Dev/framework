package pages

import (
	"context"
	"strings"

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

// Data fills the tags that search engines and sharing previews read, for the page asked for:
// every page describes the open day, and only the sign-up page names its own address, on the host
// the request came to, as canonical. The path is compared with known paths, never passed on.
func (p *DP) Data(_ context.Context, r *web.Request, _ web.ResponseWriter, data *RouteData) error {
	data.Event = deps.OpenDay
	if strings.TrimSuffix(r.URL.Path, "/") != "/signup" {
		return nil
	}
	page, err := web.AbsURL(r, "/signup")
	if err != nil {
		return err
	}
	data.Page = page
	return nil
}

// Sitemap lists the public pages for search engines: the sign-up page, as / only leads to it.
func (p *DP) Sitemap(context.Context, *web.Request, web.ResponseWriter) ([]web.SitemapURL, error) {
	return []web.SitemapURL{{Path: "/signup"}}, nil
}
