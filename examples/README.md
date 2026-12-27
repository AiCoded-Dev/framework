# Examples

Five reference apps built with the framework: people, a staff directory with pages; contacts,
which serves people's phone numbers and email addresses to it; room-maintenance, where hotel
staff report problems in rooms, each of them sees only their own tickets, and hotel-ops see all;
event-signup, where anyone on the internet signs up for an open day and organisers list the
sign-ups; and repair-requests, where visitors of a workshop's site sign in and follow their own
requests.

Copy what they do: every page has an access rule, ownership is checked by the page and again where
the data is, no form value reaches a log, mail carries an idempotency key, and SQL passes values
with `?` placeholders.

Each app is its own Go module and uses this checkout of the framework through a `replace` line,
which `aicoded check` accepts only from an `aicoded` installed from this checkout (E-LINT-011).
The delivery pipeline refuses a `replace` line, so an app of your own requires a released
framework version instead.

## Running them

You need a MySQL 8 server on this machine, `aicoded` installed from this checkout with
`make install`, and a browser. Safari does not work with `aicoded dev`, as
[aicoded dev](../docs/guides/dev.md) explains.

1. Add the examples' folder to `dev.yaml` in your user configuration directory
   (`~/.config/aicoded/dev.yaml` on Linux, `~/Library/Application Support/aicoded/dev.yaml` on
   macOS, with mode 600): the admin DSN of the MySQL server, the personas and the team's address.

   ```yaml
   workspaces:
     /absolute/path/to/framework/examples:
       mysql: root:<password>@unix(/run/mysqld/mysqld.sock)/
       personas:
         - {name: alice, roles: [staff]}
         - {name: bob, roles: [staff, hr]}
         - {name: carol}
         - {name: dana, roles: [staff, hotel-ops]}
         - {name: erin, roles: [organisers]}
         - {name: frank, roles: [workshop]}
       apps:
         event-signup:
           settings: {team_address: team@acme.example}
         people:
           settings: {team_address: team@acme.example}
   ```

2. Run `aicoded dev examples` in the checkout. It starts contacts first, since people calls it.
3. Open `http://people.localhost:8080/`, `http://room-maintenance.localhost:8080/`,
   `http://event-signup.localhost:8080/` or `http://repair-requests.localhost:8080/`, and switch
   personas at `/_aicoded/persona` on any of them, such as
   `http://people.localhost:8080/_aicoded/persona`.
4. Read the mail people and event-signup send on the Mail page of the dev UI; `aicoded dev`
   prints its login link.

| Persona | Roles | In people | In room-maintenance | In event-signup |
|---|---|---|---|---|
| alice | staff | everything carol can, list the users, and read her own contacts | report problems, and open and edit her own tickets | sign up, as anyone can |
| bob | staff, hr | everything alice can, add users, and read anyone's contacts | the same as alice, with tickets of his own | sign up |
| carol | none | open the home page and send the contact form | nothing: every page answers 403 | sign up |
| dana | staff, hotel-ops | everything carol can, and list the users | everything alice can, open every ticket and change its status | sign up |
| erin | organisers | the same as carol | nothing: every page answers 403 | sign up, and list the sign-ups |
| frank | workshop | the same as carol | nothing: every page answers 403 | sign up |
| anonymous | none, not signed in | nothing: every page answers 401 | nothing: every page answers 401 | sign up |

`anonymous` is the persona of `aicoded dev` for someone who has not signed in; it is always there.

In repair-requests every persona opens the home page, frank alone opens `/admin`, and no persona
opens the visitors' pages: sign in there as a test visitor, at `/_aicoded/visitor/login`.

people and contacts start with the same twelve people, `alice` and `bob` among them.

## people

people is a staff directory. Its pages:

| Page | Access rule | What it shows |
|---|---|---|
| `/home` | every viewer | the template language: arithmetic, conditions, loops, markup made with `web.HTMLConst`, `web.EscapeHTML` and `web.JoinHTML`, an image, data passed to a script with `<ssr:json>`, the live number of open home pages, and a display name the page writes back and the server checks |
| `/contact` | every viewer | a form that mails the team at the setting `team_address` |
| `/users` | `staff` | the users from the SQL database and, live, how many there are; it opens the first user |
| `/users/add` | `staff`, then `hr` | a form with every kind of field: text, a number, a select with groups and a closed option, a multiple select, checkboxes, radio buttons, a text area, a photo and more photos |
| `/users/<login>/info` | `staff` | a user's details and, live, when they last opened a page |
| `/users/<login>/contacts` | `staff`, then a `Guard` | the user's phones and emails, from contacts |

