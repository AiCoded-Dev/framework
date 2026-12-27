# The request pipeline: what runs where

A page talks to its server in four ways: the page loads, a form posts, the live connection opens
and a script makes a page call. Each passes the runner first, then the same checks in the same
order. This guide shows what runs for each, and what runs in the browser.

## Before the app

```text
browser ──► company login ──► runner ──► the app's pages
            (aicoded dev's personas on your computer)
```

- The runner forwards each request with a viewer token it signs for this app, valid for at most
  60 seconds. The app answers a request without a valid token with 401 and never runs a hook for
  it. A token sent by the browser never reaches the app as its own.
- In an app with public pages, the runner forwards a request for a public page, for a path that
  matches no page, and for the assets while the public pages are open, with a viewer token that
  names no one: it has no subject, groups or roles and is marked `Anonymous`
  (`viewer.Claims.Anonymous` in `aicoded.dev/framework/runnerproto/viewer`), whether or not the
  browser has a session, and starts no login, but in a preview, which asks everyone to sign in
  first. The app serves such a token only on a public page, where `auth.Viewer(ctx).Authenticated()`
  is false, and answers 401 on every other page and 404 on a path that matches none. On a public
  page the app drops any identity it was given, so even an employee who is signed in reaches it as
  no one. A token that names no one, or a visitor, never calls another app
  ([E-RPC-015](../errors/E-RPC-015.md)).
