# The web API: what a data provider uses

A page's data provider uses a small part of three packages: `web` for the request, errors,
redirects and safe markup, `web/form` for form fields, and `web/reactive` for the hubs that wake
live pages. The rest of these packages is there for the generated code.

## Package web

```go
import "aicoded.dev/framework/web"
```

### The request

`*web.Request` embeds `*http.Request`, so `r.Context()`, `r.URL.Query()`, `r.Header` and
`r.Cookie` work as usual. It adds:

| Method | Returns |
|---|---|
| `r.URLParam(name)` | the part of the URL that the folder `s_<name>` or `n_<name>` matched, or `""` |
| `r.URLParamInt(name)` | the number that the folder `n_<name>` matched, as an `int64`, or 0 |

`web.AbsURL(r, path)` returns the whole address of `path` on the host the request came to, such as
`https://events.acme.example/signup` for `"/signup"`. Search engines and sharing previews need whole
addresses in `<meta property="og:url">` and `<link rel="canonical">`, which take a bare path too.
The scheme is `https`, and `http` under `aicoded dev`. On the platform, from a runner of v0.26.0 on,
the host is the address the runner served, in lower case and without a port: the app's address in
production, the preview's in a preview. A path that does not start with a single `/`, or holds a
`\`, a control character or a `%` that is not an escape, is E-WEB-012. Put the result into the
page's data; see [Add search and sharing tags](../tasks/search-and-sharing-tags.md).

Use the context of the request, `ctx` or `r.Context()`, for everything the app calls: it carries
the viewer, the runner and the trace. A building block called with `context.Background()`
fails (E-RUN-004).

### The response

`web.ResponseWriter` has only `Header()`: hooks set headers, and the framework writes the page.
On a page's live connection, `Data` gets a `ResponseWriter` whose headers are never sent.

| Header | What becomes of it |
|---|---|
| `Set-Cookie` | sent; add each with `w.Header().Add("Set-Cookie", c.String())` |
| `ETag`, `Cache-Control` | kept when a public page is opened and sets no cookie: an `ETag` is sent with the release in it, and answers 304 to a browser that has that page. On any other answer they give way to `no-store`; see [caching](caching.md) |
| `Last-Modified`, `Expires` | kept only next to one of those two |
| `Vary` | sent, with `Accept-Encoding` added |
| the security headers, `Content-Type`, `Content-Encoding`, `Content-Length` | the framework's own replace them, as they do `Content-Disposition` on a download |

### Errors, redirects and downloads

| Function | Answer |
|---|---|
| `web.NotFound()` | 404 "This page does not exist." |
| `web.Forbidden()` | 403 "You do not have access to this page." |
| `web.Error(status, message)` | `status`, 400 to 599, showing `message` (E-WEB-004 outside that range) |
| `web.Redirect(path)` | 303 to a path on this site (E-WEB-002 for any other target) |
| `web.Download(name, data)` | 200 with `data` as a file that the browser saves as `name` |

They return an `error`; `*web.HTTPError` holds the `Status` and `Message` of `web.Error`. Any
other error answers 500 and is logged. See [routing](routing.md).

Opening the address of a download always saves the file and never shows it:

- `Data`, `Init<Form>` and `Process<Form>` may return it. From a `Guard`, a `DefaultRoute` or a page
  call it is E-WEB-010, with 500. Never return it from the `Data` of a page with live values or page
  calls: `Data` also runs for the page's live connection, which is then refused with 400.
- Its type comes from the extension of `name`: `.csv`, `.txt`, `.ics`, `.json`, `.pdf`, `.zip`,
  `.xlsx`, `.docx`, `.png`, `.jpg`, `.jpeg`, `.gif` and `.webp` have their own. Any other goes out
  as plain bytes, `.html`, `.svg` and `.js` among them, so that no page can run one as a script.
- `name` is 1 to 255 bytes with no `/`, `\` or control character (E-WEB-008), and `data` at most
  32 MiB (E-WEB-009). Take the extension from your code, never from what people typed.
- On a public page it may be kept by browsers, as the page itself; see [caching](caching.md).

### The sitemap

The `Sitemap` method of the root page's data provider, in `pages/`, lists the public pages for
search engines, which read them at `/sitemap.xml`:

```go
Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error)
```

| Field of `web.SitemapURL` | What it is |
|---|---|
| `Path` | the path of a public page, with an optional query, such as `/en/parishes/alvalade` |
| `LastMod` | when the page last changed; the zero time leaves it out |
| `Alternates` | the same page in other languages, each a `web.SitemapAlternate` with `Lang`, such as `pt`, `en-GB` or `x-default`, and `Path` |
| `Images` | paths of images on the page, at most 1,000, each a public page or a file of the app's assets |

- It returns paths, not addresses: the framework writes each as `web.AbsURL` would, on the host
  the request came to.
- A path that is not of a public page, a language tag that is not one, or more than 1,000 images
  is E-WEB-013; more than 50,000 pages or 52,428,800 bytes of XML is E-WEB-014. Either answers
  500, with no sitemap.
- It runs with no viewer, and with a request that has only the host and the scheme: no query,
  cookie or other header of the visitor.
- Of what it sets on `w`, only `ETag` and `Cache-Control` reach the answer, as on a public page.
- It returns errors as a page's `Data` does; `web.Redirect` and `web.Download` are E-WEB-005 and
  E-WEB-010, with 500.

Another signature, or a `Sitemap` of another page's data provider, is E-GEN-060. See
[A sitemap of public pages](../tasks/sitemap.md).

### The error page

`web.Failure` is what the app's error page, in `errorpage/`, shows. Its template reads it as
`failure`, and its `Data` gets it as `f`:

```go
Data(ctx context.Context, r *web.Request, f web.Failure, data *RouteData) error
```

| Field | What it is |
|---|---|
| `Status` | the status of the answer, from 400 to 599 |
| `Title` | the status in words, such as `Not Found`, or `""` for a status that has none |
| `Message` | the message of `web.Error`, or the framework's own; "Something went wrong." for any other error |
| `Path` | the path the request asked for, decoded, which starts with exactly one `/`. It is text to show: a link made of it leads elsewhere on the site when the path held an escaped `?`, `#` or `%` |

