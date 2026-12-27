# A page with the visitor's own requests

Let the visitors of a public site sign in, send something, and later see what became of it: each
visitor only their own. The example is repair-requests, a workshop's site, where visitors ask for a
repair at `/requests/new` and follow their requests at `/requests`, and the workshop reads all of
them at `/admin`.

## Steps

1. Turn visitor login on in the permission list with `visitors`. Such an app has public pages, so it
   also has `public: true` under `audience`, the people who sign in for the employees' pages under
   `internal`, and an app type that allows public pages:

   <!-- code: examples/repair-requests/aicoded.yaml -->
   ```yaml
   app: repair-requests
   class: public-site
   owner: group:workshop
   audience:
     public: true
     internal: [group:workshop]
   visitors:
     login: aicoded
     roles: [priority]
   size: S
   resources: small
   ttl: 180d
   data:
     - source: sqldb
   # access is written by aicoded generate from <ssr:access>; do not edit it
   access:
     "/":
       public: true
       visitor: optional
     "/admin":
       require: ["workshop"]
     "/priority":
       visitor: required
       visitor_roles: ["priority"]
     "/requests":
       visitor: required
     "/requests/new":
       visitor: required
     "/requests/{id}":
       visitor: required
       guard: true
   ```

   `login: aicoded` needs no setup and no keys: use it unless the person asks for their own brand;
   see [the permission list](../guides/permission-list.md). `roles` is there only for the page of
   step 7. `aicoded generate` writes the `access` section.
2. Give each record the visitor's ID as its owner, in a column that holds 80 bytes and compares
   exactly. Put no unique key on the email address:

   <!-- code: examples/repair-requests/.aicoded/migration.sql -->
   ```sql
   -- A request belongs to the visitor who sent it. Its visitor column holds the visitor's ID, of at
   -- most 80 bytes, and compares exactly. name and email are for showing: they may be empty, two
   -- visitors may have the same ones, and they change when the visitor's account does, so neither
   -- finds a request or is unique.
   CREATE TABLE requests (
   	id BIGINT AUTO_INCREMENT PRIMARY KEY,
   	visitor VARCHAR(80) COLLATE utf8mb4_0900_bin NOT NULL,
   	name VARCHAR(256) NOT NULL,
   	email VARCHAR(320) NOT NULL,
   	email_verified BOOL NOT NULL,
   	title VARCHAR(100) NOT NULL,
   	details TEXT NOT NULL,
   	created DATETIME NOT NULL,
   	KEY (visitor)
   );
   ```

3. Store and read records by `visitor.ID` only, after `visitor.Authenticated()` (E-LINT-014). Never
   look a record up by the email address: it may be empty, may be someone else's, and may change. To
   keep the address for people to read, store `EmailVerified` in the same statement (E-LINT-016):

   <!-- code: examples/repair-requests/deps/requests.go Deps.AddRequest -->
   ```go
   // AddRequest stores a request of visitor and returns its id.
   func (d *Deps) AddRequest(ctx context.Context, visitor auth.SiteVisitor, title, details string) (int64, error) {
   	if !visitor.Authenticated() {
   		return 0, ErrNoVisitor
   	}
   	res, err := d.DB.ExecContext(ctx, `INSERT INTO requests (visitor, name, email, email_verified, title, details, created)
   		VALUES (?, ?, ?, ?, ?, ?, UTC_TIMESTAMP())`,
   		visitor.ID, visitor.Name, visitor.Email, visitor.EmailVerified, title, details)
   	if err != nil {
   		return 0, err
   	}
   	return res.LastInsertId()
   }
   ```

   <!-- code: examples/repair-requests/deps/requests.go Deps.RequestsOf -->
   ```go
   // RequestsOf returns the requests visitor sent, newest first.
   func (d *Deps) RequestsOf(ctx context.Context, visitor auth.SiteVisitor) ([]Request, error) {
   	if !visitor.Authenticated() {
   		return nil, ErrNoVisitor
   	}
   	return list(d.DB.QueryContext(ctx, "SELECT "+columns+" FROM requests WHERE visitor = ? ORDER BY id DESC", visitor.ID))
   }
   ```

   <!-- code: examples/repair-requests/deps/requests.go list -->
   ```go
   // list reads the requests of rows, whose columns are columns, and closes rows.
   func list(rows *sql.Rows, err error) ([]Request, error) {
   	if err != nil {
   		return nil, err
   	}
   	defer rows.Close()
   	var out []Request
   	for rows.Next() {
   		r, err := scan(rows)
   		if err != nil {
   			return nil, err
   		}
   		out = append(out, r)
   	}
   	return out, rows.Err()
   }
   ```

   <!-- code: examples/repair-requests/deps/requests.go scan -->
   ```go
   // scan reads a request from a row that holds the columns.
   func scan(row interface{ Scan(...any) error }) (Request, error) {
   	var r Request
   	err := row.Scan(&r.ID, &r.Visitor, &r.Name, &r.Email, &r.EmailVerified, &r.Title, &r.Details, &r.Created)
   	return r, err
   }
   ```

   `columns` is a constant with the names that `scan` reads, in its order, and `Request` a struct with
   a field for each.

   When you keep one row for each visitor, such as their phone number, its primary key is the
   visitor's ID, and an `INSERT … ON DUPLICATE KEY UPDATE` is keyed by it alone.
