# E-GEN-060: a Sitemap method that cannot list the pages for search engines

An app lists its public pages for search engines with one method, `Sitemap`, of the root page's
data provider: a method of `*DP` in a Go file of `pages/`, next to `pages/index.html`. The app then
serves `/sitemap.xml` to anyone on the internet, and `aicoded generate` writes it into the `access`
section of the permission list (`aicoded.yaml`) as public. The method must be exactly:

```go
// Sitemap lists the public pages that search engines should read.
func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error) {
	return []web.SitemapURL{{Path: "/en/parishes"}}, nil
}
```

The parameter names are free. `aicoded generate` refuses:

- a `Sitemap` of the root page's data provider with another signature, such as a value receiver,
  another result or one more parameter;
- one in a file that imports `context` or `aicoded.dev/framework/web` under another name, or that
  gives another package one of those names, since the signature is checked as written;
- a `Sitemap` of the data provider of any other folder of `pages/`, or of `errorpage/`: nothing
  calls it;
- a `Sitemap` in `pages/` when the app has no root page, `pages/index.html`.

Files ending in `_gen.go` or `_test.go` are not checked.

See [A sitemap of public pages](../tasks/sitemap.md) and [access](../guides/access.md).

**Fix:** write `func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter)
([]web.SitemapURL, error)` in `pages/`, with `context` and `aicoded.dev/framework/web` imported under
their own names; move a `Sitemap` of another folder to `pages/dataprovider.go`; add
`pages/index.html` when the app has no root page