- A visitor who signed in to the site is known on two kinds of pages only, and an employee on
  neither; see [who the page gets](#who-the-page-gets). The runner itself serves everything below
  `/_aicoded/visitor/`, the login and the sign-out: no request there reaches the app.
- A folder above a page behind sign-in, such as `/admin` above `/admin/users`, is not such a path:
  the runner asks for the sign-in there, since it may be a layout that opens that page. In an app
  with no public page, every path needs the sign-in.
- A form post or a live connection to a public or visitors' page, or to a path that matches no page,
  needs the browser to say it comes from the app's own site: `Sec-Fetch-Site: same-origin`, or,
  without that header, an `Origin` equal to the app's address. The runner refuses any other with 403
  ([E-RUN-020](../errors/E-RUN-020.md)), and marks the one it lets through with the header
  `runnerproto.SameOriginHeader`, `Aicoded-Same-Origin`, set to `runnerproto.SameOriginValue`, `1`.
  It removes that header, and every other header whose name starts with `Aicoded-`, from what the
  browser sent. The app refuses a post or live connection to such a page without the mark (403),
  before it reads the body. `aicoded dev` marks them the same way.
- Only cookies whose name starts with `__Host-`, in exactly that case, reach the app: the runner
  removes every other cookie the browser sends, and its own, whose names start with
  `__Host-aicoded` in any case. It drops each cookie the app sets whose name does not start with
  `__Host-`, or starts with `__Host-aicoded`, and logs the drop ([E-RUN-023](../errors/E-RUN-023.md)).
  It drops every cookie in an interim (1xx) answer too, without a log entry. `aicoded dev` does the
  same.
- Each request is one span, `HTTP <method>` with the attribute `http.path`, and a panic in a
  hook answers 500 and is logged while the app keeps serving.
- Every answer of the pages carries the security headers: the Content-Security-Policy,
  `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`,
  `Cross-Origin-Opener-Policy: same-origin` and `Cross-Origin-Resource-Policy: same-origin`. So do
  downloads, `/robots.txt`, `/favicon.ico` and the error page.
- A public page without `visitor="optional"` may be kept by browsers and other caches as its hooks'
  `ETag` and `Cache-Control` say. Every other page, and every redirect, error page, answer to a
  `POST` and answer that sets a cookie, carries `Cache-Control: no-store` and no `ETag`,
  `Last-Modified` or `Expires`. The app sets this, and the runner enforces it. In a preview the
  runner marks a public page `private`, for the browser alone. See [caching](caching.md).
- A page, a download of text and the app's error page go out gzipped when the browser accepts it and
  no other site could learn from its length; every one of them carries `Vary: Accept-Encoding`. See
  [caching](caching.md).

## Who the page gets

| Page | Who opens it | `auth.Viewer(ctx)` | `auth.Visitor(ctx)` |
|---|---|---|---|
| employees' page, such as `role="staff"` or `role="*"` | an employee signed in with the company login | the employee | no one |
| visitors' page, `role="visitor"` | a visitor signed in to the site | no one | the visitor |
| public page with `visitor="optional"` | anyone | no one | the visitor, or no one when none is signed in |
| public page | anyone | no one | no one |

The page decides, not the browser: with an employee and a visitor signed in to one browser, each
page gets its own. The layouts above a page run in the same request, so they get the same. In a
preview everyone signs in with the company login first, and the page still gets what the table says.

A request for a visitors' page passes these steps:

```text
GET /requests/7
  runner: are the app's public pages open?                              403, E-RUN-019
  runner: is a visitor signed in?          GET: to the login, then back  303; otherwise 401
  runner: does the visitor have a role the page asks for?               403, E-RUN-031
  runner: a post or live connection from the app's own site?            403, E-RUN-020
  app: a visitor's token? A viewer's, or one that names no one, is not   401
  app: the steps below, with the visitor; the access rules check the
       visitor roles again                                              403
```

## Loading a page

```text
GET /users/alice/info
  match the path: /, /users, /users/s_login, /users/s_login/info       404 if none
  access rules of every page on the path, root first                    403
  Guard of every page on the path that has one, root first              its error
  a layout opened itself: DefaultRoute, then redirect                   302, or 404
  Init<Form> of the forms of the layouts and the page
  Data of each layout and of the page, root first                       its error
  a hook returned web.Download: the file, in place of the page          200, or 304
  a public page whose ETag the browser already has                      304
  render into a buffer, root layout first, each page inside the one above
  200 text/html
```

A gate on the path runs its access rule and `Guard` here, but not its forms or `Data`: those
belong to its own page. Each page has its own `RouteData`; a layout never sees the page's
values, or the page the layout's.

`Init<Form>`, `Process<Form>` and `Data` may end the request with a file, `web.Download`: the hooks
after it do not run, and nothing renders. The access rules and `Guard`s have run by then, so whoever
they refuse never gets the file.

## When a page ends with an error

```text
a check, a hook or the render ended the request with an error
  the app has an errorpage/?                         if not, the framework's error page
  Data of errorpage/, then its template               2 seconds together
  it failed or took longer?                          the framework's error page, and E-WEB-011 logged
  send it with the status of the error and Cache-Control: no-store
```

- It shows for a path that matches no page, 401, 403, 405 and 413, for what `web.Error`,
  `web.NotFound` and `web.Forbidden` say, and for 500, also after a panic. A redirect is no error.
- It does not show for assets, live connections and page calls, nor for the pages of the runner
  itself, such as E-RUN-019, E-RUN-022 or "the app is starting".
- Its `Data` gets the request without its body and form. There is no viewer on a public or visitors'
  page and on a path that matches no page; on any other page it is the signed-in one, also after a
  403. A signed-in visitor is there only where the page itself would get one.
- No layout is around it, since a layout's `Data` may be what failed.
- Its `Data` cannot reach the app's data: no database, file store, setting, secret, mail, outside
  service or other app (E-LINT-015). It works with the error, the request, the viewer and constants
  of the app. Its `ctx` ends after the 2 seconds; work that ignores it goes on after the answer, once
  for every request that fails.

## Posting a form

```text
POST /contact
  match the path                                                         404
  from another site?                                                     403
  access rules, then Guards                                              403 or their error
  read the body: at most 32 MiB                                          413, 400
  check the form token                                                   403
  Init<Form> of every form of the layouts and the page
  read the posted form's fields; required, types and options
  Process<Form> of the posted form, only when every field is valid       its error, redirect or file
  Data of each layout and of the page
  render: the page again, with the values and errors                     200
```

A `POST` to a layout itself answers 405. See [forms](forms.md).

On a public page a `POST` is refused unless it comes from the app's own site and carries the
runner's same-origin mark (403), before the body is read. The access rules admit anyone, and
there is no form token to check: the mark stands in for it. The runner also limits the body of a
public request, and the posts of each client and of the app
([E-RUN-022](../errors/E-RUN-022.md)); see [access](access.md).

A `POST` to a visitors' page needs the mark too, and also the form token, which is made for the
visitor. A page with `visitor="optional"` checks the token when a visitor is signed in. The same
limits hold on both.

## The live connection

A page with live values or page calls opens one WebSocket at its address plus `/__ws`, with the
page's query:

```text
GET /home/__ws   (Upgrade: websocket)
  match the path                                                         404
  from another site, or from an opaque origin?                           403
  access rules, then Guards                                              403 or their error
  Data of each layout and of the page                                    its error
  more than 8 open for this signed-in viewer or visitor?                 429
  upgrade; send every live value
  Subscribe of each page with live values, each on its own goroutine
  until the page closes, a hook fails, or 10 minutes pass
```

On a public or visitors' page the connection also needs the runner's same-origin mark (403), and the
runner bounds the live connections and messages of each client. With no one signed in, the app does
not count it against the 8. The runner closes a visitor's connections when the visitor signs out or
their roles change.

Over it:

| From | Frame | When |
|---|---|---|
| server | `init` | the current value of every live part, once per connection |
| server | `patch` | a live part changed |
| page | `write` | an input with `ssr:bind` or `ssr.set` wrote a value |
| server | `ack` or `err` | `Validate<Name>` accepted or refused it |
| page | `call` | `ssr.call` ran a page call |
| server | `result` or `fail` | the call's result or its error |

The frames are the framework's own and may change with it; use the `ssr` object, never the
frames. See [live values](live-values.md).

## A page call

```text
call "star" over the live connection
  more than 4 calls of this page at once?                                429
  access rules, then Guards, of every page on the path                   403 or their error
  decode the arguments into the call's in type                           400
  Call<Name>, at most 30 seconds                                          its error, 504
  send the result as JSON
```

`Data` does not run for a call. See [page calls](page-calls.md).

## Assets

Scripts, styles and images are served at `/_aicoded/assets/` to every viewer the runner lets in,
with no access rule of a page: they are the same for everyone and hold no data. In an app with
public pages the runner lets anyone fetch them while the public pages are open, those of the
pages for signed-in people included. Browsers keep them; for a signed-in viewer, and in a preview,
the runner marks them `private`, so that no other cache does. See [assets](assets.md).

`/robots.txt` and `/favicon.ico` are answered before any page is matched, when the app has the file,
to the same people as the assets: anyone while the public pages of the app are open, and signed-in
viewers in an app with none. Without the file, the app answers the two paths like any other.

## What runs where

| | On the server | In the browser |
|---|---|---|
| rendering HTML | always | never; a live update is text or markup the server rendered |
| routing | every request | none; links load pages |
| access | access rules and `Guard`s, for every request, connection and call | nothing to trust |
| checking input | `required`, types, options, `Process`, `Validate`, `Call` | optional, for the viewer's comfort |
| live values | in the connection, while the page is open | the last text shown |
| business logic | the data providers and `deps` | none needed |

## See also

- [Access](access.md): the checks in detail.
- [Routing](routing.md): errors and redirects.
- [Let browsers keep public pages](caching.md): `ETag`, `max-age` and compression.
- [Overview](overview.md): how the parts of an app fit together.