4. Link to the login and show who is signed in on a public page with `visitor="optional"`. The page
   has no `<ssr:content/>`: on a layout with pages below it, `visitor="optional"` is refused
   (E-GEN-063). So every page of the site writes its whole document:

   <!-- code: examples/repair-requests/pages/index.html -->
   ```html
   <!doctype html>
   <html lang="en">
   <head>
   <meta charset="utf-8">
   <meta name="viewport" content="width=device-width, initial-scale=1">
   <ssr:access role="public" visitor="optional"/>
   <ssr:var name="signedIn" type="bool"/>
   <ssr:var name="name" type="string"/>
   <ssr:var name="priority" type="bool"/>
   <title>Repair workshop</title>
   <ssr:assets/>
   </head>
   <body>
   <header><a href="/">Repair workshop</a></header>
   <main>
   <h1>We repair what you would rather keep</h1>
   <p>Bicycles, lamps, chairs and radios. Sign in, tell us what is broken, and follow your request here.</p>
   <section id="visitor" ssr:if="signedIn">
   <p>Hello{{ name != '' ? ', ' + name : '' }}.</p>
   <p><a href="/requests">Your requests</a></p>
   <p ssr:if="priority"><a href="/priority">Priority repairs</a></p>
   <form method="post" action="/_aicoded/visitor/logout"><button>Sign out</button></form>
   </section>
   <p ssr:else><a href="/_aicoded/visitor/login?return=/requests">Sign in</a></p>
   </main>
   </body>
   </html>
   ```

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

   `/_aicoded/visitor/login` and `/_aicoded/visitor/logout` are the platform's own: the app has no
   page there. `aicoded generate` warns that the page is kept out of every cache, which is right for
   a page that names its visitor.
