# Let browsers keep public pages

A visitor's browser, or another cache on the way to it, may keep a copy of a public page, so that
the page opens faster and the app does less. Set an `ETag` in the page's `Data`: the browser then
asks each time whether its copy is still current, and gets a short 304 in place of the page while
nothing changed. Pages behind sign-in, visitors' pages and public pages with `visitor="optional"`
are never kept.

## Set an ETag

Set it in the hook that reads the page's data, from a version of that data:

```go
// Data shows the price list. Every change of a price raises its version.
func (p *DP) Data(ctx context.Context, _ *web.Request, w web.ResponseWriter, data *RouteData) error {
	version, err := p.d.PricesVersion(ctx)
	if err != nil {
		return err
	}
	w.Header().Set("ETag", version)
	data.Prices, err = p.d.Prices(ctx)
	return err
}
```

- The value is any text that changes whenever the page does, with or without quotes, such as a counter
  or the version of a data file. A counter is safer than the time of the last change, which two
  changes may share.
- Read the version before the data. If the data changes in between, the next request gets the page
  again; the other way round, an old page would be kept under the new version.
- The framework adds the app's release to the value, so a publish always gives visitors the new
  page. Under `aicoded dev`, each start of the app counts as a release.
- The framework compares the `ETag` with the browser's `If-None-Match` once every `Data` hook has
  run, and on a match answers 304 and renders nothing. The hooks run for a 304 too, so keep them
  fast.

A public page that answers with a file, `web.Download`, is kept the same way. Set the `ETag` before
you return the file, and the browser downloads it again only when it changed:

```go
w.Header().Set("ETag", version)
return web.Download("prices.csv", file)
```

The sitemap, `/sitemap.xml`, is kept the same way: set the `ETag` or `Cache-Control` on `w` in
the `Sitemap` method. Without them it is built again for each request that does not come while a
build runs; see [A sitemap of public pages](../tasks/sitemap.md).

## Or let a copy be used without asking

`Cache-Control` with `max-age` lets a browser show its copy for that many seconds without asking:

```go
w.Header().Set("Cache-Control", "public, max-age=300")
```

Use an `ETag` first, and `max-age` only where a page may be out of date for that long: such a copy
outlives what changes meanwhile, as below. The framework sets no upper bound on it.

| The hooks set | The page is sent with |
|---|---|
| nothing | `Cache-Control: no-store`: no one keeps it |
| `ETag` only | the `ETag` and `Cache-Control: no-cache`: the browser keeps it and asks every time |
| `Cache-Control` only | that value |
| both | both |

- `Last-Modified` and `Expires` alone count as nothing set.
- The hooks of the layouts and of the page share the headers, and the page's run last. So what a
  layout sets holds for every public page below it that sets nothing itself, and the page's `ETag`
  replaces the layout's. Set them in the page, not in a layout.

## What is never kept

These are always sent with `Cache-Control: no-store` and without `ETag`, `Last-Modified` and
`Expires`, whatever a hook set:

- pages behind sign-in, visitors' pages included;
- a public page with `visitor="optional"`, for everyone, also while no visitor is signed in;
- error pages, the app's own included, and redirects;
- answers to a `POST`;
- any answer that sets a cookie.

The runner holds every app to the same. In a preview, where only people who signed in open a public
page, it marks the page `private`, so that only their own browsers keep it, and leaves the `ETag`
and `max-age` as the app set them. The `ETag` sent differs from production's, as it holds the
release.

## What `visitor="optional"` costs

A public page with `<ssr:access role="public" visitor="optional"/>` may show something about the
visitor who is signed in, so no one keeps it: every opening of it runs its hooks and sends the whole
page, and an `ETag` or `Cache-Control` that a hook sets is dropped. `aicoded generate` and
`aicoded check` print a warning for each such page:

```text
warning: pages/index.html:6: visitor="optional" keeps this page out of every cache
```

The warning stops nothing. Use `visitor="optional"` on the one or two pages that greet the visitor,
and leave the pages that many people read, such as a price list, plain `role="public"`, with a link
to the visitors' pages that is the same for everyone.

## Before you set them

1. **The `ETag` must hold everything the page depends on**: the rows it shows, the settings, today's
   date if it shows one, and what the layouts around it show. When anything else changes, a browser
   that has the page shows the old one until the next release.
2. **A page that reads a cookie or a request header** puts its value into the `ETag` too, and names
   the header in `Vary`, as in `w.Header().Add("Vary", "Cookie")`. Otherwise a visitor may get the
   page made for another one. A page that shows something of one visitor sets an `ETag` only, or
   `private` in `Cache-Control`, such as `private, max-age=300`, never `public`.
3. **A copy with `max-age` outlives a publish.** It names the scripts and styles of the old release,
   which the new one does not serve, so it shows without them until it expires. With an `ETag`
   alone this does not happen.
4. **It also outlives the page.** When a security admin turns public pages off, or a release removes
   the page, a copy that a browser or another cache kept still shows for as long as `max-age` allows.
5. **A view from a copy with `max-age` reaches no one.** It is no page view in the app's numbers,
   and its visitor is not counted. A 304 counts as a view. A download is never one, on the platform
   from a runner of v0.25.0 on.

## Compression

Pages go out gzipped, with nothing to set, and so do the app's error page and downloads whose name
ends in `.csv`, `.txt`, `.ics` or `.json`. Any of them of 1 KiB or more is compressed when the
browser accepts gzip and either

- the page is public, without `visitor="optional"`, and the request carries none of the app's
  cookies; or
- the browser says that the request comes from the app's own site or from the person directly, with
  `Sec-Fetch-Site: same-origin` or `none`.

Any other request gets the page uncompressed, such as one that another site made the browser send:
from the length of a compressed page, that site could learn what the page says to this person.
Every page carries `Vary: Accept-Encoding`, next to what the app set.

## Check it

In `aicoded dev`, ask for the page twice, the second time with the `ETag` of the first answer:

```sh
curl -i http://<app>.localhost:8080/prices
curl -i -H 'If-None-Match: W/"<from the first answer>"' http://<app>.localhost:8080/prices
```

The second answers 304 with no page. Change a price and ask again: it answers 200.

## See also

- [Access](access.md): public pages, and what they may show.
- [The request pipeline](request-pipeline.md): when the hooks run, and where the 304 comes.
- [The web API](web-api.md): the headers a hook may set.
- [Assets](assets.md): how scripts, styles and images are kept.
