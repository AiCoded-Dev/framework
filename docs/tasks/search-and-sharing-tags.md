# Add search and sharing tags

Let search engines and the previews of chat apps and social sites show a public page well: a
description, Open Graph tags, the canonical address and structured data, JSON-LD. The example is
event-signup, whose layout describes the open day and whose sign-up page, `/signup`, carries the
event as JSON-LD.

## Steps

1. Write the tags in `<head>`, which the top layout writes:

   <!-- code: examples/event-signup/pages/index.html -->
   ```html
   <!doctype html>
   <html lang="en">
   <head>
   <meta charset="utf-8">
   <meta name="viewport" content="width=device-width, initial-scale=1">
   <ssr:access role="public"/>
   <ssr:var name="event" type="Event"/>
   <ssr:var name="page" type="string"/>
   <title>{{ event.Name }}</title>
   <meta name="description" content="{{ event.Summary }}">
   <meta property="og:type" content="website">
   <meta property="og:title" content="{{ event.Name }}">
   <meta property="og:description" content="{{ event.Summary }}">
   <meta property="og:url" content="{{ page }}">
   <meta property="twitter:card" content="summary">
   <link rel="canonical" href="{{ page }}">
   <ssr:assets/>
   </head>
   <body>
   <header>
   <a class="brand" href="/signup">Spring open day</a>
   </header>
   <main>
   <ssr:content default="signup"/>
   </main>
   </body>
   </html>
   ```

   - A `{{ }}` may stand only in `content` of a `<meta>` with `name="description"`,
     `name="robots"` or one of the `og:` and `twitter:` properties that
     [template syntax](../guides/template-syntax.md) lists, and in `href` and `hreflang` of a
     `<link rel="canonical">` or `<link rel="alternate">`. Such a `<meta>` has no attribute but
     `content` and `name` or `property`, and such a `<link>` none but `rel`, `href` and `hreflang`.
     Anything else in a `<meta>` or `<link>` stays fixed, such as `charset`, `http-equiv` or
     another property (E-GEN-027).
   - Twitter reads its `twitter:` tags under `property` as well as `name`; with a value, write them
     under `property`.
   - A tag with fixed values only, such as `og:type` here, is written as it is.
   - The tags are written once, when the page loads: a live value in them, or around them, is
     E-GEN-034.
   - A page below a layout cannot add to `<head>`. Here the site is one event, so the layout
     describes it for every page. When each page needs tags of its own, let each write its whole
     document, as the pages below a gate do; see [routing](../guides/routing.md).
2. Fill the values in the layout's `Data`. Search engines and sharing previews need whole
   addresses, so make them with `web.AbsURL`:

   <!-- code: examples/event-signup/pages/dataprovider.go DP.Data -->
   ```go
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
   ```

   - `web.AbsURL(r, "/signup")` gives the address of `/signup` on the host the request came to:
     the app's address in production, the preview's in a preview, and
     `http://event-signup.localhost:8080/signup` under `aicoded dev`. A path that does not start
     with a single `/`, or holds a `\`, a control character or a `%` that is not an escape, is
     E-WEB-012.
   - `og:url`, `og:image`, `twitter:image` and `href` take a path too, as a link does, but a
     crawler cannot use one. Any address that is not http, https or `mailto:` becomes
     `about:invalid#aicoded-unsafe-url`.
   - The layout is public, so its `Data` shows only what anyone may see, also above the
     organisers' page; see [access](../guides/access.md).
3. Describe the page as structured data with `<ssr:json type="ld+json">`. On the sign-up page:

   ```html
   <ssr:var name="event" type="EventData"/>
   <ssr:json name="event" value="event" type="ld+json"/>
   ```

   The value is a type of the page's folder whose JSON is a schema.org object:

   <!-- code: examples/event-signup/pages/signup/types.go -->
   ```go
   package signup

   import "time"

   // EventData is the open day as structured data, a schema.org Event, which search engines read.
   type EventData struct {
   	Context     string    `json:"@context"`
   	Type        string    `json:"@type"`
   	Name        string    `json:"name"`
   	Description string    `json:"description"`
   	StartDate   time.Time `json:"startDate"`
   	EndDate     time.Time `json:"endDate"`
   	URL         string    `json:"url"`
   	Location    Place     `json:"location"`
   }

   // Place is where the open day is.
   type Place struct {
   	Type    string `json:"@type"`
   	Name    string `json:"name"`
   	Address string `json:"address"`
   }
   ```

   <!-- code: examples/event-signup/pages/signup/dataprovider.go DP.Data -->
   ```go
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
   ```

   - It renders `<script type="application/ld+json" id="event">` with the value as JSON, which
     escapes `<`, `>` and `&`, so no text in it ends the element. Browsers never run it.
   - The value is written without `{{ }}`, and `type` takes only `ld+json` (E-GEN-033).
   - A `time.Time` goes out as an RFC 3339 date, as schema.org's dates are written.
4. Run `aicoded check`.

## Check it

- In `aicoded dev`, open `/signup` and look at the page's source: the tags and the JSON-LD hold
  `http://event-signup.localhost:8080/signup`.
- Search engines' testing tools for structured data and sharing previews need an address on the
  internet: try them once the page is live.

## See also

- [Template syntax](../guides/template-syntax.md): every tag that takes a value, and how it is
  escaped.
- [A sitemap of public pages](sitemap.md): the list of public pages for search engines.
- [Take a form from anyone](public-form.md): the public sign-up page itself.
- [event-signup](../../examples/event-signup): the whole app.
- [E-GEN-027](../errors/E-GEN-027.md), [E-GEN-034](../errors/E-GEN-034.md) and
  [E-WEB-012](../errors/E-WEB-012.md): a value where it cannot stand, a live value in a tag, and a
  path that `web.AbsURL` refuses.