5. List the visitor's records on a page with `role="visitor"`. Whoever is not signed in is sent to
   the login and comes back here:

   <!-- code: examples/repair-requests/pages/requests/index.html -->
   ```html
   <!doctype html>
   <html lang="en">
   <head>
   <meta charset="utf-8">
   <meta name="viewport" content="width=device-width, initial-scale=1">
   <ssr:access role="visitor"/>
   <ssr:var name="requests" type="[]Request"/>
   <title>Your requests</title>
   <ssr:assets/>
   </head>
   <body>
   <header><a href="/">Repair workshop</a></header>
   <main>
   <h1>Your requests</h1>
   <p><a href="/requests/new">Ask for a repair</a></p>
   <p id="no-requests" ssr:if="len(requests) == 0">You have not asked for a repair yet.</p>
   <ul id="requests" ssr:else>
     <li ssr:for="entry in requests"><a href="/requests/{{ entry.ID }}">{{ entry.Title }}</a>, sent {{ entry.Created.Format('2006-01-02') }}</li>
   </ul>
   </main>
   </body>
   </html>
   ```

   <!-- code: examples/repair-requests/pages/requests/dataprovider.go DP.Data -->
   ```go
   // Data lists the requests the visitor sent.
   func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
   	requests, err := p.d.RequestsOf(ctx, auth.Visitor(ctx))
   	if err != nil {
   		return err
   	}
   	data.Requests = requests
   	return nil
   }
   ```

   The form at `/requests/new` has the same rule, and its `Process` stores the record as the
   visitor's:

   <!-- code: examples/repair-requests/pages/requests/new/index.html -->
   ```html
   <!doctype html>
   <html lang="en">
   <head>
   <meta charset="utf-8">
   <meta name="viewport" content="width=device-width, initial-scale=1">
   <ssr:access role="visitor"/>
   <title>Ask for a repair</title>
   <ssr:assets/>
   </head>
   <body>
   <header><a href="/">Repair workshop</a></header>
   <main>
   <h1>Ask for a repair</h1>
   <p>We keep your name and email address with the request, so that we know whose it is.</p>
   <ssr:form name="request">
     <div class="field">
       <label for="title">What needs repair</label>
       <ssr:input name="title" type="text" required maxlength="100" id="title"/>
       <p id="title-error" class="error" ssr:if="form.Title.HasError()">{{ form.Title.GetError() }}</p>
     </div>
     <div class="field">
       <label for="details">What is wrong with it</label>
       <ssr:textarea name="details" required maxlength="2000" rows="5" id="details"/>
       <p id="details-error" class="error" ssr:if="form.Details.HasError()">{{ form.Details.GetError() }}</p>
     </div>
     <button type="submit">Send</button>
   </ssr:form>
   </main>
   </body>
   </html>
   ```

   <!-- code: examples/repair-requests/pages/requests/new/dataprovider.go DP.ProcessRequest -->
   ```go
   // ProcessRequest stores the request as the visitor's and opens it.
   func (p *DP) ProcessRequest(ctx context.Context, _ *web.Request, _ web.ResponseWriter, f *FormRequestValues) error {
   	title := strings.TrimSpace(f.Title.GetValue())
   	details := strings.TrimSpace(f.Details.GetValue())
   	titleProblem, detailsProblem := deps.TextProblems(title, details)
   	f.Title.SetError(titleProblem)
   	f.Details.SetError(detailsProblem)
   	if f.HasError() {
   		return nil
   	}
   	id, err := p.d.AddRequest(ctx, auth.Visitor(ctx), title, details)
   	if err != nil {
   		return err
   	}
   	return web.Redirect("/requests/" + strconv.FormatInt(id, 10))
   }
   ```

