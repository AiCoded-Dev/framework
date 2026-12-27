# Take a form from anyone

Let anyone on the internet send a form without signing in, store what they send, mail the team,
and list the requests on a page only staff open. The example is event-signup, where visitors sign
up for an open day at `/signup` and organisers list the sign-ups at `/admin`.

## Steps

1. Say in the permission list that the app has public pages: `public: true` under `audience`,
   and under `internal` the people who sign in for the other pages. Name an app type that allows
   public pages, such as `public-site`. Mail goes only to the organisation's own domains:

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

   `aicoded generate` writes the `access` section: `public: true` for each public page, and for
   the sitemap, `/sitemap.xml`, which lists them for search engines; see
   [A sitemap of public pages](sitemap.md). An app with public pages reads no outside source, lets
   no outside people sign in, and neither calls other apps nor is called by them (E-MAN-030 to
   E-MAN-032).
2. Make the layout public, and keep it the same for everyone. It runs above every page, the admin
   page included, so it shows no name, record or count:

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
   <meta property="og:url" content="{{ page }}" ssr:if="page != ''">
   <meta property="twitter:card" content="summary">
   <link rel="canonical" href="{{ page }}" ssr:if="page != ''">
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

   Its data provider sets only the tags that search engines read, the same for everyone; see
   [Add search and sharing tags](search-and-sharing-tags.md). A layout that showed the viewer's
   name would show the organiser's on the admin page, and that is fine only on a layout that is
   not public.
3. Store each request in a table of its own. A visitor has no identity, so a request has no
   owner column:

   <!-- code: examples/event-signup/.aicoded/migration.sql -->
   ```sql
   -- A sign-up comes from a visitor who is not signed in, so it has no owner: the organisers read
   -- every sign-up, and visitors none.
   CREATE TABLE signups (
   	id BIGINT AUTO_INCREMENT PRIMARY KEY,
   	name VARCHAR(100) NOT NULL,
   	email VARCHAR(254) NOT NULL,
   	session ENUM('morning', 'afternoon') NOT NULL,
   	created DATETIME NOT NULL
   );
   ```

   <!-- code: examples/event-signup/deps/signups.go Deps.AddSignup -->
   ```go
   // AddSignup stores a sign-up and returns its id.
   func (d *Deps) AddSignup(ctx context.Context, name, email string, session Session) (int64, error) {
   	res, err := d.DB.ExecContext(ctx, "INSERT INTO signups (name, email, session, created) VALUES (?, ?, ?, ?)",
   		name, email, session, time.Now().UTC())
   	if err != nil {
   		return 0, err
   	}
   	return res.LastInsertId()
   }
   ```

4. Write the form on a page whose own `<ssr:access>` says `role="public"`. Every rule above it must
   be public too (E-GEN-057), and the rule stands alone, with no `guard="true"` and no `Guard`
   (E-GEN-056, E-GEN-032):

   <!-- code: examples/event-signup/pages/signup/index.html -->
   ```html
   <ssr:access role="public"/>
   <ssr:var name="sent" type="bool"/>
   <ssr:var name="event" type="EventData"/>
   <ssr:json name="event" value="event" type="ld+json"/>
   <h1>Sign up for the open day</h1>
   <p>Come and see how we work. We mail the organisers your name and address, and nothing else.</p>
   <p id="sent" class="alert success" ssr:if="sent">Thank you, you are signed up.</p>

   <ssr:form name="signup">
     <div class="field">
       <label for="signup-name">Your name</label>
       <ssr:input name="name" type="text" required maxlength="100" id="signup-name"
                  class="{{ form.IsValidated() ? input.HasError() ? 'invalid' : 'valid' : '' }}"/>
       <p id="signup-name-error" class="error" ssr:if="form.Name.HasError()">{{ form.Name.GetError() }}</p>
     </div>
     <div class="field">
       <label for="signup-email">Your email address</label>
       <ssr:input name="email" type="email" required maxlength="254" id="signup-email"
                  class="{{ form.IsValidated() ? input.HasError() ? 'invalid' : 'valid' : '' }}"/>
       <p id="signup-email-error" class="error" ssr:if="form.Email.HasError()">{{ form.Email.GetError() }}</p>
     </div>
     <div class="field">
       <label for="signup-session">Session</label>
       <ssr:select name="session" required id="signup-session"
                   class="{{ form.IsValidated() ? input.HasError() ? 'invalid' : 'valid' : '' }}"/>
       <p id="signup-session-error" class="error" ssr:if="form.Session.HasError()">{{ form.Session.GetError() }}</p>
     </div>
     <button type="submit">Sign up</button>
   </ssr:form>
   ```