There is no `web.ResponseWriter`: the answer has the status of the error and
`Cache-Control: no-store`. `r` has neither the body nor the form of the request. On a public or
visitors' page, and on a path that matches no page, `auth.Viewer(ctx)` is no one, even for an
employee who is signed in; `auth.Visitor(ctx)` is what the page itself would get. `Path` is data
from the request, so logging it is E-LINT-008. `NewDP()` of the error page takes no `*deps.Deps`,
and `Data` has only the error, the request, the viewer and constants of the app: an import that
reaches the app's data is E-LINT-015. See [routing](routing.md).

### Safe markup

`web.SafeHTML` is markup that `{{$ }}` writes as it is:

| Function | Makes |
|---|---|
| `web.HTMLConst("<strong>")` | markup from a string constant; a variable does not compile |
| `web.EscapeHTML(text)` | markup that shows exactly `text` |
| `web.JoinHTML(a, b, …)` | the markups one after the other |

`h.String()` returns the markup. See [expressions](expressions.md).

### For generated code

`web.New`, `web.Options`, `web.Route`, `web.RouteState`, `web.ErrorPage`, `web.ErrorState`,
`web.Frame`, `web.Access`, `web.Reactive`, `web.Caller`, `web.DecodeArgs`, `web.CheckNoGuard`,
`web.LogError`, `web.CSRFField`, `web.FormField` and `r.CSRFToken()` are used by the code `aicoded
generate` writes. Apps do not call them: `aicoded check` refuses, in hand-written code, a call of
`web.New`, `web.DecodeArgs`, `web.CheckNoGuard`, `web.LogError`, `r.CSRFToken()` and every other
function whose go doc says "Generated code only." (E-LINT-005).

## Package web/form