6. Show one record on a page with `guard="true"`, in the folder `pages/requests/n_id/`. Its `Guard`
   compares the owner, and answers 404 for another visitor's record as for one that does not exist:

   <!-- code: examples/repair-requests/pages/requests/n_id/index.html -->
   ```html
   <!doctype html>
   <html lang="en">
   <head>
   <meta charset="utf-8">
   <meta name="viewport" content="width=device-width, initial-scale=1">
   <ssr:access role="visitor" guard="true"/>
   <ssr:var name="request" type="Request"/>
   <title>{{ request.Title }}</title>
   <ssr:assets/>
   </head>
   <body>
   <header><a href="/">Repair workshop</a></header>
   <main>
   <h1 id="request-title">{{ request.Title }}</h1>
   <p>Sent {{ request.Created.Format('2006-01-02 15:04 UTC') }}</p>
   <p id="request-details" class="details">{{ request.Details }}</p>
   <p><a href="/requests">Your requests</a></p>
   </main>
   </body>
   </html>
   ```

   <!-- code: examples/repair-requests/pages/requests/n_id/dataprovider.go DP.Guard -->
   ```go
   // Guard lets in only the visitor who sent the request. Another visitor's request answers 404, as
   // one that does not exist, so that no one can tell which requests exist.
   func (p *DP) Guard(ctx context.Context, r *web.Request) error {
   	request, err := p.d.Request(ctx, r.URLParamInt("id"))
   	if errors.Is(err, deps.ErrNoRequest) {
   		return web.NotFound()
   	}
   	if err != nil {
   		return err
   	}
   	if !deps.CanOpen(auth.Visitor(ctx), request) {
   		return web.NotFound()
   	}
   	return nil
   }
   ```

   `Request` reads the record of an id without asking who the visitor is, so nothing but the `Guard`
   stands between a visitor and another one's record:

   <!-- code: examples/repair-requests/deps/requests.go Deps.Request -->
   ```go
   // Request returns the request id, or ErrNoRequest. It checks nothing about the visitor: the page's
   // Guard does, with CanOpen.
   func (d *Deps) Request(ctx context.Context, id int64) (Request, error) {
   	r, err := scan(d.DB.QueryRowContext(ctx, "SELECT "+columns+" FROM requests WHERE id = ?", id))
   	if errors.Is(err, sql.ErrNoRows) {
   		return Request{}, ErrNoRequest
   	}
   	return r, err
   }
   ```

   <!-- code: examples/repair-requests/deps/requests.go CanOpen -->
   ```go
   // CanOpen reports whether visitor may open r: they sent it.
   func CanOpen(visitor auth.SiteVisitor, r Request) bool {
   	return visitor.Authenticated() && visitor.ID == r.Visitor
   }
   ```

7. Give the employees a page of their own, whose rule names their role. No visitor opens it:

   <!-- code: examples/repair-requests/pages/admin/index.html -->
   ```html
   <!doctype html>
   <html lang="en">
   <head>
   <meta charset="utf-8">
   <meta name="viewport" content="width=device-width, initial-scale=1">
   <ssr:access role="workshop"/>
   <ssr:var name="requests" type="[]Request"/>
   <title>Requests</title>
   <ssr:assets/>
   </head>
   <body>
   <header><a href="/">Repair workshop</a></header>
   <main>
   <h1>Requests</h1>
   <p id="no-requests" ssr:if="len(requests) == 0">No requests yet.</p>
   <table id="requests" ssr:else>
     <thead>
       <tr><th>Request</th><th>What</th><th>Details</th><th>From</th><th>Sent</th></tr>
     </thead>
     <tbody>
       <tr ssr:for="entry in requests" id="request-{{ entry.ID }}">
         <td>{{ entry.ID }}</td>
         <td>{{ entry.Title }}</td>
         <td class="details">{{ entry.Details }}</td>
         <td>{{ entry.From() }}</td>
         <td>{{ entry.Created.Format('2006-01-02 15:04 UTC') }}</td>
       </tr>
     </tbody>
   </table>
   <h2>Priority repairs</h2>
   <ssr:form name="priority">
     <div class="field">
       <label for="visitor">Visitor</label>
       <ssr:select name="visitor" required id="visitor"/>
       <p id="visitor-error" class="error" ssr:if="form.Visitor.HasError()">{{ form.Visitor.GetError() }}</p>
     </div>
     <div class="field">
       <label for="priority">Priority repairs</label>
       <ssr:select name="priority" gotype="bool" required id="priority"/>
       <p id="priority-error" class="error" ssr:if="form.Priority.HasError()">{{ form.Priority.GetError() }}</p>
     </div>
     <button type="submit">Save</button>
   </ssr:form>
   </main>
   </body>
   </html>
   ```

   Its second half gives a visitor the visitor role `priority`, which opens `/priority`, a page with
   `<ssr:access role="visitor" visitor-role="priority"/>`. Leave it out when all visitors may do the
   same. A role is given only from an employees' page (E-RUN-027), to the ID the app stored:

   <!-- code: examples/repair-requests/pages/admin/dataprovider.go DP.InitPriority -->
   ```go
   // InitPriority offers the visitors who sent a request, and to give or take priority repairs.
   func (p *DP) InitPriority(ctx context.Context, _ *web.Request, _ web.ResponseWriter, f *FormPriorityValues) error {
   	requests, err := p.d.AllRequests(ctx)
   	if err != nil {
   		return err
   	}
   	f.Visitor.SetOptions(visitorOptions(requests))
   	f.Priority.SetOptions([]form.SelectOptionElement[bool]{
   		form.SelectOption[bool]{Value: true, Label: "Give"},
   		form.SelectOption[bool]{Value: false, Label: "Take away"},
   	})
   	return nil
   }
   ```

   <!-- code: examples/repair-requests/pages/admin/dataprovider.go visitorOptions -->
   ```go
   // visitorOptions offers each visitor of requests, newest first, once, as they were in their latest
   // request. The label starts with that request's number, which no visitor chooses: two visitors may
   // have the same name and address, and a name may be long or look like another visitor's label.
   func visitorOptions(requests []deps.Request) []form.SelectOptionElement[string] {
   	var options []form.SelectOptionElement[string]
   	seen := map[string]bool{}
   	for _, r := range requests {
   		if !seen[r.Visitor] {
   			seen[r.Visitor] = true
   			options = append(options, form.SelectOption[string]{Value: r.Visitor, Label: "Request " + strconv.FormatInt(r.ID, 10) + ": " + r.From()})
   		}
   	}
   	return options
   }
   ```

   The name and the address come from the visitor's own account, so two visitors can look exactly
   alike, and a name can be long or imitate another visitor's label. The label therefore starts with
   the number of the visitor's latest request, which the table shows too and no visitor chooses, so
   that the role goes to the right one.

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

   `SetVisitorRoles` replaces all of the visitor's roles, so an app with several names each one the
   visitor keeps. For a visitor whose account was deleted its error is `auth.ErrNoVisitor`
   (E-RUN-029), and the form says so on its field.

