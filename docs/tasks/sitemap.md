# A sitemap of public pages

List an app's public pages for search engines at `/sitemap.xml`, from a method of the root page's
data provider, and name it in `robots.txt`. The example is event-signup, whose sitemap lists its
sign-up page.

## Steps

1. Say in the permission list that the app has public pages, `public: true` under `audience`
   (E-MAN-028); see [Take a form from anyone](public-form.md). A sitemap lists only public pages,
   and does not make an app one with public pages (E-MAN-029).
2. Write the method `Sitemap` on the root page's data provider, in `pages/dataprovider.go`:

   <!-- code: examples/event-signup/pages/dataprovider.go DP.Sitemap -->
   ```go
   // Sitemap lists the public pages for search engines: the sign-up page, as / only leads to it.
   func (p *DP) Sitemap(context.Context, *web.Request, web.ResponseWriter) ([]web.SitemapURL, error) {
   	return []web.SitemapURL{{Path: "/signup"}}, nil
   }
   ```

   - The signature is exactly `Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter)
     ([]web.SitemapURL, error)`, on `*DP` of `pages/`, in an app with `pages/index.html`
     (E-GEN-060). The parameter names are free.
   - It returns paths, not addresses. The framework writes each as an address on the host the
     request came to, as `web.AbsURL` does, so one sitemap serves the app's address, each of its
     `domains` and a preview.
   - Every path is that of a public page, with an optional query. A path of any other page, of a
     folder with no page, or that its parameter folder does not take, such as `/items/abc` for
     `n_id`, is E-WEB-013, and the whole sitemap answers 500, so no address behind sign-in reaches
     search engines. So is a path with a `#`, a `\`, a control character, an empty segment (`//`),
     a `.` or `..` segment, an escaped `/`, `\` or `.` (`%2F`, `%5C`, `%2E`), a last segment
     `__ws`, or a query with a space, a control character, a byte that is not ASCII, or one of
     `#"<>\` and `` ` ``; a trailing slash is allowed.
     See [E-WEB-013](../errors/E-WEB-013.md).
   - Each entry may have `LastMod`, `Alternates`, the same page in other languages with a language
     tag such as `pt`, `en-GB` or `x-default`, and `Images`, at most 1,000 paths of public pages or
     of files of the app's assets.
   - One sitemap holds at most 50,000 pages and 52,428,800 bytes of XML, the most search engines
     read from one file (E-WEB-014). There is no sitemap index: list the pages that matter most.
   - It runs with no viewer, even for an employee who is signed in, and with a request that has
     only the host and the scheme: no query, cookie or other header of the visitor.
   - It runs once at a time for each release and host. A request that comes while it runs waits for
     it and gets the same answer; after 2 minutes, or when 8 sitemaps are being built at
     once, the answer is 503.
   - Errors end it as a page's `Data`, such as `web.NotFound()`, with the app's error page.
3. Run `aicoded generate`. It writes the sitemap into the `access` section of the permission list
   as public; never edit that entry (E-MAN-028):

   <!-- code: examples/event-signup/aicoded.yaml -->
   ```yaml
   app: event-signup
   class: public-site
   owner: group:organisers
   audience:
     public: true
     internal: [group:organisers]
   size: S
   resources: small
   ttl: 180d
   data:
     - source: sqldb
   email:
     from: events@acme.example
     to_domains: [acme.example]
   settings: [team_address]
   # access is written by aicoded generate from <ssr:access>; do not edit it
   access:
     "/":
       public: true
     "/admin":
       require: ["organisers"]
     "/admin/csv":
       require: ["organisers"]
     "/signup":
       public: true
     "/sitemap.xml":
       public: true
   ```

   On the platform the sitemap is a new public page, so the release that adds it needs an approval
   card, which shows `/sitemap.xml` as open to anyone on the internet. It is open while the
   organisation's public pages are, and a request for it is no page view.
4. Name the sitemap in `pages/robots.txt`, by its whole address:

   <!-- code: examples/event-signup/pages/robots.txt -->
   ```text
   User-agent: *
   Disallow: /admin

   Sitemap: https://event-signup.acme.apps.aicoded.cloud/sitemap.xml
   ```

   The file is the same on every host, so write the address search engines should use: the app's
   own, as here, or the first under `domains`.

A sitemap protects nothing. It tells search engines which pages to read, and the access rule of
each page says who may open it.

## Variations

- **Many pages from the database**, each with its date and the same page in another language:

  ```go
  // Sitemap lists the parishes for search engines.
  func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error) {
  	rows, err := p.d.Parishes(ctx)
  	if err != nil {
  		return nil, err
  	}
  	out := make([]web.SitemapURL, 0, len(rows))
  	for _, row := range rows {
  		out = append(out, web.SitemapURL{
  			Path:       "/en/parishes/" + url.PathEscape(row.Slug),
  			LastMod:    row.Updated,
  			Alternates: []web.SitemapAlternate{
  				{Lang: "pt", Path: "/pt/freguesias/" + url.PathEscape(row.Slug)},
  			},
  		})
  	}
  	return out, nil
  }
  ```

- **Fewer builds**: set `w.Header().Set("ETag", version)` from a version of the pages listed, or
  `w.Header().Set("Cache-Control", "public, max-age=3600")`. Only these two headers reach the
  answer, as on a public page; see [caching](../guides/caching.md).

## Check it

- `aicoded check` generates and checks the app.
- In `aicoded dev`, open `http://event-signup.localhost:8080/sitemap.xml`: it lists
  `http://event-signup.localhost:8080/signup`. A path of a page behind sign-in in it answers 500,
  and the log names E-WEB-013 and the entry's number.

## See also

- [Add search and sharing tags](search-and-sharing-tags.md): a description, Open Graph tags, the
  canonical address and JSON-LD.
- [Access](../guides/access.md): public pages, and what anyone may read.
- [The web API](../guides/web-api.md): `web.SitemapURL` and `web.AbsURL`.
- [Assets](../guides/assets.md): `robots.txt`.
- [E-GEN-060](../errors/E-GEN-060.md), [E-WEB-013](../errors/E-WEB-013.md) and
  [E-WEB-014](../errors/E-WEB-014.md): a `Sitemap` that cannot be called, an entry that is not a
  public page, and a sitemap too large.
