# Routing: folders, layouts, gates and parameters

The addresses of an app are the folders under `pages/`: there is no route table. A folder can
capture part of the URL, a page with pages below it is their layout or their gate, and a hook
ends a request with an error page, a redirect or a file by returning it as an error.

## Folders are pages

A folder that holds an `index.html` is a page at its path:

```text
pages/index.html                         /
pages/home/index.html                    /home
pages/users/index.html                   /users
pages/users/add/index.html               /users/add
pages/users/s_login/index.html           /users/<login>
pages/users/s_login/info/index.html      /users/<login>/info
```

- A trailing slash is ignored: `/users/` is `/users`. A path with an empty part, such as
  `/users//add`, and a path that matches no page answer 404.
- In an app with [public pages](access.md), a path that matches no page answers 404 to anyone, with
  no sign-in, unless it fits a page behind sign-in but for its parameter, such as `/notes/abc` for
  `notes/n_id`: that leads to the sign-in first. In any other app every path leads to the sign-in
  first, and then to the 404.
- Pages take `GET`, `HEAD` and `POST`. Any other method answers 405.
- `/robots.txt` and `/favicon.ico` are files, not pages: the app serves `pages/robots.txt` and
  `pages/favicon.ico` there when it has them, before any page; see [assets](assets.md).
- `/sitemap.xml` is the sitemap when the root page's data provider has a `Sitemap` method. It wins
  over a parameter folder at the root, such as `pages/s_lang/`, and no page answers below it:
  `/sitemap.xml/x` is 404. It takes `GET` and `HEAD`, and 405 for any other method. See
  [A sitemap of public pages](../tasks/sitemap.md).

## Parameters

A folder named `s_<name>` takes any one part of the URL as the string parameter `<name>`, and a
folder named `n_<name>` takes only a whole number of digits that fits an `int64`; a part that is
not one answers 404.

```go
login := r.URLParam("login")  // from s_login
id := r.URLParamInt("id")     // from n_id, as an int64
```

- A fixed folder wins over a parameter: with `users/add/` and `users/s_login/`, `/users/add` is
  the add page. A user with the login `add` could never be opened, so refuse such names.
- A folder holds at most one parameter folder (E-GEN-041). A page that needs another one goes
  under a fixed folder, such as `notes/n_id` and `notes/by-slug/s_slug`.
- Every hook of every page on the path sees all the parameters of the URL: the layout
  `pages/users/` reads `login` to mark the open user in its list.
- A page with a parameter shows one record of many, so it says whose records it shows, with
  `guard="true"` or `shared="true"` on its `<ssr:access>` or on that of a template between it and
  its deepest parameter folder (E-GEN-054); see [access](access.md).
- `URLParam` returns `""` and `URLParamInt` returns 0 for a name the path does not have.

## Layouts

A layout has `<ssr:content/>` where the page below it is shown:

```html
<!-- pages/index.html -->
<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><ssr:access role="*"/><title>People</title><ssr:assets/></head>
<body>
<nav>…</nav>
<main><ssr:content default="home"/></main>
</body>
</html>
```

- Each layout and the page have their own `RouteData` and data provider; they never share
  variables. Layouts nest: `/users/alice/info` is the info page inside the user's card, inside the
  users list, inside the root layout.
- Opening a layout itself redirects (302) to its default page. `default` names a page below the
  layout by its folders, relative to the layout, such as `default="info"` in
  `pages/users/s_login/` (E-GEN-049). It cannot name a parameter folder, whose value is not known
  when the pages are generated.
- To choose the page when the request comes, leave `default` out and return the page from the
  data provider's `DefaultRoute`. Its result is joined to the layout's path, and `""` answers
  404:

<!-- code: examples/people/pages/users/dataprovider.go DP.DefaultRoute -->
```go
// DefaultRoute opens the first user.
func (p *DP) DefaultRoute(ctx context.Context, _ *web.Request) (string, error) {
	users, err := p.d.Users(ctx)
	if err != nil || len(users) == 0 {
		return "", err
	}
	return users[0].Login, nil
}
```

- In a layout without `default`, the stub `DefaultRoute` that `aicoded generate` writes returns
  `""`, so opening the layout answers 404 until you write it.
- A POST to a layout answers 405: forms belong to the pages shown inside it.

## Gates

A page with pages below it and no `<ssr:content/>` is a gate. Its access rule and `Guard` apply
to every page below it, but its forms, `Data`, live values, calls, markup, scripts and styles
stay on its own page, which opening it shows. A list at `/notes`, with each note at
`/notes/42`, is a gate with a page below it:

```text
pages/notes/index.html        /notes       the list; its Guard covers every note
pages/notes/n_id/index.html   /notes/42    one note, which writes its own document
```

A page below a gate is not shown inside it, so it writes its whole document, `<!doctype html>`,
`<html>` and a `<head>` with `<ssr:assets/>`, unless a layout above the gate does. The root page
follows the same rule: when it is a gate, every page below it writes its whole document.

## Errors

A hook ends the request by returning an error:

| Return | Answer |
|---|---|
| `web.NotFound()` | 404 "This page does not exist." |
| `web.Forbidden()` | 403 "You do not have access to this page." |
| `web.Error(status, message)` | `status`, from 400 to 599, with `message` shown to the viewer |
| `web.Redirect(path)` | 303 to `path` |
| `web.Download(name, data)` | 200 with `data` as a file that the browser saves as `name` |
| any other error | 500 "Something went wrong.", and the error is logged |

- `Data`, `Init<Form>` and `Process<Form>` may return `web.Download`. From a `Guard`, a
  `DefaultRoute` or a page call it is E-WEB-010, with 500: see [Offer a CSV
  download](../tasks/offer-a-csv-download.md).
- Never put internal details in the message of `web.Error`. A status outside 400 to 599 is
  logged as E-WEB-004 and answers 500.
- A page that is not public answers a request without a viewer with 401 "Sign in through the company
  login." The runner sends no such request, except for a layout with no rule of its own that has only
  public pages below it; see [access](access.md).

### The error page

Without one of your own, the error page is the framework's: a short HTML page with the status and
the message, escaped. To show your own, make the folder `errorpage/` next to `pages/`, with an
`index.html` that writes the whole document, and run `aicoded generate`:

```html
<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>{{ failure.Title }}</title><ssr:assets/></head>
<body>
<h1>{{ failure.Title }}</h1>
<p>{{ failure.Message }}</p>
</body>
</html>
```

- `failure` is the error, a `web.Failure`: `Status`, such as 404; `Title`, the status in words, such
  as `Not Found`; `Message`, as in the table above; and `Path`, the path that was asked for.
- It shows for every error of a page: a path that matches no page, a viewer the access rules or a
  `Guard` refuse, a form that is refused, an error of a hook, and a panic. The status stays that of
  the error.
- It does not show for assets, live connections and page calls, nor for what the runner answers
  itself, such as 429 over a limit, or 403 while public pages are closed (E-RUN-019).
- `Data` in `errorpage/dataprovider.go` and the template have 2 seconds together. When they fail or
  take longer, the framework's error page shows instead, with the same status, and E-WEB-011 is in
  the log.
- Everyone may get it, so show nothing on it that not everyone may see, as on a public layout. It
  cannot reach the app's data: its `NewDP()` takes no `*deps.Deps`, and its folder imports neither
  `database/sql` nor a building block other than `web`, `auth` and `telemetry`, also not through a
  package of the app (E-LINT-015). A value of its own comes from the error, the request, the viewer
  or a constant of the app.

[Make your own error page](../tasks/own-error-page.md) shows the steps and the code.

## Redirects

`web.Redirect("/users/" + login)` answers 303, so a form that redirects after it succeeds is not
sent again when the viewer reloads. The target must be a path on this site that starts with a
single `/` (E-WEB-002): a full URL or a path starting with `//` is refused, logged and answered
with 500, so a page can never send viewers to another site.

## Serving the pages

`main` hands the generated handler to `app.Main`:

```go
app.Main(app.Options{Handler: pages.NewHandler(d)})
```

The pages handler answers only requests that come through the app's runner (E-WEB-001). Only
the generated pages handler checks access rules, `Guard`s and form tokens and sets the security
headers, so `aicoded check` refuses any other `Handler`, such as a raw mux or a wrapped handler
(E-LINT-004). A page
that needs data from the browser without a reload uses a page call rather than a separate API;
see [page calls](page-calls.md). An app with no pages passes only `RPC`; see
[calls between apps](calls-between-apps.md).

## See also

- [Access](access.md): rules and Guards on the path.
- [The request pipeline](request-pipeline.md): what runs, in which order.
- [people/pages/users](../../examples/people/pages/users): a layout with a parameter folder and
  `DefaultRoute`.
- [Add a page](../tasks/add-page.md): a folder, a template, an access rule and `Data`.
- [Make your own error page](../tasks/own-error-page.md): the folder `errorpage/`.
- [Offer a CSV download](../tasks/offer-a-csv-download.md): a page that answers with a file.
- [A sitemap of public pages](../tasks/sitemap.md): `/sitemap.xml`, from the root page's data
  provider.