- `deps.Deps` in [people/deps/deps.go](people/deps/deps.go), which `main` passes to `app.Main` as
  `OnStart`, opens the database and the photo store, fills the `users` table when it is empty,
  and reads `team_address`. The table comes from people's draft of schema changes,
  [people/.aicoded/migration.sql](people/.aicoded/migration.sql). Its hubs carry live values from
  page to page: a `reactive.Broadcast` for the open home pages and one for added users, and a
  `reactive.Topic` keyed by login for when a viewer last opened a page.
- Adding a user inserts it in a transaction that commits only once its photos are stored, inside
  a span of its own, and only then mails the team with the idempotency key `user-<login>`. Photos
  go to the file store `photos` as `<login>/<file name>`, and an add that fails removes the photos
  it stored. If the mail fails after the commit, the user exists and the mail is not retried: the
  form sent again answers "That login is taken." Showing a stored file inside a page comes later,
  so the user's card shows each photo's name and size, and initials instead of a picture. A page can
  offer one as a download, with `web.Download`; see [file stores](../docs/guides/file-stores.md).
- The contact form mails the team with an idempotency key made from the viewer, the topic and the
  message, so a message sent twice is mailed once. It stores and logs nothing.
- The contacts tab's `Guard` lets a viewer see their own contacts, and a viewer with `hr` anyone's.
  Its `Data` calls `contacts.Contacts` with the request's context, so the call goes on behalf of
  the viewer, and answers 403 for `rpc.PermissionDenied` and 404 for `rpc.NotFound`. A user added
  in people has no contacts in contacts, so their tab answers 404.
- A login that the add form takes is 1 to 32 lowercase letters and digits. The `login` column is
  compared with the viewer's `Subject`, so it is `VARCHAR(512) COLLATE utf8mb4_0900_bin`, as wide
  as any `Subject`, and compares exactly, with no case folding and no trailing-space padding, so
  `Alice` and `alice ` are not `alice`.

Its tests check the add form's checks of the login and the photos, the contact form's address
check and idempotency key, and the card's initials without a runner. They check the database code,
with the photo store in memory, on the test database that `aicoded check` makes from the draft,
which they open with `sqltest.Open(t)` and empty first; elsewhere those tests are skipped.

## contacts

contacts has no pages. It keeps the contacts in its own SQL database: `deps.Start`, which `main`
passes to `app.Main` as `OnStart`, opens the database and, when the `contacts` table is empty,
fills it with sample people. The table comes from its draft,
[contacts/.aicoded/migration.sql](contacts/.aicoded/migration.sql). The app serves one function, in
[contacts/rpc/rpc.go](contacts/rpc/rpc.go):

```go
//ssr:access caller=people role=staff
func Contacts(ctx context.Context, in ContactsIn) (ContactsOut, error)
```

- Only the app `people` may call it, on behalf of a viewer with the `staff` role.
- The viewer gets the contacts of their own login, or anyone's with the `hr` role. Anyone else
  gets `rpc.PermissionDenied`. The calling page checks the same rule in its `Guard`, and contacts
  checks it again because it holds the data.
- A login with no contacts gets `rpc.NotFound`.
- Logins match exactly: the `login` column compares with no case folding and no trailing-space
  padding, so `Alice` and `alice ` are not `alice`.

Its tests check the rule, and that `Contacts` checks it before it reads the database, without a
runner, and the database code on the test database that `aicoded check` makes, as people's tests
do.

## room-maintenance

room-maintenance is the plainest picture of records with an owner. Any employee with the `staff`
role reports a problem in a room, and sees and edits only their own tickets; hotel-ops see every
ticket and change its status, which shows live in every open list that holds the ticket. Its
[README](room-maintenance/README.md) shows where each rule is checked: the access rules, a `Guard`
on each ticket, the SQL that reads and changes tickets, and the hubs that wake the lists.

## event-signup

event-signup has public pages, which anyone on the internet opens without signing in, and two
pages for the organisers. Its permission list says `public: true` under `audience`, names
`group:organisers` under `internal` for the organisers' pages, and the app type `public-site`.

| Page | Access rule | What it shows |
|---|---|---|
| `/` | anyone | the layout of every page: the event's name, and nothing from the database or the viewer; it opens `/signup` |
| `/signup` | anyone | a form that stores a sign-up and mails the organisers at the setting `team_address` |
| `/admin` | `organisers` | every sign-up, newest first, with a link to `/admin/csv` |
| `/admin/csv` | `organisers` | no page: the browser saves the sign-ups as `signups.csv` |

