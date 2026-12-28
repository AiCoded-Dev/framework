# The permission list: aicoded.yaml

`aicoded.yaml` declares who owns and uses the app and everything it reaches: its data, the outside
services it calls, the address it mails from and the domains it mails to, its scheduled jobs, its
settings and secrets, who may open each page, and the functions it calls and serves. Security reads
it instead of the code, and the app itself never holds a password or a key.

## An example

```yaml
# aicoded.yaml
app: room-maintenance
class: internal-tool               # the app type, given by security
owner: group:hotel-ops-leads       # the group that owns the app
audience:
  internal: [group:hotel-staff]    # people of the company who use it
  external: []                     # outside people, such as [idp:partners, magic-link]
data:
  - source: sqldb                  # the app's own SQL database
  - source: filestore:photos       # the app's file store named photos
egress: [api.partner.example]      # outside services it calls, over HTTPS
email:
  from: rooms@acme.example         # the one address the app sends from
  to_domains: [acme.example]       # the only domains it may send to
schedule:
  - {cron: "0 6 * * *", job: daily-summary}   # 06:00 UTC every day
settings: [report_day]             # read with config.String
secrets: [partner_api_key]         # read with secrets.Get
modules: [golang.org/x/text]       # third-party modules the code uses
size: S                            # the size limit, given by the budget owner
resources: small                   # the runtime limit, given by the budget owner
ttl: 180d                          # days until the app is reviewed
# access is written by aicoded generate from <ssr:access>; do not edit it
access:
  "/rooms":
    require: ["hotel-staff"]
# services is written by aicoded generate from rpc/ and the clients in services/; do not edit it
services:
  calls:
    "inventory": ["ReserveParts"]
```

You or your AI assistant write every section but `access` and `services`, which `aicoded
generate` adds and keeps current. `app` and `audience` are required; any other section left out,
or left empty, is not stated.

## The sections you write

- `app` is the app's name: 2 to 63 lowercase letters, digits and dashes, starting with a letter
  and not ending with a dash (E-MAN-004). It gives the app its address in `aicoded dev`, and other
  apps, `dev.yaml`, the `aicoded` commands and the aicoded.cloud MCP's tools name the app by it.
- `class` names the app type the app belongs to, which security defines: lower-case letters,
  digits and dashes, starting with a letter, such as `internal-tool` (E-MAN-015). Left out, the
  app is an Internal tool, `internal-tool`; see [app types](app-types.md).
- `owner` is the group of the company that owns the app, `group:<name>`, such as
  `group:hr-leads`. A group's name is lower-case letters, digits, dots, dashes and underscores,
  starting and ending with a letter or digit (E-MAN-016).