5. Check what was sent, store it, and only then mail the team, with an idempotency key named
   after the stored request:

   <!-- code: examples/event-signup/pages/signup/dataprovider.go DP.ProcessSignup -->
   ```go
   // ProcessSignup stores the sign-up, then mails the organisers once it is stored, and shows the
   // banner. It logs nothing about the form.
   func (p *DP) ProcessSignup(ctx context.Context, _ *web.Request, _ web.ResponseWriter, f *FormSignupValues) error {
   	name := strings.TrimSpace(f.Name.GetValue())
   	email := strings.TrimSpace(f.Email.GetValue())
   	nameProblem, emailProblem := deps.SignupProblems(name, email)
   	f.Name.SetError(nameProblem)
   	f.Email.SetError(emailProblem)
   	if f.HasError() {
   		return nil
   	}
   	session := deps.Session(f.Session.GetValue())
   	id, err := p.d.AddSignup(ctx, name, email, session)
   	if err != nil {
   		return err
   	}
   	_, err = mailer.Send(ctx, mailer.Message{
   		IdempotencyKey: "signup-" + strconv.FormatInt(id, 10),
   		To:             []mailer.Address{{Address: p.d.TeamAddress}},
   		Subject:        "New sign-up for the open day",
   		Text:           fmt.Sprintf("%s <%s> signed up for the %s session.\n", name, email, session),
   	})
   	if err != nil {
   		return err
   	}
   	return web.Redirect("/signup?sent=1")
   }
   ```

   - The hook never reads the viewer: on a public page `auth.Viewer(ctx)` is the zero viewer,
     even for an employee who is signed in. If you use `Subject` anywhere, return first when
     `!viewer.Authenticated()` (E-LINT-014).
   - Put nothing that a visitor types or is in a URL, such as a name or an email address: the
     redirect says only `sent=1`, never who signed up. Hosted by us, the hosting in front of the
     runner keeps the URL of each request with its query, the visitor's IP address and the
     `Referer`, with no time limit. The fields of a form that posts are not in the URL.
   - The form has no form token. The runner lets the post through only from the app's own site
     (E-RUN-020), and the app refuses one without its mark.
   - The runner limits each client's requests and posts, and the app's posts an hour (E-RUN-022).
     Once the app's posts for the hour are used up, the form refuses everyone for the rest of the
     hour. Mail is limited per hour too, and stops when the limit is reached until the app's owner
     resumes it in the console (E-MAIL-015).
6. List the requests on a page that only staff open. Its own rule is not public, so the company
   login admits the app's audience, and the access rule checks the role:

   <!-- code: examples/event-signup/pages/admin/index.html -->
   ```html
   <ssr:access role="organisers"/>
   <ssr:var name="signups" type="[]Signup"/>
   <h1>Sign-ups</h1>
   <p><a href="/admin/csv">Save as a file</a></p>
   <p id="no-signups" ssr:if="len(signups) == 0">No sign-ups yet.</p>
   <table id="signups" ssr:else>
     <thead>
       <tr><th>Name</th><th>Email address</th><th>Session</th><th>Signed up</th></tr>
     </thead>
     <tbody>
       <tr ssr:for="entry in signups" id="signup-{{ entry.ID }}">
         <td>{{ entry.Name }}</td>
         <td>{{ entry.Email }}</td>
         <td>{{ entry.Session.Label() }}</td>
         <td>{{ entry.Created.Format('2006-01-02 15:04 UTC') }}</td>
       </tr>
     </tbody>
   </table>
   ```

   <!-- code: examples/event-signup/pages/admin/dataprovider.go DP.Data -->
   ```go
   // Data lists every sign-up.
   func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
   	signups, err := p.d.Signups(ctx)
   	if err != nil {
   		return err
   	}
   	data.Signups = signups
   	return nil
   }
   ```

## Check it

- `aicoded check` generates, builds, vets, lints and tests the app.
- In `aicoded dev`, choose the persona `anonymous` at `/_aicoded/persona`, open `/signup` and send
  the form. The dev UI's Mail page shows `New sign-up for the open day`. `/admin` answers 401.
- Choose a persona with the role `organisers`: `/admin` lists the sign-up, and `/signup` still
  shows no one, since a public page sees no viewer whichever persona you chose.
- A form sent from another site gets 403, with E-RUN-020.

## See also

- [Access](../guides/access.md): public pages, what their layouts may show, and the limits.
- [App types](../guides/app-types.md): *Public site*, *Public pages allowed* and the approval
  card for each new public page.
- [A page with the visitor's own requests](visitors-own-records.md): visitors who sign in and come
  back to what they sent.
- [Send mail after a write](email-after-a-write.md): commit, then mail with an idempotency key.
- [Offer a CSV download](offer-a-csv-download.md): the sign-ups as a file, for the organisers.
- [Make your own error page](own-error-page.md): what visitors see when something fails.
- [event-signup](../../examples/event-signup): the whole app.
- [E-RUN-020](../errors/E-RUN-020.md), [E-RUN-022](../errors/E-RUN-022.md) and
  [E-MAIL-015](../errors/E-MAIL-015.md): a form sent from another site, a limit reached, and the
  app's mail stopped at its limit.