- The layout, `pages/index.html`, is public, so it runs above `/admin` too, there with the
  organiser who opened it. It shows nothing it would not show to anyone, so no staff data reaches
  a public page.
- The sign-up form never reads the viewer: on a public page there is none, even for an employee
  who is signed in. A sign-up has no owner, and only the organisers' two pages show them.
- The form has no form token. `aicoded dev`, as the runner on the platform, lets its post through
  only from the app's own address, and the app refuses one that does not come that way.
- A sign-up is stored first and mailed after, with the idempotency key `signup-<id>`, so a retry
  sends no second mail. Mail goes only to `acme.example`, the organisation's own domain.
- `/admin/csv` puts a `'` before each `=`, `+`, `-` or `@` of a name or an address that can start a
  cell, so that a spreadsheet does not run what a visitor typed.
- `errorpage/` is the app's own error page. Anyone may get it, so it shows only the error and a link
  to `/signup`.
- `pages/robots.txt` asks crawlers to stay away from `/admin`. What keeps people out is its access
  rule.
- The app has no `rpc/`, reads no outside source and lets in no outside people, as an app with
  public pages must not.

Its tests check the form's checks of the name and the address and the cells of the file without a
runner, and the database code on the test database that `aicoded check` makes, as the other
examples' tests do.

## repair-requests

repair-requests is a workshop's site with visitor login. Visitors sign in, ask for a repair and see
only their own requests; the workshop reads all of them. Its permission list says `login: aicoded`
under `visitors`, with one visitor role, `priority`.

| Page | Access rule | What it shows |
|---|---|---|
| `/` | anyone, and it recognises a visitor | what the workshop does; the link to sign in, or a greeting and the button to sign out |
| `/requests` | a visitor | the visitor's own requests |
| `/requests/new` | a visitor | a form that asks for a repair |
| `/requests/<id>` | a visitor, then a `Guard` | one request, to the visitor who sent it |
| `/priority` | a visitor with the visitor role `priority` | how to bring something in without an appointment |
| `/admin` | `workshop` | every request, and a form that gives a visitor `priority` or takes it away |

- A request is stored under the visitor's `ID`, and the list and the `Guard` go by it alone. The
  name and the email address are kept for the workshop to read, the address with whether it is
  verified.
- Another visitor's request answers 404, as one that does not exist.
- `/` greets the visitor, so it is kept out of every cache, and has no pages inside it: every page
  writes its whole document, and imports the styles of `pages/index.css`.
- An employee is not a visitor: frank opens `/admin`, and `/requests` asks him to sign in as a
  visitor.
- The roles change only on `/admin`, where an employee is signed in: `auth.SetVisitorRoles` is
  refused in a visitor's request. Its form tells visitors with the same name and address apart by
  the number of their latest request.

Its tests check who may open a request, the form's checks, the text about a visitor and the choice
of visitors without a runner, and the database code on the test database that `aicoded check` makes,
as the other examples' tests do.

## Schema changes

Each example keeps its tables in its draft of schema changes, `.aicoded/migration.sql`, which
`aicoded dev` and `aicoded check` apply before the app starts or its tests run. The examples
commit their drafts, since they are never published; an app of your own keeps its draft out of
git, and `aicoded publish` sends it. See [schema changes](../docs/guides/schema-changes.md).

## Checks

`make check` in the checkout tests, lints and scans every example like the framework itself, and
`TestExamplesAreGenerated` fails when an example's generated files are out of date.
`aicoded check --frozen examples` checks every example without writing anything: it reports
generated files that are out of date, and builds, vets, lints and tests each app, on a test
database of its own when `dev.yaml` names `mysql:`. Under `make check`, the end-to-end tests run
it on the MySQL server that `AICODED_TEST_MYSQL_DSN` names, and run the examples' database tests
there with nothing skipped.

The end-to-end tests in `cmd/aicoded/internal/e2e` run the five examples under `aicoded dev`, drive
people, room-maintenance and repair-requests in Chrome, and send event-signup's form as `anonymous`.
They drop the `ac-dev-contacts`, `ac-dev-event-signup`, `ac-dev-people`, `ac-dev-repair-requests`
and `ac-dev-room-maintenance` databases and MySQL users, so `AICODED_TEST_MYSQL_DSN` must point at a
throwaway server, not the one your own `dev.yaml` uses.