```go
import "aicoded.dev/framework/web/form"
```

| Type | A field that | Value |
|---|---|---|
| `form.Input[T]` | takes one value | `GetValue() T`, `SetValue(v)`, `GetFormValue()` |
| `form.InputMultiple[T]` | takes several, as checkboxes sharing a name | `GetValue() map[T]struct{}`, `SetValue(m)` |
| `form.Select[T]` | chooses one option | `GetValue() T`, `SetValue(v)`, `SetOptions`, `GetOptions` |
| `form.SelectMultiple[T]` | chooses several | `GetValue() map[T]struct{}`, `SetValue(m)`, `SetOptions`, `GetOptions` |
| `form.Textarea` | holds text | `GetValue() string`, `SetValue(s)` |
| `form.File` | uploads one file | `GetValue() *form.FileHeader` |
| `form.FileMultiple` | uploads several | `GetValue() []*form.FileHeader` |

- `T` is `string`, `bool`, an integer type or a float type.
- Every field has `SetError(msg)`, `HasError()`, `GetError()` and `IsNotNull()`.
- Options are `form.SelectOption[T]{Value, Label, Disabled}` and
  `form.SelectOptionGroup[T]{Label, Disabled, Options}`, both of type
  `form.SelectOptionElement[T]`.
- `form.FileHeader` embeds `*multipart.FileHeader`: `Filename`, `Size`, `Header` and `Open()`.
- `form.BaseFormValues`, which every form's values embed, has `HasError()`, `GetError()`,
  `SetError(msg)` and `IsValidated()`.
- `form.MessageRequiredField` is "This field is required" and `form.MessageInvalidOption`
  "Choose one of the options".

See [forms](forms.md).

## Package web/reactive

```go
import "aicoded.dev/framework/web/reactive"
```

| Type | Use |
|---|---|
| `reactive.NewBroadcast[V]()` | a hub that sends every value to every subscriber |
| `reactive.NewTopic[K, V]()` | a hub that sends a value to the subscribers of one key |

- `b.Publish(v)` and `t.Publish(key, v)` never block.
- `b.Subscribe()` and `t.Subscribe(key)` return a subscription: read `sub.Updates()` in a
  `select` with `ctx.Done()`, and `defer sub.Close()`.
- `b.TotalSubs()`, `t.TotalSubs()` and `t.Len()` count the subscriptions and the keys.

The connection types and frames of the package are used by the generated code and the framework,
and `reactive.Accept`, `reactive.Decode`, `reactive.TextBinding` and `reactive.HTMLBinding` are
for generated code only (E-LINT-005). See [live values](live-values.md).

## Package auth

`auth.Viewer(ctx)` returns the viewer as an `auth.Identity`, with `Subject`, `Name`, `Roles`
and `Groups`, and the methods `HasRole`, `InGroup` and `Authenticated`. It is the zero `Identity` on
public and visitors' pages.

`auth.Visitor(ctx)` returns the visitor signed in to the site as an `auth.SiteVisitor`, with `ID`,
`Name`, `Email`, `EmailVerified` and `Roles`, and the methods `HasRole` and `Authenticated`. It is
the zero `SiteVisitor` when no one is signed in, on an employees' page, and on a public page without
`visitor="optional"`.

`auth.SetVisitorRoles(ctx, visitorID, roles...)` replaces the visitor roles of one visitor. Call it
with the `ctx` of a hook of an employees' page ([E-RUN-027](../errors/E-RUN-027.md)), with roles
that `visitors` in `aicoded.yaml` declares ([E-RUN-028](../errors/E-RUN-028.md)) and the stored `ID`
of a visitor of this app. When no visitor has the ID, such as after the account was deleted, the
error is `auth.ErrNoVisitor` for `errors.Is` ([E-RUN-029](../errors/E-RUN-029.md)).

See [access](access.md).

## See also

- [The request pipeline](request-pipeline.md): when each hook runs.
- `go doc aicoded.dev/framework/web` and the other packages, for every exported name.