- `audience` says who may use the app, each entry once (E-MAN-017):
  - `internal` lists people of the company: `group:<name>` for a group, or `everyone`;
  - `external` lists outside people: `idp:<name>` for the users of a partner's identity
    provider, with a lower-case name, or `magic-link` for known outside users who sign in with
    a link sent to their email;
  - `public: true` says that the app has public pages, which anyone on the internet may open
    without signing in; see [public pages](#public-pages).

  An audience that lists no one and has no `public: true` is *Not allowed* (E-MAN-024): every app
  is used by people who sign in, or has public pages. `aicoded init` starts with
  `internal: [everyone]`. On the platform, each group is a name of the organisation's group map
  (E-REL-020).
- `visitors` turns on visitor login in an app with public pages: visitors of the site sign in and
  come back to their own data. See [visitor login](#visitor-login).
- `data` names the sources of data the app reaches, and nothing more:
  - `sqldb` is the app's own SQL database; see [the SQL database](sql-database.md).
  - `filestore:<name>` is one of its file stores; see [file stores](file-stores.md).
  - `connector:<name>` names a company system the app reads with each viewer's own access. No
    building block reads one yet, and a publish whose list names one fails when the platform
    decides on its release (E-REL-040).

  Names are lower-case letters, digits and dashes, and each source is listed once (E-MAN-007).
  The list states no class of data. Your security admin sets the class of each outside source,
  such as a connector, in the console, and the app type sets the highest class its apps may read.
  The app's own database and file stores are protected by who may open the app and each page,
  `audience` and `access`, and by where data may leave it, `email.to_domains` and `egress`. A
  source that still lists `classes` gets a note (E-MAN-026): remove them. An app whose `go.mod`
  requires `aicoded.dev/framework` older than v0.14.0 still needs them on every source
  (E-MAN-008). A class there other than `public`, `internal`, `confidential` and `personal` still
  fails (E-MAN-008). Health, HR
  and payment card data are *Not allowed* in any app: `health`, `hr` or `card` in `classes` fails
  (E-MAN-024), and so does such a class your security admin sets on any source, the app's own
  included (E-REL-021).
- `egress` lists the outside services the app calls over HTTPS on port 443. An entry is a host
  alone, or a host with a key that the runner adds to every request to it:

  ```yaml
  egress:
    - hooks.partner.example        # a host alone
    - host: api.partner.example    # a host with a key
      secret: partner_api_key      # a secret declared in secrets
      header: Authorization        # the header the key goes in
      prefix: "Bearer "            # text before the key, if the service wants one
  ```

  A host is a lower-case name such as `api.partner.example`, with no scheme, port, path,
  wildcard or IP address, none whose last label is `localhost`, `local`, `internal` or `arpa`,
  and none of the platform's own, such as `aicoded.cloud`, `aicoded.dev` and their subdomains.
  Each host is listed once, alone or with a key (E-MAN-018). A key's `secret` is declared in
  `secrets`; its `header` is a header name of at most 64 characters, and not `Host`,
  `Content-Length`, `Content-Type`, `Cookie` or a header of the connection itself, such as
  `Connection` or `Transfer-Encoding`; its `prefix`, which may be left out, is at most 64
  printable ASCII characters (E-MAN-025). One secret may go to several hosts. The app never reads
  a key it binds: it calls the service with `outbound.Client()`, and the runner adds the key.
  See [outside services](outbound.md).
- `domains` lists the app's own addresses under your organisation's domain: under `production`
  those of the app, under `preview` those of its preview, at most 10 in each list. Each is a
  lower-case host name such as `rooms.acme.example`, with no scheme, port, path, wildcard, IP
  address or dot at the end, nothing local and nothing of the platform, and each is listed once
  in `domains` (E-MAN-034). See [Your domain](#your-domain).
- `email` has `from`, one plain lower-case address, and `to_domains`, the lower-case domains the
  app may send to, with no wildcards and no non-ASCII names (E-MAN-009). See [mail](mail.md).
- `schedule` lists the app's scheduled jobs, each as `{cron: "<expression>", job: <name>}`
  (E-MAN-019). `job` is a lower-case name of letters, digits and dashes, each job once. `cron`
  is five fields in UTC separated by spaces: minute (0-59), hour (0-23), day of the month
  (1-31), month (1-12) and weekday (0-6, with 0 for Sunday). A field is `*`, a number, a range
  `a-b`, a step `*/n` or `a-b/n`, or a comma list of them; names such as `MON`, `?`, `L`, `W`,
  `#` and `@daily` are not accepted. No building block runs a job yet.
- `settings` and `secrets` name the values the app reads: lowercase letters, digits and `_`,
  starting with a letter, each once (E-MAN-005). Their values are not in the file: on your
  computer they come from `dev.yaml`, and on the platform they are set in the console. See
  [settings and secrets](settings-and-secrets.md).
- `modules` lists the third-party Go modules the app's code uses, by module path, such as
  `golang.org/x/text`: each once, without a version, which comes from `go.mod` (E-MAN-013).
  `aicoded check` refuses a third-party module that the app, or a module it lists, imports
  without an entry (E-LINT-002), and checks the code of every module listed: it may not run
  programs, open network connections, make system calls, use `unsafe`, `//go:linkname` or
  assembly, call methods through `reflect`, import the framework, open a database, run SQL,
  replace the default logger or change a variable of the standard library or the framework
  (E-LINT-003). The framework and the modules only it imports need no entry, nor does a module
  only tests use.
- `size` is the app's size limit, `S`, `M` or `L` (E-MAN-020), and `resources` its runtime
  limit, `small`, `medium` or `large` (E-MAN-021).
- `ttl` is how long the app may live before it is reviewed: a number of days from 1 to 3650
  followed by `d`, such as `180d` (E-MAN-022).

An AI assistant writes `owner` and `audience` when the person says who owns and uses the app. It
leaves `class`, `size`, `resources` and `ttl` out unless the person or their administrator gives
them: security and the budget owner set them. It writes `domains` only with the addresses the
person gives.

An unknown key is an error (E-MAN-014): at the top level, in `audience`, in each entry of `data`,
`egress` and `schedule`, in `visitors`, `domains` and `email`, and in `access` and `services`, so
that a misspelt key never goes unseen. The file may not use an anchor, an alias or a merge key,
`&name`, `*name` or `<<`: write every value out in full (E-MAN-003). `aicoded check` reports every
problem of the file at once, in line order.

## The sections aicoded generate writes

`aicoded generate`, which `aicoded dev` and `aicoded check` run first, writes the `access`
section from the pages' `<ssr:access>`: one entry per page a viewer can open, keyed by its URL
pattern. A layout with pages below it has no entry of its own, unless it is public or for visitors.

```yaml
# access is written by aicoded generate from <ssr:access>; do not edit it
access:
  "/users/add":
    require: ["staff", "hr"]
  "/users/{login}/contacts":
    require: ["staff"]
    guard: true
  "/users/{login}/info":
    require: ["staff"]
    shared: true
  "/notes/{id}":
    require: ["*"]
    guard: true
    calls: ["star"]
  "/signup":
    public: true
  "/prices":
    public: true
    visitor: optional
  "/requests":
    visitor: required
  "/priority":
    visitor: required
    visitor_roles: ["priority"]
```

- `require` lists the access rules on the page's path that do not admit every viewer, root
  first, with the roles of one rule joined by `|`; `["*"]` means every viewer the company login
  lets in.
- `guard: true` says that a `Guard` on the page's path runs for it.
- `shared: true` says that everyone the rules admit may see every record of a page with an id in
  its URL: the nearest template, from the page up to its deepest parameter folder, that says
  whose records the page shows declares `shared="true"`. A page with an id in its URL has
  `guard: true` or `shared: true`, never both (E-MAN-023); see [access](access.md).
- `calls` names the page calls of the page and of the layouts it is shown in.
- `public: true` says that anyone on the internet may open the page: its own `<ssr:access>` and
  every one above it say `role="public"`. A public entry has no `require`, `guard` or `shared`
  (E-MAN-027). A public layout's own URL, which opens its default page, has an entry too.
- `visitor: required` marks a visitors' page, which opens only to a visitor who signed in to the
  site. It has no `require`, which names roles of employees; `visitor_roles` lists the visitor roles
  its rules ask for, written as `require` is. `visitor: optional`, next to `public: true`, marks a
  public page that learns who a signed-in visitor is (E-MAN-040).

It writes the `services` section from `rpc/` and the clients in `services/`: the functions the
app calls and the ones it serves; see [calls between apps](calls-between-apps.md). An app with
no pages gets `access: {}`.

Never edit either section: `aicoded generate` rewrites them from the code and leaves the rest of
the file as it was. It refuses a file whose sections it cannot replace without touching the rest:
keep `aicoded.yaml` one YAML document in block style, with every top-level key at the start of a
line and one `access` and one `services` section (E-MAN-003).

## Public pages

An app with public pages says so in `audience`, and lists under `internal` the company's people
who use its other pages, such as an admin area:

```yaml
app: event-signup
class: public-site
audience:
  public: true                     # anyone on the internet opens the public pages
  internal: [group:organisers]     # who signs in for the other pages
email:
  from: events@acme.example
  to_domains: [acme.example]       # the organisation's own domains only
# access is written by aicoded generate from <ssr:access>; do not edit it
access:
  "/":
    public: true
  "/admin":
    require: ["organisers"]
  "/signup":
    public: true
```

`aicoded check` refuses a permission list where:

- an `access` entry has `public: true` and also `require`, `guard` or `shared` (E-MAN-027);
- an `access` entry has `public: true` but `audience` has no `public: true` (E-MAN-028);
- `audience` has `public: true` but no `access` entry is public or a visitors' page (E-MAN-029);
- `audience` has `public: true` and an `external` list (E-MAN-030), or `data` names a
  `connector:` source (E-MAN-031), or `services` lists calls to or from other apps (E-MAN-032):
  an app with public pages lets in no outside people, reads no outside source and neither calls
  other apps nor is called by them;
- `audience` has `public: true`, no `internal` entry, and an employees' page, one that is neither
  public nor for visitors (E-MAN-033): no one could sign in to open that page.

Mail from an app with public pages goes only to the organisation's own domains. `aicoded check`
does not know them, so the security checks make a release with any other domain in
`email.to_domains` *Not allowed* ([E-REL-045](../errors/E-REL-045.md)). On the platform, the
app's `class` names an app type that allows public pages, such as `public-site`
([E-REL-043](../errors/E-REL-043.md)), and the organisation has turned on *Public pages allowed*
([E-REL-042](../errors/E-REL-042.md)); see [app types](app-types.md) and [access](access.md).

## Visitor login

`visitors` lets visitors of a site sign in, for [visitors' pages](access.md) and for public pages
that greet them. It needs `public: true` under `audience`, since anyone on the internet can become a
visitor (E-MAN-037), and a page that uses it (E-MAN-038).

```yaml
audience:
  public: true
  internal: [group:workshop]       # who signs in for the employees' pages
visitors:
  login: aicoded                   # or a list of outside providers: [google]
  roles: [priority]                # optional: roles the app gives to its visitors
```

`login` is one of two ways to sign in, never both (E-MAN-035):

- `aicoded`: visitors sign in with a Google account through aicoded.cloud. It needs no setup and no
  keys. Use `aicoded` unless the person asks for their own brand.
- `[google]`: visitors sign in with Google through the company's own client, and see the company's
  name there. A single provider is a list too, and `google` is the only one today. It takes:
  - a Google Cloud project that belongs to the company, not to one person: whoever owns the client
    can run a login under the site's name elsewhere;
  - a consent screen in that project;
  - the site's own domain, in [`domains`](#your-domain). Google shows the site's name and logo only
    after the company proved that it owns every domain of the client, which it cannot do for our
    addresses.

  The app's owner or a security admin enters the client's id and secret in the console, on the app's
  *Sign-in* page, which shows the addresses to register at Google. Production and preview have keys
  of their own; without them the preview does not start and the release is refused
  ([E-REL-052](../errors/E-REL-052.md)).

The keys of `[google]` are entered in the console, never in the chat with an AI assistant, in
`secrets`, in `dev.yaml` or in code. An AI assistant never asks for them: it tells the person where
to enter them. `aicoded check` reminds of it with a note, E-REL-052, which stops nothing and shows
whether the keys are set or not, since it cannot see the console.

`roles` names the visitor roles, at most 20: lower-case letters, digits and dashes, not `public` or
`visitor`, and none that is also a group in `audience.internal` or a role in a `require`
(E-MAN-036). `aicoded check` refuses an `access` entry for visitors in an app without `visitors`,
and one that asks for a visitor role `roles` does not name (E-MAN-039). A role that no page asks for
is allowed, since code may check it with `HasRole`.

On the platform, every one of these needs an approval card: `visitors` added, `login` changed to
another way or list, a new visitor role, a new visitors' page, a public page that begins to
recognise visitors, a page that moves between employees and visitors, and a visitors' page that
opens to more visitors than before ([E-GATE-054](../errors/E-GATE-054.md) to
[E-GATE-058](../errors/E-GATE-058.md) and [E-GATE-046](../errors/E-GATE-046.md)). Removing
`visitors` does not. After a change of `login` everybody signs in again. Visitor login works Hosted
by us, and not yet In your own cloud, where a publish that has it fails
([E-REL-051](../errors/E-REL-051.md)).

## Your domain

The app answers at our address, such as `https://room-maintenance.acme.apps.aicoded.cloud/`, and
its preview at `https://room-maintenance.acme.preview.aicoded.cloud/`. `domains` gives them
addresses of your organisation's own domain:

```yaml
domains:
  production: [rooms.acme.example, www.rooms.acme.example]   # the app's addresses
  preview: [beta.rooms.acme.example]                         # its preview's
```

1. First an admin of your organisation adds the domain, such as `acme.example`, on the console's
   Domains page, and creates the TXT record the page shows, at `_aicoded.acme.example`. Once the
   platform finds it, the domain and every name under it are your organisation's alone.
2. Then you list addresses under it in `domains`. A commit that lists an address under a domain
   the organisation has not verified cannot be published
   ([E-REL-046](../errors/E-REL-046.md)), so ask the admin first.

`aicoded check` checks only how each address is written, at most 10 in each list (E-MAN-034); the
platform checks the rest:

- Each new address needs an approval card: the first release that lists it, or moves it between
  `production` and `preview`, *Needs approval* ([E-GATE-052](../errors/E-GATE-052.md)). Later
  releases that keep it stay *Pre-approved*, and removing an address needs no approval.
- An address serves one app ([E-REL-047](../errors/E-REL-047.md)). In your own cloud, all the
  organisation's apps together have at most 24 custom addresses
  ([E-REL-048](../errors/E-REL-048.md)); Hosted by us, an address that another customer holds is
  refused ([E-REL-049](../errors/E-REL-049.md)).
- A release with `domains` needs a runner that serves them ([E-REL-041](../errors/E-REL-041.md)).

When a release with an address starts, the console shows the DNS records to create for it at your
DNS provider, each with what it is for:

- *Points the address at your app.* Hosted by us, a CNAME to the app's address on our domain,
  such as `room-maintenance.acme.apps.aicoded.cloud`, or the preview's for a preview address. An
  address that is a registered domain itself, with no name in front, such as `acme.example`,
  cannot have a CNAME: it gets A records instead, and those pin the app to one region of Hosted by
  us. An address under it, such as `apps.acme.example`, gets a CNAME even when it is the domain
  your organisation verified. In your own cloud, a CNAME to the load balancer of your cloud, or an
  ALIAS or ANAME record for an address that is a registered domain itself.
- *Proves the address for its certificate.* In your own cloud, one more CNAME, with which the
  certificate for the address is issued.

The console shows each address in one of these states:

- *Waiting for DNS*: the address does not reach the app yet.
- *Waiting for the certificate*: it reaches the app, and its certificate is not issued yet.
- *Live*: it serves the app over HTTPS. An address is live once the platform reaches the app's
  runner at it with a valid certificate, and stops being live after two failed checks in a row.
- *Blocked by a CAA record*: a CAA record of the domain does not let the certificate's issuer
  issue one. Add one for `letsencrypt.org` Hosted by us, or for `amazon.com` In your own cloud.

Once an address of `production` is live, our address redirects people (307) to the first live
one, in the order of the list, and `Live at` gives that address; while none is live, our address
serves the app as before. The preview's address does the same towards the addresses of
`preview`. A preview address serves only once a release that lists it was approved and is live,
and only while the app's preview runs; until then the preview runs on our domain.

On every address:

- People sign in on each address separately: a session made on one address is not valid on
  another, and removing an address, or moving it between `preview` and `production`, ends the
  sessions on it.
- Only cookies whose name starts with `__Host-` reach the app, and the runner drops every other
  cookie the app sets ([E-RUN-023](../errors/E-RUN-023.md)). A browser sends a `__Host-` cookie
  only to the address that set it, so cookies of other sites under your domain never reach the
  app.
- The runner never sends `Strict-Transport-Security` with `includeSubDomains`, and removes it from
  the app's own header, so an app cannot force HTTPS on the other sites of your domain.

The platform checks the TXT record of each domain every day. When it is gone, addresses that are
live under the domain keep serving, but no new address under it is accepted until an admin
verifies it again (E-REL-046); keep the record. An admin cannot remove a domain while apps list
addresses under it ([E-ORG-007](../errors/E-ORG-007.md)).

## How the app is held to it

The runner gives the app only what the permission list declares, and the framework names the
section to add when the app reaches for more:

| The app | Without | Fails with |
|---|---|---|
| opens its database with `sqldb.Open` | `- source: sqldb` | E-MAN-010 |
| opens a store with `filestore.Open(ctx, "photos")` | `- source: filestore:photos` | E-MAN-011 |
| sends or reads mail | an `email` section | E-MAN-012 |
| mails a domain | the domain in `to_domains` | E-MAIL-003 |
| reads a setting with `config.String` | its name in `settings` | E-MAN-001 |
| reads a secret with `secrets.Get` | its name in `secrets` | E-MAN-002 |
| calls a function of another app | the call in `services.calls` | E-RPC-008 |
| calls an outside service with `outbound.Client()` | its host in `egress` | E-OUT-001 |

Every page needs an access rule on its path, so every page is in `access`. Together the sections
say, in a form security can read, who uses the app, what data it reaches and where its mail goes,
without reading its code.

## What the platform does with it

- `data`, `egress`, `email`, `settings`, `secrets`, `modules`, `access` and `services` are
  enforced as above, by the runner, `aicoded check` and the delivery pipeline.
- `class`, `audience`, the outside sources in `data`, `email.to_domains` and the hosts of
  `egress` are compared with the app type when a publish passes, and decide whether its release
  is *Pre-approved* or *Needs approval*; see [app types](app-types.md). A key that is new, or
  that goes to a host in another way than in the app's live release, always *Needs approval*:
  the approver sees which key goes to which outside service. The runner lets in only the people
  `audience` names, through the organisation's group map, and lets anyone open only the pages
  that `access` marks `public: true`, in an app whose `audience` says `public: true`: every page
  that becomes public needs an approval card (E-GATE-051). It lets in to a page marked
  `visitor: required` only a visitor who signed in as `visitors` says.
- `domains` decides where the app answers: each new address needs an approval card (E-GATE-052),
  and the platform accepts a new address only under a domain the organisation verified; see
  [Your domain](#your-domain).
- The platform records the other fields, `owner`, `schedule`, `size`, `resources` and `ttl`,
  and shows each change to the permission list in the app's change record. Holding the app to
  them comes later, with limits. Until the platform runs schedules, a release to production
  refuses a permission list with `schedule` jobs, and one with `egress` that was built with a
  framework older than v0.10.0 (E-REL-017); until outside people can sign in, one with
  `audience.external` (E-REL-004).

## See also

- [Access](access.md): the rules the `access` section records.
- [Calls between apps](calls-between-apps.md): the `services` section.
- [App types](app-types.md): what the app type allows, and what needs approval.
- [Publishing](publishing.md): the change record of each publish.
- [people/aicoded.yaml](../../examples/people/aicoded.yaml),
  [contacts/aicoded.yaml](../../examples/contacts/aicoded.yaml),
  [room-maintenance/aicoded.yaml](../../examples/room-maintenance/aicoded.yaml),
  [event-signup/aicoded.yaml](../../examples/event-signup/aicoded.yaml) and
  [repair-requests/aicoded.yaml](../../examples/repair-requests/aicoded.yaml): the permission lists
  of the examples.