## Check it

- `aicoded check` generates, builds, vets, lints and tests the app.
- In `aicoded dev`, open `/requests`: you are sent to the page of the test visitors. Sign in as
  "Test visitor" and ask for a repair.
- Sign out, sign in as "Visitor without an email", and open the address of that request: it answers
  404, and `/requests` lists nothing. Neither visitor opens `/admin`.
- Choose a persona with the role `workshop` at `/_aicoded/persona`: `/admin` lists the request, and
  `/requests` still asks for a visitor, since an employee is not one. Give "Test visitor" priority
  repairs: `/priority` opens for them.
- From a script, the cookie `aicoded_dev_visitor` signs a test visitor in:

  ```sh
  curl -i -H 'Cookie: aicoded_dev_visitor=vis_test' http://<app>.localhost:8080/requests
  ```

## Before it goes live

- Visitor login works Hosted by us, and not yet In your own cloud.
- The release needs an approval card, for the login and for each page that visitors or anyone may
  open.
- The site keeps names and email addresses of people outside the company. Say on the site what you
  keep and why, as the form above does; the privacy notice is its owner's duty.
- The app sends no mail to its visitors: `email.to_domains` holds only the organisation's own
  domains. Show news about a record on its page.

## See also

- [Access](../guides/access.md): visitors' pages, `auth.Visitor` and visitor roles.
- [The permission list](../guides/permission-list.md): `visitors`, and login with the company's own
  brand.
- [aicoded dev](../guides/dev.md): the test visitors.
- [Take a form from anyone](public-form.md): the same with no one signed in.
- [Check who owns a record](ownership-check.md): a `Guard` for employees.
- [repair-requests](../../examples/repair-requests): the whole app.
- [E-LINT-014](../errors/E-LINT-014.md), [E-LINT-016](../errors/E-LINT-016.md) and
  [E-RUN-027](../errors/E-RUN-027.md): an ID or an email used without its check, and roles changed
  outside an employees' page.
