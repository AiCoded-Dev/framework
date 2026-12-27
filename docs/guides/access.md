# Access: rules, Guards and the order of checks

Every page is closed until an access rule on its path opens it. Access rules check the viewer's
roles; a Guard checks what only the data can tell, such as who owns a record. Both run, root
first, before anything else a page does. A page with an id in its URL also says whose records it
shows, a public page is open to anyone on the internet, and a visitors' page to anyone who signs in
to the site.

## Access rules

```html
<ssr:access role="staff"/>
<ssr:access role="staff,hr"/>
<ssr:access role="*"/>
<ssr:access role="staff" guard="true"/>
<ssr:access role="staff" shared="true"/>
<ssr:access role="public"/>
<ssr:access role="visitor"/>
```

- `role` lists roles separated by commas, and a list admits anyone with one of its roles. A
  role is lower-case letters, digits and `-`, starting with a letter, at most 63 characters.
- `role="*"` admits every viewer the company login lets into the app. It stands alone.
- `role="public"` opens the page to anyone on the internet, without signing in. It stands alone
  too; see [public pages](#public-pages). `public` is reserved: it is never a role of the company
  login, so an app that named a role `public` renames it before it publishes again
  ([E-MAN-028](../errors/E-MAN-028.md)).
- `role="visitor"` opens the page to visitors who signed in to the site, and to no employee. It
  stands alone and is reserved too; see [visitors' pages](#visitors-pages).
- A template has at most one `<ssr:access>`, and it cannot be inside `ssr:if`, `ssr:for` or
  `<ssr:form>`: the rule always applies (E-GEN-031).
- The rule can sit in the page's own template or in any template above it, and every rule on
  the path applies: the viewer needs a role from each. In the people example the root admits
  `*`, `pages/users/` asks for `staff` and `pages/users/add/` for `hr`, so adding a user takes
  both `staff` and `hr`.
- To require two roles, put them on templates at different levels of the path, as the people
  example does. A rule that adds nothing to a rule above it is refused by `aicoded generate`
  (E-GEN-053): a list of two or more different roles that includes every role of the rule
  above, such as `role="staff,hr"` below `role="staff"`, which admits every member of `staff`;
  and `role="*"` without `guard="true"` or `shared="true"` below a rule that is not `*`, which
  does not open the page to every viewer. A single role repeated from above, such as `role="staff"` below
  `role="staff"`, is allowed, and so are `role="*"` below `role="*"` and a single role or `*`
  with `guard="true"` or `shared="true"`.
- A page with no rule on its path is refused by `aicoded generate` (E-GEN-030). Pages are closed
  by default: a page nobody may open is safer than one everybody may open by mistake.

`aicoded generate` writes every page's rules into the `access` section of
[the permission list](permission-list.md), so security sees who may open what.

## The viewer

`auth.Viewer(ctx)` returns the viewer of the request: the person the company login verified,
or, on your computer, the persona you chose.

| Field or method | What it is |
|---|---|
| `Subject` | the stable id of the person; compare it to decide ownership |
| `Name` | the name to show |
| `Roles`, `HasRole("hr")` | the roles that access rules check |
| `Groups`, `InGroup("lisbon")` | the groups the person is in |
| `Authenticated()` | false for the zero viewer, which a context outside a request, a public page and a visitors' page have |

Decide ownership by `Subject`, never by `Name`, which two people can share. `Subject` is at most
512 bytes: the app refuses a viewer token with an empty or a longer one. Store it in a column that
holds it whole and compares it exactly, byte for byte: `VARCHAR(512) COLLATE utf8mb4_0900_bin`.

On the platform, `Subject` is `<iss>|<sub>`: the issuer of the company login and the person's
id there, such as `https://login.microsoftonline.com/<tenant>/v2.0|AAAAAAAAAAAAAAAAAAAAAIkzqFVr`.
It stays the same on every visit, and no two people, or two company logins, share one. Keep it
as it is, as text: never parse it or build it from parts. `Name` is the name the company login
shows. `Roles` and `Groups` both hold the names of the organisation's group map that the person
is in, of those the app's audience and access rules use: a role `hr` is membership of the group
map's `hr`, which the permission list writes as `group:hr`. They are checked again every 15
minutes; see [app types](app-types.md). On your computer, `Subject` is the persona's name.

## Guards

`guard="true"` declares the page's `Guard`, which `aicoded generate` adds to its data provider:

```go
Guard(ctx context.Context, r *web.Request) error
```

- It runs after the access rules of every page on the path, root first, and before the forms,
  `Data` and the render of the page. It also runs before the page's live connection opens and
  before every page call.
- A Guard on a layout or a gate covers every page below it.
- It returns `nil` to let the viewer in, or an error that ends the request: `web.Forbidden()`
  (403), or `web.NotFound()` (404) to hide that the record exists.
- The stub `aicoded generate` writes refuses every viewer with `web.Forbidden()` until you write
  the check.
- A `Guard` method on a page whose `<ssr:access>` has no `guard="true"` would never run, so
  `aicoded generate` refuses it (E-GEN-032), and so does the app when it starts (E-WEB-007).

The contacts tab of the people example lets a viewer see their own contacts, and a viewer with
`hr` anyone's:

<!-- code: examples/people/pages/users/s_login/contacts/dataprovider.go DP.Guard -->
```go
// Guard lets a viewer see their own contacts, and a viewer with the hr role anyone's. The
// contacts app checks the same rule again when it serves the call.
func (p *DP) Guard(ctx context.Context, r *web.Request) error {
	viewer := auth.Viewer(ctx)
	if !viewer.Authenticated() || (viewer.Subject != r.URLParam("login") && !viewer.HasRole("hr")) {
		return web.Forbidden()
	}
	return nil
}
```

When the data lives in another app, that app checks the same rule again, since it holds the
data and cannot trust its caller to have checked; see [calls between apps](calls-between-apps.md).

## Whose records a page shows

A page with a parameter in its URL, such as `/users/{login}` from the folder
`pages/users/s_login/`, shows one record of many, so it says who may see which record. Every
template at or below a parameter folder, page or layout, needs a declaration on its own
`<ssr:access>` or on that of a template between it and its deepest parameter folder, and
`aicoded generate` refuses a template without one (E-GEN-054):

- `guard="true"` when a viewer may see only some of the records, such as their own: the page's
  `Guard` checks the viewer against the record the URL names, as above;
- `shared="true"` when everyone the access rules admit may see every record, such as a staff
  directory that every member of `staff` reads.

A declaration on a layout covers the pages below it, and `guard="true"` below `shared="true"`
narrows it. In the people example every member of `staff` sees every profile, so the user card,
a layout, declares `shared="true"`, which its info tab inherits; the contacts tab keeps its own
`Guard`:

```html
<!-- pages/users/s_login/index.html -->
<ssr:access role="staff" shared="true"/>
<!-- pages/users/s_login/contacts/index.html -->
<ssr:access role="staff" guard="true"/>
```

- Only a declaration from the deepest parameter folder down counts, since that parameter names
  the record the page shows. A `Guard` on `pages/users/` runs for `/users/{login}` too, but does
  not say whose profile the card shows.
- `shared="true"`, whose only value is `"true"`, is refused next to `guard="true"`, on a template
  whose URL has no parameter, and below a template with `guard="true"`, whose `Guard` still
  decides who sees each record (E-GEN-055).
- `role="*" shared="true"` keeps the rules above as they are, as `role="*" guard="true"` does.

The [permission list](permission-list.md) records `shared: true` for each page that shows every
record to everyone its rules admit, and `guard: true` for each page a `Guard` checks, so security
sees which is which. The simulated attacks of the delivery pipeline test each guarded page with
another viewer, who did not enter the record and holds only the roles that the access rules ask
for up to the page that declares the `Guard`: see [simulated attacks](simulated-attacks.md).

## Public pages

A public page is open to anyone on the internet, who need not sign in: a sign-up or booking form,
a price list, an event page. The rest of the app stays behind the company login, so an app may
have public pages and an admin area for its staff.

```html
<!-- pages/index.html: the layout of every page -->
<ssr:access role="public"/>
<!-- pages/signup/index.html: the sign-up form -->
<ssr:access role="public"/>
<!-- pages/admin/index.html: the list of sign-ups, for organisers only -->
<ssr:access role="organisers"/>
```

- The page's own template says `role="public"`, alone: no other role, no `*`, no `guard="true"`
  or `shared="true"` (E-GEN-056), and no `Guard` method (E-GEN-032). The visitor is no one a
  `Guard` could check, and sees every record of the page: a public page with an id in its URL,
  such as `/events/{id}`, shows every event to anyone, with no `shared="true"`.
- Every rule above it on the path is `role="public"` too, or the page is not public and
  `aicoded generate` refuses it (E-GEN-057). Templates above it with no `<ssr:access>` are
  allowed. A public layout may sit above pages that are not public, as the root layout above the
  admin area does, but not the other way round.
- Each public page says `role="public"` itself. A page with no rule of its own below a public
  layout is not public: it is open to every viewer the company login lets in, as with
  `role="*"`.
- The permission list says `public: true` under `audience` (E-MAN-028), and `internal` names the
  company's people who use the other pages (E-MAN-033); see
  [the permission list](permission-list.md). On the platform the app's type is one that allows
  public pages, such as *Public site*, and every page that becomes public needs an approval card
  ([E-GATE-051](../errors/E-GATE-051.md)); see [app types](app-types.md).
- A layout above public pages says `role="public"` too if people open its own address, as they do
  with `/` when it leads to a default page. With no rule of its own, and only public pages below it,
  it answers 401 to everyone, the staff too, when it is opened itself.

In an app with public pages, a path that matches no page answers 404 to anyone, with no sign-in but
in a preview, where every path asks for it first. An address of a page behind sign-in, or of a
folder above one, leads to the sign-in, and so does one that fits such a page but for its parameter,
such as `/notes/abc` where the id is a number. So anyone can tell by trying which addresses behind
sign-in exist, though not open them: put nothing secret in the name of a folder.

On a public page the app never learns who the visitor is, even an employee who is signed in:
`auth.Viewer(ctx)` returns the zero viewer, with `Authenticated()` false, an empty `Subject` and
no roles or groups. A record written there has no owner. Only a page with `visitor="optional"`
learns of a visitor who signed in to the site; see [visitors' pages](#visitors-pages). So:

- Check `Authenticated()` before using `Subject` anywhere, since an empty `Subject` matches
  every record that has no owner, in a comparison and in a query such as
  `UPDATE … WHERE id = ? AND author = ?` alike. Return when `!viewer.Authenticated()` before
  `Subject` goes into SQL, a call or a variable; a comparison alone may allow with
  `viewer.Authenticated() && viewer.Subject == owner`, or refuse with
  `!viewer.Authenticated() || viewer.Subject != owner`. `aicoded check` refuses a use of
  `Subject` without it (E-LINT-014).
- A public layout runs on every page below it. On a public page it runs with no viewer; on the
  admin page below it, with the signed-in employee. Its `Data` must show nothing it would not
  show to anyone: no names, no records, no counts from the database and nothing of the viewer.
  Put staff data only in pages and layouts that are not public.
- Scripts, styles and images, at `/_aicoded/assets/`, are readable by anyone in an app with public
  pages while they are open, those of the admin pages included. They hold no data; keep it so, and
  pass data to scripts with `<ssr:json>` on a page that may show it. The same people read
  `/robots.txt` and `/favicon.ico`, the app's `pages/robots.txt` and `pages/favicon.ico`: they make
  no page public and need no approval card. `robots.txt` only asks crawlers to stay away; it
  protects nothing. See [assets](assets.md).
- The sitemap, `/sitemap.xml`, which the `Sitemap` method of the root page's data provider writes,
  is open to anyone on the internet as a public page is: `aicoded generate` writes it as public in
  the permission list, and the release that adds it needs an approval card. It lists only public
  pages: a path of any other is refused with E-WEB-013, and the whole sitemap with it. Its hook runs
  with no viewer, also for an employee who is signed in. A sitemap protects nothing and hides
  nothing: who may open a page is for its access rule to say. See
  [A sitemap of public pages](../tasks/sitemap.md).
- The app's error page, in `errorpage/`, shows to anyone who gets an error, so the same holds for it
  as for a public layout: show nothing on it that not everyone may see. No access rule or approval
  card covers it, so it cannot reach the app's database, files, settings or any other data
  (E-LINT-015). On a public page, and on a path that matches no page, it has no viewer; after a 403
  on a page behind sign-in, `auth.Viewer(ctx)` is the employee who was refused.
- A page that answers with a file, `web.Download`, is a page like any other: its access rules and
  `Guard`s decide who gets the file, and a new one that is public needs an approval card.

A form on a public page has no form token, since there is no one to bind it to. The runner
lets a form post, or the live connection, of a public page through only when the browser says it
comes from the app's own site, and marks it so for the app; the app refuses a post or live
connection on a public page without that mark (403). A form on another site that posts to a
public page is refused ([E-RUN-020](../errors/E-RUN-020.md)). See
[the request pipeline](request-pipeline.md).

The runner, not the app, bounds what anyone on the internet can do, with numbers its app type
sets. The *Public site* type allows, for each client address, 120 requests and 10 form posts a
minute, 4 live connections and 60 live messages a minute, and a body of at most 1 MiB; and for
the app, 1000 public form posts an hour. A client over a limit gets 429, and a body over the
limit 413 ([E-RUN-022](../errors/E-RUN-022.md)). Once the app's hourly
posts are used up, its public forms refuse everyone for the rest of the hour, so one visitor can
close a form for everyone. For the whole app, whoever starts the work, it allows 500 mails,
1000 calls to outside services, 200 file writes and 500 MiB written an hour, and files of at
most 10 MiB: a call or a write over them fails with E-RUN-022. When the mail runs out, the app's
mail stops until its owner resumes it in the console ([E-MAIL-015](../errors/E-MAIL-015.md)).
The runner counts each client by its address, a whole IPv6 /64 as one, and on its own: In your
own cloud, with several servers, the limits are up to that many times higher.

While the organisation's security admin has turned public pages off, and while the runner has
lost contact with the platform for more than 5 minutes, a public page answers 403 to everyone
([E-RUN-019](../errors/E-RUN-019.md)), and so does a path that matches no page. The page is no longer
served, but a copy that a visitor's browser or another cache kept lasts as long as the app allowed;
see [caching](caching.md). A request that reaches the runner without the visitor's address is refused
([E-RUN-021](../errors/E-RUN-021.md)).

Never put what a visitor of a public page types or is, such as a name, an email address or a search
text, in a URL, neither in the path nor in the query: not in a link, a redirect or a form that
sends with `GET`. Hosted by us, the hosting in front of the runner keeps the URL of each request
with its query, the visitor's IP address and the `Referer`, with no time limit. The fields of a form
that posts are not in the URL. The same is kept of requests to pages behind sign-in, so in their
URLs prefer a record's id to a person's name or email address.

An app with public pages also may not:

- call other apps, or be called by them (E-MAN-032, E-RPC-015);
- read an outside source, a `connector:` in `data` (E-MAN-031);
- let outside people sign in, an `external` audience (E-MAN-030);
- mail domains outside the organisation's own: the security checks make such a release
  *Not allowed* ([E-REL-045](../errors/E-REL-045.md)).

On your computer, `aicoded dev` serves a public page to anyone whichever persona you chose, and
its persona `anonymous` has not signed in; see [aicoded dev](dev.md).

## Visitors' pages

A visitor is a person from outside who signs in to the site itself, for example with a Google
account, to come back to their own data: the state of a request, a booking, an order. Anyone on the
internet with such an account may become a visitor. `visitors` in the permission list turns visitor
login on; see "Visitor login" in [the permission list](permission-list.md).

An employee is not a visitor, and signs in separately: the company login opens no visitors' page,
and visitor login no employees' page, also in one browser with both.

```html
<!-- any signed-in visitor -->
<ssr:access role="visitor"/>
<!-- the same, and the page's Guard decides who sees each record -->
<ssr:access role="visitor" guard="true"/>
<!-- a signed-in visitor with the visitor role priority -->
<ssr:access role="visitor" visitor-role="priority"/>
<!-- anyone; the page may greet a signed-in visitor -->
<ssr:access role="public" visitor="optional"/>
```

- `role="visitor"` stands alone in `role`. `visitor-role` lists visitor roles separated by commas
  and admits a visitor with one of them; `visitor="optional"` goes only with `role="public"`
  ([E-GEN-061](../errors/E-GEN-061.md)).
- Only `role="public"` and `role="visitor"` may stand above a visitors' page, and no employees'
  page below `role="visitor"` ([E-GEN-062](../errors/E-GEN-062.md)). A page with no rule of its own
  below `role="visitor"` is a visitors' page.
- A visitors' page with an id in its URL has `guard="true"` or `shared="true"`, as an employees'
  page has (E-GEN-054). `shared="true"` shows every record to anyone who signs in.
- `visitor="optional"` stands on the page itself, never on a layout with pages below it
  ([E-GEN-063](../errors/E-GEN-063.md)), and holds for the whole request, the layouts above
  included. It keeps the page out of every cache: use it only where the page shows something about
  the visitor. See [caching](caching.md).
- A public layout above a visitors' page runs with the visitor there, and with no one above a plain
  public page.
- `visitor` is reserved: an app that named a role of its employees `visitor` gives it another name,
  also in the company login, before it publishes again ([E-MAN-039](../errors/E-MAN-039.md)).

### Who the visitor is

`auth.Visitor(ctx)` returns the signed-in visitor, an `auth.SiteVisitor`:

| Field or method | What it is |
|---|---|
| `ID` | the stable id of the visitor's account in this app, such as `vis_…`, at most 80 bytes; the only key of their records |
| `Name` | the name to show, or empty |
| `Email` | the address their login provider gives, or empty |
| `EmailVerified` | whether the provider vouches that the address is the visitor's |
| `Roles`, `HasRole("priority")` | their visitor roles, which the app gave them |
| `Authenticated()` | false when no visitor is signed in |

On a visitors' page and on a public page `auth.Viewer(ctx)` is the zero viewer, and on an employees'
page and a plain public page `auth.Visitor(ctx)` is the zero visitor. So:

- Store `ID` as the owner of a visitor's records and compare it in the page's `Guard`, after
  `Authenticated()` (E-LINT-014), in a column such as `VARCHAR(80) COLLATE utf8mb4_0900_bin`:

  <!-- code: examples/repair-requests/deps/requests.go CanOpen -->
  ```go
  // CanOpen reports whether visitor may open r: they sent it.
  func CanOpen(visitor auth.SiteVisitor, r Request) bool {
  	return visitor.Authenticated() && visitor.ID == r.Visitor
  }
  ```

- Never find a record by a visitor's email, and never put a unique key on it. An address may be
  empty, may be someone else's while `EmailVerified` is false, and changes with the account. With a
  unique key, `INSERT … ON DUPLICATE KEY UPDATE` changes the record of whoever had the address
  first. When you keep one row for each visitor, its key is the visitor's `ID`.
- Check `EmailVerified` before the address decides anything, such as whether an invitation is meant
  for this visitor. To store the address, store `EmailVerified` with it. `aicoded check` refuses
  other uses ([E-LINT-016](../errors/E-LINT-016.md)). With Google, it is true for an address at
  `gmail.com` and for an account that an organisation manages, and false for any other address.
- An `ID` belongs to one app and to production or a preview. A person who signs in to two apps has
  two ids, and one who signs in to the app and to its preview too, so never carry an id from one to
  the other. The accounts of a preview are gone when it ends.
- `Name` and `Email` are what they were when the visitor last signed in, and a copy in the app's
  database is older still.

### Signing in and out

The app has no login code. The site links to the login, with the page to come back to in `return`,
and signs out with a form:

```html
<a href="/_aicoded/visitor/login?return=/requests">Sign in</a>
<form method="post" action="/_aicoded/visitor/logout"><button>Sign out</button></form>
```

`return` is a path of the site; anything else leads to `/`. The form is a plain `<form>`, not an
`<ssr:form>`. A visitor who opens a visitors' page before signing in is sent to the login and then
back to the page; a form post or a live connection answers 401 instead. A page that shows either the
link or the button knows which with `visitor="optional"`:

<!-- code: examples/repair-requests/pages/dataprovider.go DP.Data -->
```go
// Data says who the visitor is. With no one signed in, also for an employee, it stays empty.
func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
	visitor := auth.Visitor(ctx)
	data.SignedIn = visitor.Authenticated()
	data.Name = visitor.Name
	data.Priority = visitor.HasRole(deps.Priority)
	return nil
}
```

### Visitor roles

A visitor role, such as `priority`, opens some visitors' pages to some visitors. It is never a role
of the company login. Name it in `roles` under `visitors`, and ask for it with `visitor-role` or
`HasRole`. A signed-in visitor without the role gets 403
([E-RUN-031](../errors/E-RUN-031.md)), not the login.

The app gives roles with `auth.SetVisitorRoles(ctx, visitorID, roles...)`, only while it serves an
employees' page. The runner checks that the call carries a token it issued to this app for an
employee's request in the last 10 minutes, and refuses any other, such as a visitor's
([E-RUN-027](../errors/E-RUN-027.md)):

<!-- code: examples/repair-requests/pages/admin/dataprovider.go DP.ProcessPriority -->
```go
// ProcessPriority replaces the roles of the chosen visitor. An employee is signed in here, so the
// runner accepts the change.
func (p *DP) ProcessPriority(ctx context.Context, _ *web.Request, _ web.ResponseWriter, f *FormPriorityValues) error {
	var roles []string
	if f.Priority.GetValue() {
		roles = []string{deps.Priority}
	}
	err := auth.SetVisitorRoles(ctx, f.Visitor.GetValue(), roles...)
	if errors.Is(err, auth.ErrNoVisitor) {
		f.Visitor.SetError("This visitor's account no longer exists.")
		return nil
	}
	if err != nil {
		return err
	}
	return web.Redirect("/admin")
}
```

- That check stops mistakes, such as a call on a visitors' page. It is no guarantee against an app
  that misuses it: any employees' page of the app can give any declared role to any visitor, so the
  app itself decides who gets one. That is why a visitor role must never open data beyond the app's
  own.
- It replaces the visitor's roles: name every role they keep. With no roles they lose all of them.
- `visitorID` is the `ID` the app stored when the visitor was signed in. When that visitor has no
  account any more, the error is `auth.ErrNoVisitor` for `errors.Is`
  ([E-RUN-029](../errors/E-RUN-029.md)).
- Each role is declared ([E-RUN-028](../errors/E-RUN-028.md)). Nothing reads the roles of a visitor
  who is not the one signed in: an app that must show them keeps a copy.
- The server that took the call applies the change at once, and closes the visitor's live pages.
  Another server follows within 15 minutes, or 30 while the platform cannot be reached: a visitor
  may keep a role they lost for that long.

### What holds as on public pages

- An app with visitor login is an app with public pages: it has `public: true` under `audience`, an
  app type that allows public pages, and everything such an app may not do, above.
- The limits of the app type hold on visitors' pages too, signed in or not. Form posts and live
  connections must come from the app's own site.
- When public pages are closed, visitors' pages and visitor login close with them.
- An unknown path answers 404, and scripts, styles and images open to anyone, also in an app whose
  only open pages are visitors' pages.
- Never put a visitor's name or email address in a URL or a log line (E-LINT-008).

Visitor login works Hosted by us, and not yet In your own cloud. The app then keeps names and email
addresses of people outside the company: the site's own privacy notice is its owner's duty, so tell
the person who asked for the app.

On your computer, `aicoded dev` signs you in as a test visitor; see [aicoded dev](dev.md). The
recipe is [A page with the visitor's own requests](../tasks/visitors-own-records.md).

## The order of checks

For a page load or a form post, in this order:

1. The path is matched; a path that matches no page answers 404.
2. A `POST` that the browser marks as coming from another site is refused (403).
3. The access rule of every page on the path, root first. A viewer without a role from each
   gets 403, and so does a visitor on a visitors' page without a visitor role it asks for.
4. The `Guard` of every page on the path that declares one, root first.
5. For a `POST`, the form token; a form without a valid one gets 403.
6. `Init<Form>` of the forms of the layouts and the page, then, for a `POST`, `Process<Form>` of
   the posted form when every field is valid.
7. `Data` of each layout on the path and of the page, root first.
8. The page is rendered into a buffer and sent only when it rendered whole.

On a public page, step 2 also refuses a `POST` the runner did not mark as coming from the app's own
site, step 3 admits anyone, and step 5 has no form token to check. On a visitors' page step 2 asks
for the same mark, and step 5 for a token made for this visitor; so does a page with
`visitor="optional"` when a visitor is signed in.

So a check in a layout or a gate always runs before anything a page below it does. The live
connection of a page matches the path (step 1), then refuses any request from another site or
with an opaque origin (403), then runs steps 3 and 4 and `Data` before it opens; every page call
runs steps 3 and 4 again. See [the request pipeline](request-pipeline.md).

## Hiding is not access

A menu that hides a link from viewers without a role is a convenience. The people example's
root layout declares `<ssr:var name="staff" type="bool"/>`, which its `Data` sets with
`auth.Viewer(ctx).HasRole("staff")`, and shows the link only when it is true:

```html
<a href="/users" ssr:if="staff">Users</a>
```

The access rule of `/users` is what keeps them out. Check roles in access rules, ownership in a
`Guard`, and every value from the browser in the hook that uses it.

## See also

- [Routing](routing.md): layouts and gates, which carry rules and Guards to the pages below.
- [Forms](forms.md): the form token and checking what a form sends.
- [people/pages/users/s_login/contacts](../../examples/people/pages/users/s_login/contacts):
  a page with a `Guard`.
- [Check who owns a record](../tasks/ownership-check.md): a `Guard` on the page, and the same
  check in the app that holds the data.
- [E-GEN-054](../errors/E-GEN-054.md) and [E-GEN-055](../errors/E-GEN-055.md): a page with an id
  in its URL that does not say whose records it shows, and `shared="true"` where it means
  nothing.
- [Let browsers keep public pages](caching.md): an `ETag` or `max-age` on a public page.
- [Take a form from anyone](../tasks/public-form.md): a public form that stores a request and
  mails the team, and an admin page that lists the requests.
- [Add search and sharing tags](../tasks/search-and-sharing-tags.md) and
  [A sitemap of public pages](../tasks/sitemap.md): what search engines read of public pages.
- [A page with the visitor's own requests](../tasks/visitors-own-records.md): visitor login, a
  list, a form and a `Guard`.
- [repair-requests](../../examples/repair-requests): a site with visitor login, a visitor role and
  a page for the workshop.
- [E-GEN-056](../errors/E-GEN-056.md), [E-GEN-057](../errors/E-GEN-057.md) and
  [E-LINT-014](../errors/E-LINT-014.md): `role="public"` with other rules, below a rule that is
  not public, and a use of `Subject` without `Authenticated()`.
- [E-RUN-019](../errors/E-RUN-019.md) to [E-RUN-022](../errors/E-RUN-022.md) and
  [E-MAIL-015](../errors/E-MAIL-015.md): what the runner answers on public pages, and the app's
  mail stopped at its limit.
