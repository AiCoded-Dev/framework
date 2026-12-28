# Changelog for AI assistants

Changes to the API that AI assistants build apps with. Newest first.

## Unreleased

- Visitors of a public site can sign in and come back to their own data. Turn it on with `visitors`
  in `aicoded.yaml`: `login: aicoded`, which needs no setup and no keys, or `login: [google]` with
  the company's own Google client, whose keys go into the console, never into the chat or `secrets`;
  `roles` names visitor roles. The app also needs `public: true` under `audience` and an app type
  that allows public pages. On the platform it works Hosted by us from platform v0.27.0, and not yet
  In your own cloud. The new task is `tasks/visitors-own-records`, and the new example
  repair-requests; see `guides/access` and `guides/permission-list`.
- `<ssr:access role="visitor"/>` opens a page to signed-in visitors and to no employee, with
  `visitor-role="priority"` to those with a visitor role, and with `guard="true"` or `shared="true"`
  as on any page. `<ssr:access role="public" visitor="optional"/>` lets a public page greet the
  visitor who is signed in, which keeps the page out of every cache; `aicoded generate` and `aicoded
  check` warn about it. `visitor` is now a reserved role: an app that named a role of its employees
  `visitor` renames it, in `<ssr:access>` and in the company login, or it fails with E-MAN-039.
- Sign in with `<a href="/_aicoded/visitor/login?return=/requests">` and out with a form that posts
  to `/_aicoded/visitor/logout`; the app has no login code.
- `auth.Visitor(ctx)` returns the signed-in visitor, an `auth.SiteVisitor` with `ID`, `Name`,
  `Email`, `EmailVerified`, `Roles`, `HasRole` and `Authenticated`. `auth.Viewer(ctx)` stays the
  zero viewer on visitors' and public pages, and `auth.Visitor(ctx)` the zero visitor on employees'
  pages. Store a visitor's records under `ID`; never look one up by the email address or put a
  unique key on it.
- `auth.SetVisitorRoles(ctx, visitorID, roles...)` replaces a visitor's roles, only from an
  employees' page (E-RUN-027), with declared roles (E-RUN-028), for a visitor of this app.
  Its error is `auth.ErrNoVisitor` for `errors.Is` when the visitor has no account, such as after
  it was deleted (E-RUN-029).
- `aicoded dev` has test visitors at `/_aicoded/visitor/login`: `vis_test`, `vis_no-email` and one
  for each visitor role, `vis_role-<role>`. In a script, send the cookie
  `aicoded_dev_visitor=vis_test`. See `guides/dev`.
- E-LINT-014 now also wants `visitor.Authenticated()` before a use of a visitor's `ID` or `Name`.
  The new E-LINT-016 refuses a visitor's `Email` compared, looked up or passed on where
  `EmailVerified` is not checked; an `INSERT` or `UPDATE` that stores both passes.
- Other new codes: E-MAN-035 (`login`), E-MAN-036 (`roles`), E-MAN-037 (`visitors` without public
  pages), E-MAN-038 (`visitors` that no page uses), E-MAN-039 (a visitors' page without `visitors`,
  or with a role it does not declare) and E-MAN-040 (an `access` entry for visitors that
  `aicoded generate` would not write); E-GEN-061 to E-GEN-063 (`<ssr:access>` for visitors with
  another role, on one path with a rule for employees, or `visitor="optional"` on a layout with
  pages below); E-RUN-030 (visitor login in an app built with a framework older than v0.26.0) and
  E-RUN-031 (a visitor without the visitor role a page asks for).
- With `login: [google]`, `aicoded check` gives the note E-REL-052, which stops nothing: the app's
  owner or a security admin enters the client's keys on the app's *Sign-in* page in the console, for
  preview and for production. Tell the person so, and never ask for the secret in the chat. Without
  the keys the platform refuses the preview and the release with the same code.
- New codes of the platform for visitor login: E-GATE-054 to E-GATE-058 (why a release needs
  approval: the login, a visitor role, a visitors' page, a page that went to employees, a public
  page that recognises visitors), E-REL-051 (In your own cloud), E-REL-053 (a framework older than
  v0.26.0) and E-REL-054 (no platform client for `aicoded`), and E-RUN-032 to E-RUN-034 (a visitor
  who cannot sign in: login closed, keys refused by the provider, account blocked).
- `aicoded check` and `aicoded describe` take a permission list with `public: true` or `visitors`
  whose `access` section `aicoded generate` has not written yet, and so do `aicoded files put`, `ls`,
  `rm` and `drop`. They no longer stop with E-MAN-029 or E-MAN-038 when the app has such pages;
  `aicoded check --frozen` reports the list as out of date (E-CHK-001). `aicoded publish` still
  wants the generated files committed.
- `aicoded describe --json` has the new fields `visitor` and `visitor_roles` on each page.
- For runners: the runner protocol is version 5, with the service `VisitorsService` for role
  changes; versions 3 and 4 are still served. `manifest.Routes.Kind` tells employees', visitors',
  optional and public pages apart. `server.Providers.Visitors` stores the roles, and an app that
  declares `visitors` does not start without it. The viewer token of a visitor has `VisitorID`,
  `Name`, `Email`, `EmailVerified` and `Roles`, and no `Subject`.

- App code may import `compress/bzip2`, `compress/flate`, `compress/gzip`, `compress/lzw` and
  `compress/zlib`. `tasks/ship-data-files` reads a data file uploaded compressed with gzip,
  pinned by the sha256 of the compressed file, and bounds what it unpacks to with an
  `io.LimitedReader`. Pages and downloads need no compressing of your own: the framework
  compresses them, and drops a `Content-Encoding` header that a hook sets.
- Search and sharing tags may take values: `content` of `<meta name="description">`,
  `<meta name="robots">` and the `og:` and `twitter:` properties that `guides/template-syntax`
  lists, and `href` and `hreflang` of `<link rel="canonical">` and `<link rel="alternate">`. Such a
  `<meta>` has only `content` and `name` or `property`, such a `<link>` only `rel`, `href` and
  `hreflang`; `ssr:if` and `ssr:for` do not count. Write `twitter:` tags with a value under
  `property`. Every other attribute of `<meta>` and `<link>` stays fixed (E-GEN-027), and a live
  value in these tags is E-GEN-034. `og:url`, `og:image`, `twitter:image` and `href` are escaped
  as links, so a path passes too, but crawlers need a whole address: the new `web.AbsURL(r, path)`
  gives it on the host the request came to, and refuses a path that does not start with a single
  `/` (E-WEB-012). On the platform, from a runner of v0.26.0 on, that host is the address the
  runner served, in lower case and without a port, whatever the client sent. The new task is
  `tasks/search-and-sharing-tags`.
- `<ssr:json name="x" value="data" type="ld+json"/>` renders JSON-LD, `<script
  type="application/ld+json">`, which search engines read; `type` takes no other value
  (E-GEN-033).
- An app with public pages may serve a sitemap of them at `/sitemap.xml`: write `func (p *DP)
  Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error)` on
  the root page's data provider, in `pages/` (E-GEN-060). It returns paths of public pages, each
  with `LastMod`, `Alternates` in other languages and `Images`; the framework writes the XML with
  addresses on the host asked. A path that is not of a public page is E-WEB-013, more than 50,000
  pages or 52,428,800 bytes E-WEB-014, and either answers 500 with no sitemap. It runs with no
  viewer and once at a time for each release and host; only the `ETag` and `Cache-Control` it sets
  reach the answer. `aicoded generate` writes `"/sitemap.xml": {public: true}` into the permission
  list, which an app without `public: true` under `audience` fails (E-MAN-028). The sitemap is a new
  public page, so the release that adds it needs an approval card. Name it in `robots.txt` by its
  whole address. A sitemap protects nothing: access rules do. The new task is `tasks/sitemap`.
- For runners: `manifest.SitemapPath` is `/sitemap.xml`, the public entry of the access map that is
  no page: it alone makes no app one with public pages. On the platform, from a runner of v0.26.0
  on, a request for it is no page view.

- A page can answer with a file. Return `web.Download(name, data)` from its `Data`, `Init<Form>` or
  `Process<Form>`, where `web.Redirect` may stand: opening the address of the page saves `data` as
  `name` and never shows it. The type comes from the extension of `name`; `.html`, `.svg`, `.js` and
  any other that is not in the list of `guides/web-api` go out as plain bytes. A `Guard`, a
  `DefaultRoute` and a page call cannot return it (E-WEB-010), a name is 1 to 255 bytes with no `/`,
  `\` or control character (E-WEB-008), and a file at most 32 MiB (E-WEB-009). A spreadsheet runs a
  cell that starts with `=`, `+`, `-` or `@`, and many split the file at `;` too, so put a `'`
  before such a sign in text that people typed, as `tasks/offer-a-csv-download` shows. A new
  download on a public page needs an approval card, as any new public page.
- `pages/robots.txt` and `pages/favicon.ico` are served at `/robots.txt` and `/favicon.ico`, before
  any page, when the app has them. An app that already keeps a file there that cannot be served, such
  as a PNG named `favicon.ico` that a `<link>` shows, now fails with E-GEN-058: give it its true name,
  such as `icon.png`, also in the `<link>`, or convert it to an ICO file. In an app with public pages
  anyone reads them while those pages are open; in any other app they need the sign-in. `robots.txt`
  asks crawlers to stay away and protects nothing: access rules do. See `guides/assets`.
- An app may have its own error page: a folder `errorpage/` next to `pages/`, with an `index.html`
  that writes the whole document and reads the error as `failure`, a `web.Failure` with `Status`,
  `Title`, `Message` and `Path`. `aicoded generate` writes its `dataprovider.go`, whose `Data`
  returns nil. It shows for every error of a page, but not for assets, live connections, page calls
  and the runner's own pages. Show nothing on it that not everyone may see: no access rule or
  approval card covers it, so it cannot reach the app's data. Its `NewDP()` takes no `*deps.Deps`,
  and the new rule E-LINT-015 refuses, in `errorpage/` and in every package of the app that it
  imports, `database/sql` and each building block but `web`, `auth` and `telemetry`. A value of its
  own comes from the error, the request, the viewer or a constant of the app; the rule does not see
  data, or a function that reads it, which other code hands over at run time, so never do that. It
  takes no forms, calls, live values or access rule (E-GEN-059), and when it fails or takes over 2
  seconds the framework's page shows (E-WEB-011). Without the folder nothing changes. The new task
  is `tasks/own-error-page`.
- On the platform, from a runner of v0.25.0 on, downloads, `/robots.txt` and `/favicon.ico` are no
  page views, and visitors of an app with public pages read the two files also where a page
  `/{name}` at the root needs a sign-in. An earlier runner asks them to sign in there.
- For runners: `manifest.MatchRoute` and `Routes.Match` return `TargetAssets` for `/robots.txt` and
  `/favicon.ico`, whether or not the app has the file.
- A publish of a history rewritten without a secret passes the `secrets` step on the platform at
  once. The secret in the commits left out is the new note E-GATE-053; before, it was E-GATE-019 and
  stopped that publish.

## v0.22.0

- A public page may be kept by browsers and other caches. Set `ETag` with `w.Header()` in its `Data`
  hook, from a version of everything the page shows: the framework adds the release to it, sends
  `Cache-Control: no-cache` with it, and answers 304 with no page when the browser already has that
  one, after the hooks ran. `Cache-Control`, such as `public, max-age=300`, is sent as set, and such
  a copy outlives a publish and the closing of the public pages. Both were replaced by `no-store`
  before, and still are on pages behind sign-in, error pages, redirects, answers to a `POST` and
  answers that set a cookie, which also lose `ETag`, `Last-Modified` and `Expires`. A runner from
  v0.24.0 holds every app to the same. The new guide is `guides/caching`.
- Pages of 1 KiB or more go out gzipped to a browser that accepts it, with nothing to set, unless
  another site could learn from the length what the page says to this person: a page behind sign-in,
  or one asked for with a cookie of the app's, is compressed only for a request with
  `Sec-Fetch-Site: same-origin` or `none`. Every page carries `Vary: Accept-Encoding`. A
  `Content-Encoding` or `Content-Length` that a hook sets is dropped.
- In an app with public pages, a path that matches no page answers 404 to anyone, with no sign-in:
  in `aicoded dev` from this version, and on the platform with a runner from v0.24.0, without
  publishing again. It counts against the limits of the public pages, and answers 403 with E-RUN-019
  while they are closed. A folder above a page behind sign-in still leads to the sign-in. A layout
  with no rule of its own and only public pages below it answers 401 when it is opened itself: give
  it `role="public"`.
- For runners: `manifest.Routes` has the method `Unknown`, which tells whether a path matches no
  page and has no page behind sign-in below it. A runner forwards such a path of an app with public
  pages with a viewer token that names no one.

## v0.21.0

- Data files: data that an app only reads and that is prepared elsewhere, such as statistics of
  several hundred MiB, reaches one of its file stores through a release. `aicoded files put
  [--local] [--dev <folder>] <store> <file> <name>` uploads the file into the app's uploads on the
  platform, copies it into the store of the `aicoded dev` that runs for the app's folder, or for the
  folder above it that `--dev` names, and pins it in `.aicoded/files.json`; commit
  that file and publish, and the preview, then the release, copies each pinned file into its store
  before the app starts. `aicoded files ls [--uploads]` shows the pins and the uploads,
  `aicoded files rm <store> <name>` unpins a file and `aicoded files drop <sha256>` deletes an
  upload that nothing keeps. Only the app's owner uploads, with the new scope `app:<id>:files`,
  which a sign-in gets at its next refresh, and only once the app was published (E-PUB-019). Data files are only for apps Hosted by us for now. The
  app starts without them, in the simulated attacks and in `aicoded dev` on another computer too:
  load them in the background with `filestore.Open`, which streams, and serve pages until they are
  there (`tasks/ship-data-files`). A name always holds the same content; unpin a file before the
  app removes or replaces it, and remove old files with `filestore.Remove`. `aicoded check` checks
  `.aicoded/files.json`. A preview that cannot start because of its data files or its signature
  (E-RUN-016, E-RUN-024 to E-RUN-026) stops trying until it is started again or gets a new
  publish; the reason is the preview's `trouble`, which the `release_status` tool tells, and
  `aicoded status <id>` prints `Preview trouble: <reason>` (`preview_trouble` in `--json`). New codes: E-FILE-004,
  E-FILE-005, E-PUB-028 to E-PUB-033, E-REL-050 and E-RUN-024 to E-RUN-026; E-REL-041 now names
  the feature that needs a newer runner.
- For runners and the platform: `manifest.CheckPinsSHA256` checks a list of pinned files as
  `ReadPins` checks `.aicoded/files.json` and only then returns its canonical hash, so that a
  verifier never hashes a list whose names would collide in the canonical lines.
- `aicoded dev` runs apps on Linux and macOS only, and `aicoded check` runs the tests there only.
  An app and its tests get none of the files `aicoded` inherited from your shell or your AI
  assistant; where `aicoded` cannot keep them, it starts nothing and fails with E-CLI-015 (new
  code).

## v0.20.0

- `aicoded login --begin` takes the organisation: `--org <organisation>`, else the one the
  current folder's `.aicoded/platform.json` names; with neither it fails with E-CLI-014. It
  prints `challenge: <challenge>` and a next step that names the organisation: call `cli_login`
  with that `org` and the challenge, then run `aicoded login --code <code>` within a minute.
  `--code` signs in only to that organisation: a code given for another one fails with
  E-CLI-013, and `aicoded` keeps nothing. A `--begin` run by an older `aicoded` fails with
  E-CLI-013 too; run `aicoded login --begin --org <organisation>` again and ask for a new code.
  `--code` still excludes `--org`.

## v0.19.0

- `aicoded mcp` is gone: it fails with E-CLI-012. Connect the assistant to the aicoded.cloud MCP,
  at `https://api.aicoded.cloud/mcp`, as `guides/assistant-setup` shows, and run the `aicoded`
  CLI in its shell, as the v0.18.0 entry below maps each local tool. The dev UI's MCP setup page
  is now "Connect your assistant", with the setup of Claude Code, Codex and Cursor.

## v0.18.0

- The aicoded.cloud MCP, at `https://api.aicoded.cloud/mcp`, is where an AI assistant starts. It
  signs the person in with OAuth, once for every organisation where they are a builder, and has
  the tools `orgs`, `apps`, `app_create`, `cli_login`, `release_status`, `release`,
  `preview_start`, `preview_end`, `logs`, `traces`, `trace`, `health` and `howto`. Each tool that
  acts in an organisation takes `org`, its slug from `orgs`; with several, ask the person which
  one, and name one that `orgs` marks `new` to the person before using it. `app_create(org, name)` returns the steps of a new app and records nothing; `release`,
  `preview_start` and `preview_end` take `publish` or `app` as `aicoded release`, `preview` and
  `preview end` do; `logs`, `traces`, `trace` and `health` read `env` `preview` or `production`.
  No tool runs a shell or takes a path: `check`, `dev`, `what-broke`, `describe` and `publish` run
  with the `aicoded` CLI in the assistant's shell. New codes: E-MCP-001 (no access to an
  organisation of that name, the same text whether or not it exists), E-MCP-002 (more than 120
  calls a minute), E-MCP-003 (more than 10 sign-in codes an hour), E-MCP-004 (an app name someone
  else owns), E-MCP-005 (not an app name), E-MCP-006 (a refusal of the platform with no code of
  its own), E-MCP-007 (an argument that is not valid) and E-MCP-008 (an app you do not own, the
  same text whether or not it exists). `guides/assistant-setup` connects Claude Code, Codex and
  Cursor, and `guides/remote-mcp`, which replaces `guides/mcp`, lists the tools and the flows.
- The platform names one framework version as the current one. Every `howto` answer starts with
  `Docs of aicoded <version>.`, and `app_create` names
  `go install aicoded.dev/framework/cmd/aicoded@<version>`: install it when `aicoded version`
  prints another, and upgrade an older app first, with `go get aicoded.dev/framework@<version>`
  and `go mod tidy`; a publish of a version the platform no longer builds fails with E-GATE-007.
- `aicoded mcp` is deprecated and goes in the next release; its instructions now start by saying
  so. Connect the assistant to the aicoded.cloud MCP and run the CLI in its shell instead: the
  local tools `app_create`, `check`, `preview`, `what_broke`, `describe`, `mail_list`, `mail_get`,
  `mail_receive` and `publish` become `aicoded init --org`, `aicoded check`,
  `aicoded dev --detach` and `aicoded dev restart <app>`, `aicoded what-broke`, `aicoded describe`,
  `aicoded mail list`, `mail get` and `mail receive`, and `aicoded publish`; `logs`, `traces` and
  `trace` of `aicoded dev` become `aicoded logs --env dev` and `aicoded traces --env dev`; and
  `release_status`, `release`, `preview_end` and the platform's `logs`, `traces`, `trace` and
  `health` become the MCP's tools of those names, with `org`. `preview_publish` becomes the MCP's
  `preview_start`, and `release_status` takes `publish` where it took `id`. The MCP's
  `release_status` does not delete the draft a passed publish carried: `aicoded status <id>` in
  the app's folder or the next `aicoded publish` does.
- `aicoded init --org <organisation> <name>` also writes `.aicoded/platform.json`,
  `{"platform": "<address>", "org": "<organisation>"}`, which names the app's organisation and is
  committed with the app; without `--org` it writes none. `aicoded org <organisation> [dir]`
  writes it in an existing app folder, and refuses a folder without `aicoded.yaml`. No other
  command writes it. A file `aicoded` cannot read, such as a link, one over 4 KiB or one that is
  not one JSON object with a platform and an organisation, is E-PUB-027; rewrite it with
  `aicoded org`.
- `aicoded what-broke [--app <name>] [--json]` prints the problems of failed apps, the last error
  log lines and the last failed spans of the running `aicoded dev`. `aicoded mail list <app>`,
  `mail get <app> <id>` and `mail receive <app> --from <address> --subject <subject> --text <text>`
  read and fill its mail catcher. `aicoded logs --env dev` and `aicoded traces --env dev` read its
  logs and spans of one app, as `--env preview` and `--env production` read the platform's; with
  `--trace <id>` and no `--app`, `traces --env dev` shows every app's spans of the trace, each after
  its app, and `--json` gives each span's `app`. `--contains`
  is for logs in dev only; `--since`, `--until` and `--org` are for the platform only.
  `--env` is now `dev`, `preview` or `production`, and any other value is a usage error. Without a
  running `aicoded dev` they fail with E-DEV-022; run `aicoded dev --detach`.
- `aicoded dev --detach` runs `aicoded dev` in the background, waits until no app is `starting`
  and prints `<name>  <state>  <address>` for each app, with its problems; it exits with 1 when
  an app failed, and `aicoded dev` keeps running. Its output goes to `dev.log` in the
  workspace's state folder, never in the workspace. `aicoded dev status` prints the same lines,
  `aicoded dev restart <app>` builds and starts one app again, and `aicoded dev stop` stops
  `aicoded dev`. Without a running `aicoded dev` they fail with E-DEV-022; run
  `aicoded dev --detach`.
- `aicoded login --begin` prints `challenge: <challenge>`; give it and the organisation to
  `cli_login` of the aicoded.cloud MCP, then run `aicoded login --code <code>` with the code it
  gives, within a minute. It prints `Signed in to <organisation> as <email>.` and keeps the
  sign-in next to those to other organisations. A code that is not valid, or one without a
  current `--begin`, fails with E-CLI-013; run `aicoded login --begin` again and ask for a new code.
- `aicoded login` keeps a sign-in per organisation next to the others; signing in to an
  organisation again revokes only its own sign-in before. `aicoded whoami` prints one line per
  sign-in, `<org>  <email>  <scopes>`, or `<org>  <code>: <message>; fix: <fix>` for one that does not
  work, and `--json` prints an array, with `org`, `error` and `fix` for one that does not work; it
  exits with 1, printing the first failed sign-in's error, only when no sign-in works.
  `aicoded logout --org <organisation>` signs out of one organisation, and `--all` out of every
  one. A sign-in the platform no longer refreshes is deleted; its organisation is no longer
  remembered.
- Bare `aicoded login` and `logout` no longer reuse the last organisation: they use the one the
  current folder's `.aicoded/platform.json` names, and without the file fail with E-CLI-014; pass
  `--org <organisation>`. `publish`, `release`, `status`, `preview`, `preview end`, `logs`,
  `traces` and `health` use the sign-in of the organisation the app's `.aicoded/platform.json`
  names, else the only one kept, and take `--org` to name it (E-PUB-023 to E-PUB-026). So do the
  published migrations that `aicoded dev`, `aicoded check` and the MCP tools fetch, for each app
  from its own folder's file.
- `aicoded` sends its version to the platform with every request, in the header
  `Aicoded-CLI-Version`, and `aicoded version` prints the version it was installed with, or
  `(devel)`. A platform that no longer accepts this `aicoded` refuses it with E-CLI-011, whose
  message names the `go install` command of the version to install; the sign-in is kept.

## v0.17.0 and earlier

- Your domain: `domains` in the permission list lists the app's own addresses under the
  organisation's domain, `production` for the app's and `preview` for its preview's, such as
  `domains: {production: [rooms.acme.example], preview: [beta.rooms.acme.example]}`. Each list
  holds at most 10 lower-case host names, each listed once in `domains`; `aicoded check` refuses
  anything else with E-MAN-034, and checks only how each is written. Write `domains` only with
  addresses the person gives, after an admin verified their domain on the console's Domains page.
  On the platform, a publish or release fails for an address not under a domain the organisation
  verified (E-REL-046) or that another app uses (E-REL-047), and a release is refused when In your
  own cloud has no room for another address (E-REL-048), when another customer of Hosted by us
  holds it (E-REL-049), or on a runner older than v0.19.0 (E-REL-041). Each new address needs an
  approval card (E-GATE-052); removing one does not. Our address redirects to the first live
  address of `production`, and `Live at` and `url` give it. E-ORG-007 refuses removing a domain
  while apps list addresses under it. `aicoded describe` prints `domains` and `preview domains`,
  and `domains` in JSON. `guides/permission-list` tells how, under "Your domain".
- Cookies: only cookies whose name starts with `__Host-`, byte for byte, reach the app, on every
  address, on the platform and in `aicoded dev`. Each cookie the app sets whose name does not
  start with `__Host-` is dropped, and the drop is logged with E-RUN-023 and the cookie's name,
  never its value. An app that kept such a cookie past E-LINT-012 with `//nolint` loses it: name
  it `__Host-...`, with `Path=/` and `Secure`, and no `Domain`.
- For runners and the platform: `manifest.Domains`, with `Production`, `Preview` and `All`,
  `manifest.Manifest.HasDomains`, and `manifest.ValidDomain`, the rule for a name in `domains`.

- Public pages: `<ssr:access role="public"/>` opens a page to anyone on the internet, without
  signing in. It stands alone (E-GEN-056), every rule above the page must be `role="public"` too
  (E-GEN-057), and a public page has no `Guard` (E-GEN-032 now says so on a public page). The
  permission list says `public: true` under `audience`, and `aicoded generate` writes
  `public: true` in the `access` entry of each public page, a public layout's own URL included.
  New codes: E-MAN-027 (a public entry with other rules), E-MAN-028 (a public entry without
  `audience.public`), E-MAN-029 (`audience.public` without a public page), E-MAN-030 to E-MAN-032
  (public pages with `external`, a `connector:` source, or calls between apps), E-MAN-033 (a page
  that is not public with no `internal` entry), E-RPC-015 (the runner refuses calls to and from an
  app with public pages) and E-LINT-014 (below). E-MAN-024 now means an `audience` that lists no
  one and has no `public: true`. On a public page `auth.Viewer(ctx)` is the zero viewer, even for
  an employee who is signed in; a public layout must show nothing it would not show to anyone. On
  the platform the app's type must allow public pages, such as *Public site* (E-REL-043), the
  organisation must turn on *Public pages allowed* (E-REL-042), the app needs this framework or a
  newer one (E-REL-044) and a server whose runner serves public pages (E-REL-041), every new
  public page needs an approval card (E-GATE-051), public pages with an outside audience, an
  outside source, calls between apps or mail outside the organisation are *Not allowed*
  (E-REL-045), and the runner limits what visitors do. `guides/access`, `tasks/public-form` and
  the example event-signup show how.
- `public` is now a reserved role name: `role="public"` makes a page public. An app that named a
  role of its own `public` gets E-MAN-028 on its next `aicoded generate`; rename the role to keep
  the page private, rather than adding `public: true` under `audience`.
- E-LINT-014 is a new rule that existing apps may now fail on their next publish: check
  `viewer.Authenticated()` before using `Subject` at all. A comparison, with `==` or `!=`, in a
  `switch`, or with `strings.EqualFold` or `strings.Compare`, may allow with
  `viewer.Authenticated() && viewer.Subject == owner`, refuse with
  `!viewer.Authenticated() || viewer.Subject != owner`, or come after a return when
  `!viewer.Authenticated()`. The other way round,
  `viewer.Authenticated() && viewer.Subject != owner`, is refused, since it lets a visitor who is
  not signed in through. Every other use of `Subject`, such as a query argument
  (`WHERE id = ? AND author = ?`), a call of the app's own function, an assignment, a composite
  literal or a `return`, comes after `if !viewer.Authenticated() { return web.Forbidden() }` in
  the same function, or in its `else`; an app that passes the viewer's `Subject` to SQL or a
  helper without that return fails on its next publish. The viewer's `Name`, also empty for a
  visitor who is not signed in, is read in comparisons and as an argument of a call, such as a
  query or a helper of the app, but not of `fmt`'s print functions, `strings.ToUpper`, `ToLower`,
  `TrimSpace`, `Title`, `web.EscapeHTML` or `len`: an app that keys records on `viewer.Name`
  checks `viewer.Authenticated()` first, while one that only shows the name, as
  `data.Viewer = viewer.Name`, needs no check. A `Name` copied to a variable first and then
  passed to a query is not seen.
- `aicoded dev` has the persona `anonymous`, after the others, always: someone who has not signed
  in, who gets 401 on every page that is not public. Public pages are always served as anyone,
  whichever persona is chosen, and take a form post or a live connection only from the app's own
  address, or answer 403 with E-RUN-020, as the runner does. On the platform a public page answers
  403 with E-RUN-019 while the app's public pages are closed. E-DEV-021 also refuses a persona in
  `dev.yaml` named `anonymous`. `aicoded dev` checks a new app's permission list as
  `aicoded generate` will write it, so an app whose public pages are not in its `access` section
  yet starts. `aicoded dev` now removes, on every path, the headers a client sends that start
  with `Aicoded-` or `Aicoded_`, and its persona cookie, before a request reaches the app.
- On the platform, an app with public pages works within its app type's limits: a visitor over
  one gets 429 with E-RUN-022 (413 for a request body over the limit), a call to an outside
  service or a file write over the app's hourly limits fails with E-RUN-022, and a message over its
  mails per hour stops the app's mail, E-MAIL-015, until its owner resumes it. Previews and
  `aicoded dev` have no limits.
- `aicoded describe` prints `public audience: anyone on the internet` for an app with public
  pages and `page <path>  public` for each public page; in JSON, `audience.public` and
  `pages[].public` are `true`, and each entry of `routes` has `public`, with an empty `require`
  on a public page. In `pages`, a public page has no `require` at all.
- For runners: `runnerproto.SameOriginHeader`, `Aicoded-Same-Origin`, set to
  `runnerproto.SameOriginValue`, `1`, marks a request to a public page that came from the app's own
  site; the pages handler takes a public form post or live connection only with it.
  `viewer.Claims.Anonymous` marks the token of a visitor to a public page, with no subject, groups,
  roles or caller. `web.Access.Public` is a route's `role="public"`. `manifest.Routes.Public`
  reports whether a request path is a public page, and `manifest.Manifest.HasPublic` whether an app
  has public pages. Nothing changes for apps without public pages.

- `aicoded health [--env preview|production] [--since <time>] [--until <time>] [--app <name>]
  [--json] [dir]` and the MCP tool `health` (`app`, `env`, `since`, `until`) read an app's health
  on the platform, Hosted by us, with the sign-in and rights of `aicoded logs`: for each minute,
  or each hour of a longer or older time, its requests per second, the median, 95th and 99th
  percentile latency in milliseconds and the shares that failed and that were the client's error
  (4xx); for each page and outside service its requests, 95th percentile latency and failed share;
  and the requests the platform could not record. `--env` and `env` are `production` by default.
  The tool names its targets' kinds `page` and `outside service`, and `other` for a kind it does
  not know, and gives a latency that was not timed as null; `aicoded health` prints it as `—`. A
  time the platform keeps no health for is E-PUB-022, and an app In your own cloud E-REL-011.
  Health holds nothing about who used the app; `guides/telemetry` says what the platform records
  about each request.
- `server.Providers.OutboundLog` in `runnerproto/server` tells a runner of each request an app
  makes to an outside service when the call ends, whether or not a span is exported: an
  `OutboundCall` with the egress entry it matched (empty when refused before a match), the method
  (`OTHER` for one the runner does not send), the answer's status, the code of the error the app
  got and whether it failed, which it never did when the app's request was cancelled first, and
  did when a deadline the app set passed first. It never holds text the app wrote. Nothing
  changes for apps.
- `manifest.MatchRoute` gives runners the key of the `access` section whose page the pages
  handler serves at a request target, a page's `/__ws` included; `manifest.TargetAssets` for a
  path under `/_aicoded/assets/`, and `manifest.TargetOther` for any other path. It never returns
  text from the path.
- `manifest.NewRoutes` compiles the keys of an `access` section once, and its `Match` returns what
  `manifest.MatchRoute` returns, for a runner that matches many request targets. Nothing changes
  for apps.
- `classes` in `data` of the permission list are optional and decide nothing: remove them, and
  never write them, unless a release was refused with E-REL-041, a server whose runner is older
  than v0.16.0; then keep them until the platform's operator updates that runner. A source is
  listed by its name alone, such as `- source: sqldb`. Your security admin sets the class of each
  outside source, such as a connector, in the console; the app's own database and file stores
  are protected by who may open the app and each page, and by where data may leave it. `aicoded
  check` notes each source that still lists `classes` (E-MAN-026, which does not stop a check or a
  publish); a class outside `public`, `internal`, `confidential` and `personal` is still
  E-MAN-008, and `health`, `hr` or `card` still E-MAN-024. The fixes of E-MAN-008, E-MAN-010 and
  E-MAN-011 no longer ask for classes. The note E-DATA-002 on a new data class is no longer
  reported. An outside source with no class in the source registry *Needs approval*
  (E-GATE-049). A publish whose list names a connector (E-REL-040), calls between apps
  (E-REL-007) or a schedule (E-REL-017) fails when the platform decides on its release, at the end
  of the delivery pipeline, with no preview and no approval card; one with `audience.external`
  passes and can be previewed, and a request for its release is refused (E-REL-004). A *Pre-approved* publish that waits for the platform's setup, as for a runner older than
  v0.16.0 (E-REL-041) or a setting with no value (E-REL-022), keeps `release.state` `due` with
  `release.reason` saying why, and `aicoded status` prints `waiting to go live: <reason>` instead
  of `going live`: for a setting or secret with no value (E-REL-022) and a building block the
  server's target does not offer (E-REL-011) the reason says which; for the rest of the platform's
  setup it is the code and `the platform is not ready to release it yet; it goes live by itself once
  the platform's operator fixes it`. An app whose `go.mod` requires
  `aicoded.dev/framework` older than v0.14.0 is checked by the delivery pipeline with that
  framework, which still needs classes: there `aicoded check` gives no E-MAN-026 and reports a data
  source without classes as E-MAN-008, fixed by `classes: [internal]` or by updating the framework.

- Every publish that passes is held for its owner's preview: it does not go live, and has no
  approval card, until its owner asks for its release (`release.state` `held`, the text
  `Held for preview, not live: its owner asks for its release with aicoded release <id>.`, and the
  note E-REL-039 for older `aicoded`, which this one leaves out). `aicoded publish` starts the
  preview itself, prints its address and a line on its limits, and exits with 0 even when the
  preview does not start; over MCP, `release_status` of a held publish says in `next` to call
  `preview_publish` unless its preview runs or the person ended it, then to give the person the
  preview's address. Its output never tells the reader to release:
  `It is not live. When the app's owner asks for its release: aicoded release <id>.`
  `aicoded release <id>`, or the new tool `release` with `publish`, asks for the release: the
  platform decides again, and the publish goes live, waits for an approver or is refused; calling it
  again shows the publish as it is. Call `release` only when the person asks.
  `aicoded publish --release`, or the `publish` tool with `release: true`, skips the preview and
  asks for the release at once: pass it only when the person asks to publish straight to production.
  `--preview` is gone. A held publish that *Needs approval* says
  `It will need approval once you ask for its release.` A new publish replaces one waiting for
  approval or going live, and says so: `This publish replaced <id>, ...`, `release.replaced`.
  E-REL-037 refuses the release of a publish that is not held, or one asked for by the platform's
  operator; E-REL-038 one that a newer publish superseded; and E-PUB-007 of a held publish's commit
  has the fix to preview it with `aicoded preview <id>`, and to release it only when the owner
  asks: `aicoded release <id>`.
  The preview reaches no outside service that production does not reach yet, keeps its mail in the
  console and keeps its first end. A declined card says
  `Publish again and ask for its release to get a new approval card.` The `release` tool is marked
  destructive. `aicoded` always sends `release`; an older platform refuses it, which is E-CLI-010.

- Never open, print or copy `dev.yaml`, `credentials.json` or any other file of `aicoded`'s
  config folder: they hold passwords and keys. `AGENTS.md` and the MCP server's instructions say
  so; `describe` tells what you need from them, and `aicoded whoami` the organisation and the
  sign-in.

- `aicoded describe` and the `describe` tool give each app's local setup in `dev.yaml`, as
  `local` in JSON and `local` lines in text, as `aicoded dev` run in the described folder uses it:
  whether `dev.yaml` holds a workspace for that folder (a `note` names a folder above it that has
  one), whether `mysql:` is set for an app that declares `sqldb`, the personas with their roles and
  groups, and each setting and secret of the permission list with whether it has a local value.
  They never show a value, the MySQL DSN included; a `dev.yaml` that `aicoded dev` refuses shows as
  `problem`, with its code.

- Once a release is live, `aicoded publish` and `aicoded status` print `Live at <address>`, and
  `release_status` and `aicoded status --json` give the address as `release.url`, such as
  `https://room-maintenance.acme.apps.aicoded.cloud/`. Tell the person that address; never work
  one out from the app's name. A platform older than this `aicoded` sends none.

- E-ORG-001 to E-ORG-006: the deletion of an organisation by the platform's operator, with
  `admin orgs delete`. Apps and builders do not meet them: an organisation being deleted refuses
  every sign-in, publish and preview, and its apps stop.

- `go install aicoded.dev/framework/cmd/aicoded@latest` installs the released `aicoded`, from
  v0.11.0 on; `aicoded init` of a released `aicoded` writes its framework version into `go.mod`
  with no `replace` line, so the app publishes as it is created.

- On the platform, In your own cloud and Hosted by us alike, `ReadDir` of a folder of a file store
  with more entries than the runner lists is E-FILE-003; the bound differs by where the app runs.
  Where the runner lists a folder to remove it, `Remove` of such a folder is E-FILE-003 too. Keep
  fewer files and folders directly in one folder: spread them over folders below it.

- A `mailer.Get` can be refused with E-MAIL-010 while other reads of the mailbox are under way:
  read the message again.

- In a preview, E-OUT-001 has the fix "release the app with this host first: a preview reaches
  only the hosts the app's live release reaches; the app type decides whether that needs
  approval"; outside a preview its fix stays "add the host to egress in aicoded.yaml".

- E-REL-017 refuses `egress` only for an app built with a framework older than v0.10.0, with the
  fix "update aicoded.dev/framework to v0.10.0 or newer and publish again"; the platform releases
  outside services of v0.10.0 and newer. It still refuses `schedule`. A preview reaches only the
  hosts of the app's live release, each with the same key bound the same way (E-OUT-001).

- E-GATE-048 is a note of the step `decision`, a reason a release *Needs approval* whatever the
  app type allows: a key that `egress` binds to an outside service is new, or its secret, header
  or prefix differs from the live version's. The approval card says
  `the key <secret> goes to <host> in <header>`, then `after "<prefix>"` when the binding has a
  prefix. A host beyond the app type is still E-GATE-042, alone or with a key.

- `aicoded dev` sends an app's requests to outside services to the real service, with the
  platform's checks of the permission list and its limits: a host that resolves to a private or
  local address, such as loopback, a private network, link-local or cloud metadata, is E-OUT-003,
  and the key that `egress` binds to a host comes from the secret's value in `dev.yaml`. The
  platform's runner also refuses its server's own and the platform's addresses; `aicoded dev`
  does not refuse the computer's public addresses. During the delivery pipeline's simulated
  attacks, every request to an outside service is E-OUT-008: they never call outside services. The Traces page shows a span `outbound` for each request, with the host, the method,
  the status and the bytes, never the path, the headers or the key. The guide `guides/outbound`
  and the recipe `tasks/call-an-outside-service` describe the block; keep the client of
  `outbound.Client()` in an unexported field of `Deps`, which AGENTS.md now says too.

- Runner protocol 4 adds requests to outside services: `OutboundService.Do` on `runner.sock`
  takes a method, a URL, headers in order and a body, and answers with the status, headers and
  body. The runner sends only `https` to port 443 of a host that `egress` lists (E-OUT-001,
  E-OUT-002), never to the platform's own hosts (E-OUT-003), with a body up to 10 MiB each way
  (E-OUT-004, E-OUT-005), 30 s for the whole request (E-OUT-006) and 16 requests under way at
  once per instance (E-OUT-007). It sends only GET, HEAD, POST, PUT, PATCH, DELETE and OPTIONS
  (E-OUT-002). It drops the hop-by-hop headers, `Host` and `Content-Length`, refuses a header name
  that is not a token or a value with a control character such as CR, LF or NUL (E-OUT-009),
  passes the response headers on sorted by name, follows no redirect, and puts a key that
  `egress` binds to the host in its header in place of the app's. A service it cannot reach is
  E-OUT-008. `secrets.Get` of a bound key is E-RUN-015. A runner of this framework still
  serves protocol 3, apps of v0.7.0 to v0.9.0, unless their permission list declares `egress`
  (E-RUN-014); any other version is E-RUN-002. `runnerproto` adds `MinProtocolVersion` (3),
  `MaxOutboundBody` (10 MiB), `MaxOutboundRequests` (16) and `OutboundDeadline` (30 s);
  `runnerproto/server` adds `Providers.Outbound`, the `Outbound` provider, and `Options.Egress`,
  which replaces the manifest's `egress` for a preview. `runnerproto/egress` is the client behind a
  runner's `Outbound` provider: it resolves the host for each connection, refuses the request when
  any address of the answer is denied (`egress.Denied`, the base list, plus `Options.Deny`), dials
  only an address it checked and follows no redirect; `CloseIdleConnections` makes the next
  request to each host resolve and check it again.

- The building block `outbound` calls outside services: `outbound.Client()` returns an
  `*http.Client` whose requests go to the runner over runner protocol 4. Build each request with
  `http.NewRequestWithContext` and the context of the request or job it serves (E-RUN-004
  without it); a request body over 10 MiB is refused before it is sent (E-OUT-004), the client
  follows no redirect, and a runner's refusal comes back as its coded error, E-OUT-006 for a
  request over 30 s among them. The client's own `Timeout` is 35 s, for a runner that does not
  answer. E-LINT-009 now lets app code use `http.Client` as `*http.Client`, `NewRequest`,
  `NewRequestWithContext`, `NoBody` and `Response`. It refuses, with the fix "call outside
  services with outbound.Client(), which goes through the runner", a client the app makes
  (`http.Client{}`, `new(http.Client)`, `[]*http.Client{{}}`) and the client names of `net/http`
  (`Get`, `Post`, `Head`, `PostForm`, `DefaultClient`, `DefaultTransport`, `Transport`). It
  refuses, with the fix "use the client from outbound.Client() as it is: build requests with
  http.NewRequestWithContext and send them with its Do method", an `http.Client` held by value and
  anything done to the client `outbound.Client()` returns: its fields, its `Get`, `Head`, `Post`
  and `PostForm` methods, `*c = ...`, turning it into an interface value or passing it as a type
  argument. A declared module still may not use `http.Client` and the other names (E-LINT-003).

- An `egress` entry is a host alone, as before, or a mapping that binds a key to the host:
  `{host: api.partner.example, secret: partner_api_key, header: Authorization, prefix: "Bearer "}`.
  The runner adds the secret's value, after the prefix, in the header of every request to the
  host, so the app never reads it. The secret is declared in `secrets`; a bad binding is
  E-MAN-025, and an unknown key in an entry E-MAN-014. Each host is listed once, alone or with a
  key, and the platform's own hosts, such as `aicoded.cloud`, `aicoded.dev` and their subdomains,
  are refused (E-MAN-018). In Go, `manifest.Manifest.Egress` is a `[]manifest.Egress` of `Host`,
  `Secret`, `Header` and `Prefix`; `EgressHosts`, `Binding`, `BoundSecret` and
  `manifest.PlatformHost` read it. The canonical form and hash of a permission list whose
  entries are hosts alone are unchanged; a binding is an object in it, sorted by host.
  `manifest.Diff` lists each host added or removed as before, then each key binding that changed,
  keyed by its host, as `secret <name> in <header>` with ` after "<prefix>"` when it has one.
  `aicoded describe` lists the bindings, with the secret's name and never its value.

- `aicoded preview <id>` and the MCP tool `preview_publish {publish}` run a publish that passed as
  its app's preview on the platform, at `<app>.<organisation>.preview.aicoded.cloud`, for 14 days
  from its first start; a newer publish replaces the version it runs. `aicoded preview end [dir]`
  and the tool `preview_end {app}` end it and delete its data. Only the app's owner does either,
  with the new builder scope `app:<id>:preview`, and only when the person asks; the person picks up
  to five people to see the preview in the console, and the AI assistant invites no one. The local
  `preview` tool of `aicoded dev` is unchanged. See the guide `guides/publishing`. A sign-in made
  before has no `app:<id>:preview`, and `aicoded preview` gets it by refreshing the sign-in once,
  as `aicoded publish` does for a new app.
- E-RUN-006 is also the page of a person of the organisation whom an app's preview does not admit:
  anyone but its owner, the people the owner picked, and the approvers of the app's waiting
  approval card. Its fix then asks the app's owner to add the person to the preview's viewers.
- E-REL-029 refuses a preview of a publish that has not passed its checks or whose approval card
  was declined, and E-REL-030 one whose permission list declares a setting or a secret with no
  value set for the preview. E-REL-031 refuses the owner a sixth person to see the preview, in the
  console. E-MAIL-011 refuses a preview's message over 1 MiB: a preview sends no mail, and keeps
  each message for the app's owner to read in the console.
- E-REL-009 also refuses the platform's operator the purge of a publish that the app's running
  preview runs.
- E-REL-028 refuses the platform's operator `admin secrets put` and `delete` for an app of another
  organisation: the app's owner or a security admin sets its values in the console.
- After `Declined by <email>: <reason>.` and `Publish again to ask for a new approval.`,
  `aicoded publish` and `aicoded status` print `If it changed the schema, put the changes you still
  want back in .aicoded/migration.sql: they left the app's migrations.`: a declined publish's
  schema changes leave the app's migrations, and the draft was cleared when it passed. A publish
  made on top of them before the decline fails at its step `migrations` with E-MIG-004.
- E-GATE-047 also counts a function that gains `apps=true` or its first `role=` as open to more
  callers.
- E-REL-022 refuses a rollback, too, to a release whose permission list declares a value deleted
  since. A setting deleted while a release runs reaches the app as an empty string at its next
  start.
- Settings and secrets get their production values in the console, from the app's owner or a
  security admin. E-REL-005 now refuses only secrets on a target that does not keep them:
  settings are released. E-REL-022 refuses a release whose permission list declares a setting or
  a secret with no value set, and lists the names. E-RUN-011's fix now asks the app's owner or a
  security admin. See the guide `guides/settings-and-secrets`.
- E-REL-023 refuses the platform's operator a release or a rollback that *Needs approval*: such a
  release goes live only through an approval card in the console. E-REL-024 to E-REL-027 refuse
  an approval of a card: by the publish's builder (024), after a sign-in more than five minutes
  old (025), of a card that changed since it was opened (026), and by a person outside the app
  type's approver group (027).
- E-GATE-047 is a note of the step `decision`, a reason a release *Needs approval*: a function of
  `rpc/` that the live version has is open to more callers, through a new app in `caller=` or a
  `role=` that admits more viewers.
- E-RUN-013 is the page, with status 503, of an app whose new version did not start after a
  destructive schema change: the runner never starts the earlier version on the changed schema,
  and the app stays stopped until a fixed version goes live.
- When an approver declines a publish's approval card, `aicoded publish` and `aicoded status`
  print `Declined by <email>: <reason>.` and `Publish again to ask for a new approval.` after the
  decision, and exit 1. `aicoded status --json` and `release_status` carry it as `declined`, with
  `by`, `reason` and `at`; a platform that sends no `declined` leaves it out, and the publish is
  not declined.
- `migrate.Normalize` upper-cases only SQL keywords, types and functions, from a fixed list;
  every other word keeps its case, so `INSERT INTO Visitors` and `INSERT INTO visitors` no
  longer compare alike, while `create table` and `CREATE TABLE` still do.
- A publish that passes is decided on at once, against its app type (`class`; left out, it is
  `internal-tool`). `aicoded publish` and `aicoded status` print the decision before the status
  line: `Pre-approved by app type <type>: going live.` (then `live`), `Needs approval:` with a
  line for each reason and `An approver must approve it before it goes live.` (then
  `Released: live.`), `Released: replaced by a newer release.`, `Not allowed: <reason>.`,
  `Release failed: <reason>.` or `Not released: <reason>.`. `aicoded status --json` and
  `release_status` carry it as `release`, with `tier` (`R1`, `R2` or `R3`), `app_type`
  (`<name>@<version>`), `reasons`, `state` (`due`, `waiting`, `released`, `failed`, `replaced`,
  `refused` or `superseded`), `reason` and `live`; a platform
  that decides nothing leaves it out. The new guide `guides/app-types` explains app types, the decision, the
  group map and the source registry.
- E-GATE-039 to E-GATE-046 are notes of the new step `decision` that say why a release *Needs
  approval*: an audience group (039), a data class (040), a mail domain (041) or an outside
  service (042) beyond the app type, people outside the company (043), a destructive schema
  change (044), data that reaches mail in a new way (045), and a page open to more people than in
  the live version (046). Each page's fix says what an approver sees and how to stay
  *Pre-approved*. E-GATE-044 names the step as `<publish>#<index>` and never quotes its statement.
- E-REL-019 (an app type the organisation does not have), E-REL-020 (a group or a role its group
  map does not have) and E-REL-021 (a source its source registry classes `health`, `hr` or
  `card`) fail a publish when it is decided, and refuse a release the same way. Only the audience
  entry `everyone` needs no mapping; a role `everyone` or `group:everyone` must be mapped.
- E-REL-001 also refuses a rollback to a release that never went live, or that is live already.
- The delivery pipeline's step `migrations` (L9) lists each destructive statement of the draft as
  an E-MIG-003 note at its line, and passes; the publish then *Needs approval* (E-GATE-044).
- E-REL-004 now refuses only `audience.external`: groups in `audience.internal` are released.
  E-RUN-006 is now the page of a signed-in person whom the app's audience does not name. On the
  platform, `auth.Viewer` gives the group-map names the person is in, of those the app uses, as
  both `Roles` and `Groups`, checked again every 15 minutes.

- A draft may hold destructive schema changes in a fixed set of forms: `DROP TABLE [IF EXISTS]`,
  `DROP INDEX … ON`, `RENAME TABLE`, `TRUNCATE [TABLE]`, and `ALTER TABLE` with `DROP [COLUMN]`,
  `DROP INDEX`/`KEY`/`FOREIGN KEY`/`PRIMARY KEY`/`CHECK`/`CONSTRAINT`, `MODIFY`, `CHANGE`,
  `RENAME TO`/`AS`/`COLUMN`/`INDEX`/`KEY`, or `ALTER [COLUMN] … SET DEFAULT`, `DROP DEFAULT`,
  `SET VISIBLE` or `SET INVISIBLE` clauses. E-MIG-003 is now a note at the statement's line, which
  `aicoded check` shows without failing the app, and `aicoded dev` applies the statement to the dev
  database. Its fix: the release needs an approval, and the app stops briefly while the change is
  applied. Every other `DROP`, `RENAME`, `TRUNCATE` or `ALTER`, such as `DROP DATABASE`,
  `DROP VIEW` or `ALTER TABLE … ENGINE`, and any statement on `aicoded_migrations`, is E-MIG-002.
  E-MIG-007 refuses a rollback to a release before a destructive change that ran in production:
  release a newer publish. `migrate.Classify` returns `migrate.Destructive` for the destructive
  forms, `migrate.Destructives` and `migrate.Notes` find them, and `migrate.Apply` takes a fourth
  argument, `destructive`, without which it refuses a destructive step with E-MIG-003.
- The permission list needs an `audience` that lists someone: one left out, or with neither
  `internal` nor `external` entries, is *Not allowed* (E-MAN-024). `aicoded init` writes
  `internal: [everyone]` under `audience`, and the examples state it. Give an app without one
  `audience:` with `internal: [everyone]`, or the groups that use it.
- Data classes are fixed: `public`, `internal`, `confidential` and `personal`, from the least
  sensitive to the most. Any other class is E-MAN-008, whose message lists the four, and `health`,
  `hr` and `card` are *Not allowed* (E-MAN-024). `manifest.Classes`, `manifest.ReservedClasses`
  and `manifest.ClassRank` give them to runners and the platform.
- `manifest.Canonical` and `manifest.Hash` give a permission list's canonical form, its JSON with
  every list sorted and each item once and what is empty left out, and its hash,
  `sha256:<64 hex digits>`: the order of keys and of list items, and comments, do not change it.
  The manifest types carry JSON names equal to their YAML keys.
- `manifest.ValidHost` is the host check of `egress` (E-MAN-018), and `Audience.Admits` reports
  whether an audience's internal entries admit a member of the given groups.
- `migrate.Normalize` returns the form of a statement in which two statements that MySQL reads
  alike are the same. The platform compares a draft with the app's published steps in that form,
  so a published statement sent again with other spacing or keyword case is refused with
  E-MIG-001, as its page says.
- A step whose statement ran but whose row could not be added to the journal
  `aicoded_migrations` is tried twice more on new connections, under the database's migration
  lock. When it still cannot be added, E-MIG-005 says the step `ran but was not recorded`: on the
  platform nothing is rejected, the publish shows it as a note, and the platform's operator
  records the step before the next release. The pages of E-MIG-005, `guides/publishing` and
  `guides/schema-changes` say so.
- A step of the migrations that MySQL refuses on production data stops the release, and the
  version that runs keeps serving; the schema changes after the steps that ran are rejected, so no
  publish that holds them is ever released. `aicoded status` and `release_status` show E-MIG-005
  as a problem of each such publish, which stays `passed`, and a release of one is refused with
  E-MIG-004. Put a corrected version of the unreleased changes in `.aicoded/migration.sql`,
  leaving out the steps that ran, and publish again; `aicoded dev` makes the dev database again.
  A step that could not finish, through a lock wait, a deadlock, a time limit or a broken
  connection, rejects nothing: the publish shows E-MIG-005 as a note, and the next release tries
  it again. On the platform the message names the step and MySQL's error number with a fixed
  short text, such as `MySQL error 1062 (duplicate key)`, never MySQL's own message. The pages of
  E-MIG-004 and E-MIG-005 say so, and `guides/publishing` and `guides/schema-changes` too.
- The delivery pipeline runs two more steps after `capabilities`: `migrations` (L9, *Safe data
  changes*), which checks the draft that the publish carried and refuses a commit that holds it
  (E-MIG-001 to E-MIG-003, E-MIG-006), and `data` (L8, part of *Stays in its limits*), which
  carries the notes E-DATA-001 and E-DATA-002 and never fails a publish.
- `aicoded publish` and `aicoded status` print `checks: all-but-l7`, which the platform gives once
  `lint`, `migrations` and `data` ran, as
  `checks: the security checks of layers L1 to L5, L8 and L9 ran; simulated attacks (L7) come later`,
  and `all` as
  `checks: the security checks of layers L1 to L5, L8 and L9, and the simulated attacks (L7), ran`.
- E-GATE-007: the platform builds apps with v0.6.0 and later only; for an app older than v0.6.0
  the fix is to require v0.6.0 or a later listed version and move DDL from the app's code to
  `.aicoded/migration.sql`.
- E-GATE-018: the delivery pipeline scans the draft of schema changes for secrets too, and a
  secret there is at `.aicoded/migration.sql:<line>`.
- `aicoded dev` and `aicoded check` no longer ask the platform for the published migrations
  without a sign-in, or when the sign-in cannot be read, and no longer report the configuration
  folder's lock or mode then: they print one line,
  `E-CLI-004: not signed in to the platform at <address>; only the draft is applied`, or apply
  the migrations cached in `.aicoded/migrations.json` and say so. A sign-in that others can read
  is still E-CLI-007.
- Schema changes moved out of app code into the draft `.aicoded/migration.sql`, which stays out of
  git and travels with `aicoded publish`; the platform applies it, as the database's owner, when a
  release rolls out, and the app's own database user reads and writes rows only. Move every
  `CREATE TABLE` and other schema change from `OnStart` to the draft, and keep only the code that
  fills tables. The examples, `guides/sql-database`, `tasks/new-app`, `tasks/list-from-database`
  and the package doc of `sqldb` now do so, the examples' tests use `sqltest.Open(t)`, and the new
  guide `guides/schema-changes` tells what a draft may hold and what happens at publish and at
  release. A new app's `AGENTS.md` says: schema changes go in `.aicoded/migration.sql`; never
  commit it; `aicoded publish` sends it.
- The floor: apps below v0.6.0 are not released (E-REL-003). Require v0.6.0 or later and move DDL
  to `.aicoded/migration.sql`.
- New codes: E-MIG-001 to E-MIG-006 (the draft and the migrations), E-LINT-013 (a schema change
  in app code), E-DATA-001 and E-DATA-002 (notes on data). Changed: E-LINT-007 (DDL is no longer
  allowed) and E-REL-003 (the floor is v0.6.0).
- `aicoded dev` gives an app that declares `sqldb` a data-only database user: `mysql.sock` logs in
  as `ac-dev-<app>`, which may only `SELECT`, `INSERT`, `UPDATE` and `DELETE`, so a schema change
  from app code gets MySQL's access-denied error. Before every start, it applies, as the owner
  `ao-dev-<app>`, the migrations the app published, fetched from the platform with the sign-in and
  cached in `.aicoded/migrations.json`, then the draft, `.aicoded/migration.sql`. A changed draft,
  or a database whose journal does not match, makes the dev database again. A refused draft or a
  failed step stops the app (E-MIG-001 to E-MIG-006). A cache it cannot read is a warning line,
  and only the draft is applied.
- `aicoded check` makes a test database for each app that declares `sqldb`, when `dev.yaml` names
  `mysql:`, and runs its tests with `AICODED_TEST_DB` set. New package
  `aicoded.dev/framework/sqldb/sqltest`: `sqltest.Open(t)` opens it as the data user, and skips
  the test without it.
- `aicoded publish` and the `publish` tool send the draft with the commit, and refuse a commit or
  index that holds it (E-MIG-001). Once the publish passed, the draft is deleted and the cache
  refreshed, by `aicoded publish`, `aicoded status`, `release_status` or the next publish; a
  failed publish leaves it. While the publish that carried the draft has not ended, a new
  publish is refused (E-MIG-001). The `publish` and `release_status` tools add `draft` (`sent`,
  `settled` or `none`) and `draft_note` to their answers. New apps' `.gitignore` lists
  `.aicoded/migration.sql` and `.aicoded/migrations.json`.
- `aicoded l7-runner --migrations <file>` applies the steps in the file, `{"steps": [...]}`, to the
  app's database before it serves.
- E-LINT-013: app code may not change the schema. SQL passed to `database/sql` that starts with
  `CREATE`, `ALTER`, `DROP`, `RENAME` or `TRUNCATE` is refused; write the change in
  `.aicoded/migration.sql`. SQL that names `aicoded_migrations`, the platform's journal of
  migrations, is refused with E-LINT-013 too. E-LINT-007 now allows only `SELECT`, `INSERT`, `UPDATE`, `DELETE`,
  `REPLACE` and `WITH`.
- `aicoded check` checks the app's draft, `.aicoded/migration.sql`, when it has one, with the
  rules of `migrate` (E-MIG-001 to E-MIG-003, at the draft's lines), and refuses a draft of an
  app that declares no `sqldb` (E-MIG-006).
- Notes, which never fail `aicoded check` or a publish: `aicoded check` prints each app's notes,
  and `aicoded check --json` lists them in `apps[].notes`, with the fields of `problems`. New
  codes: E-DATA-001 (data from the app's database, its files, its inbox or a secret that a call
  of `mailer.Send` may send) and E-DATA-002 (a data class that the permission list adds, noted
  by the delivery pipeline).
- New package `migrate`, for the aicoded CLI and the platform: it checks a schema-change draft,
  `.aicoded/migration.sql`, and applies migrations to a database. A draft may only add:
  `CREATE TABLE`, `CREATE INDEX` and `ALTER TABLE … ADD`, with a new `NOT NULL` column given a
  `DEFAULT`. New codes: E-MIG-001 (a draft over 64 KiB or 100 statements, not UTF-8, empty, or
  committed), E-MIG-002 (a statement not allowed, such as `INSERT`, `/*! … */` or `db.table`),
  E-MIG-003 (a destructive statement), E-MIG-004 (migrations that differ from what the database
  ran), E-MIG-005 (a step that failed) and E-MIG-006 (a draft without `sqldb`). App code may not
  import `migrate` (E-LINT-001).
- E-RUN-012: on the platform, the runner bounds an app's reads of its secrets to 100 at once, then
  20 a second, and 8 under way at once, all its instances together; past either, `secrets.Get`
  fails with E-RUN-012 and nothing is read. Read each secret once, when the app starts or first
  needs it, and keep the value in memory rather than reading it at every request.
- E-REL-005 now refuses `settings`, which the platform does not keep yet, and `secrets` only where
  the target of the organisation's server does not keep them. Where it keeps them, an app that
  declares `secrets` is released, and `secrets.Get` reads their values as in `aicoded dev`. A
  declared secret with no value there fails with E-RUN-011.
- `aicoded logs` and `aicoded traces` read an app's log lines and spans on the platform, with
  `--env preview` or `--env production`, which must be given, and `--since`, `--until`, `--level`,
  `--trace` and `--limit`; and the `logs`, `traces` and `trace` tools of `aicoded mcp` take `env`,
  `since` and `until` to do the same, in the shape of their answers from `aicoded dev`. A sign-in
  reads only apps it owns, at most 7 days and 1000 rows at once. New codes: E-PUB-015 (over 7
  days), E-PUB-016 (over 1000 rows), E-PUB-017 (a value that is not valid), E-PUB-018 (logs and
  traces cannot be read right now), E-PUB-019 (no app of that name on the platform), E-PUB-020
  (more than one answer holds) and E-PUB-021 (rows the platform cannot read); an archived app is
  E-PUB-006. With `--trace`, `--limit` is how many of the trace's spans to read, 1000 by default. Read
  production only when the developer asks: its logs hold what the app's users entered. See
  `tasks/find-why-a-published-app-fails`.
- For runners: `(*runnerproto/server.Server).SetDatabase` and `(*mysqlproxy.Proxy).SetUpstream`
  change where `mysql.sock` logs in from the next connection the app opens; open sessions keep
  their login. Nothing changes for apps.
- E-REL-017: the platform does not run outside services or schedules yet, so it refuses to release
  an app whose permission list declares `egress` hosts or `schedule` jobs, and its runner refuses
  to start one. Keep both out of aicoded.yaml, and the code that uses them, until it runs them.
- A coded refusal of the runner, whatever its status, such as E-MAIL-008 or E-MAIL-010, reaches
  the app from `mailer` and `filestore` as that coded error, with its fix and docs lines; a file
  store's keeps the `io/fs` error of its status, such as `fs.ErrInvalid`.
- E-MAIL-010: on the platform, a message with a new `IdempotencyKey` while 10 000 of the app's
  messages are still being sent, as many as the runner remembers. Nothing is sent; send it again
  once the sends under way end.
- E-REL-016: the platform's operator cannot rename or archive an app that has a release live or
  pending. Such an app keeps its name and stays active until releases can be stopped, so publish
  under another name as a new app.
- The headers a message may set, `In-Reply-To`, `References`, `List-Id`, `List-Unsubscribe`,
  `List-Unsubscribe-Post`, `Auto-Submitted` and `Precedence`, take printable ASCII only, from space
  to `~`: any other character, a tab or a letter such as `é` among them, is E-MAIL-004, in
  `aicoded dev` and on the platform alike.
- On the platform, the runner remembers the app's last 10 000 `IdempotencyKey`s within 24 hours,
  until it restarts: a retry of a key it remembers sends nothing again, and one of a key it forgot
  sends the message again, as a retry after `aicoded dev` restarts does. The mail guide,
  `mailer.Message` and E-MAIL-001 say so.
- E-RUN-006: on the platform, the runner shows an app only to `audience.internal: [everyone]` with
  no `external`; for any other audience every page of the app is this error, although a release
  refuses such a permission list already (E-REL-004). The runner serves the login under
  `/_aicoded/` and answers every path there itself, but the app's assets under `/_aicoded/assets/`.
- E-RUN-005: a call to a building block the runner does not provide; none on the platform today.
  Nothing is read, written or sent.
- A new lint rule, E-LINT-012: app code sets only `__Host-` cookies with `Path: "/"`,
  `Secure: true` and no `Domain`, and reads only `__Host-` cookies. Make each cookie with an
  `http.Cookie` literal whose `Name` is a constant starting with `__Host-`, and set it with
  `w.Header().Add("Set-Cookie", c.String())`; delete one with the same fields and `MaxAge: -1`.
  Lint also refuses changing a cookie's `Name`, `Path`, `Secure` or `Domain` to anything else, an
  empty cookie from `new` or `var`, a `Set-Cookie` header whose value is not `c.String()` or a
  constant `__Host-` cookie, `r.Cookie` or `r.CookiesNamed` with a constant name that does not
  start with `__Host-`, and `Add` and `Set` of a header, or `r.Cookie`, passed around as values.
- `auth.Viewer(ctx).Subject` is at most 512 bytes: the app refuses a viewer token whose subject
  is empty or longer. Store it, and any column compared with it, as
  `VARCHAR(512) COLLATE utf8mb4_0900_bin`, as the examples, the `sqldb` examples and the
  `JSON_TABLE` of `guides/sql-database` now do. A persona in `dev.yaml` whose name, its `Subject`,
  is empty or longer is E-DEV-021.
- On the platform, `auth.Viewer(ctx).Subject` is `<iss>|<sub>`, the issuer of the company login
  and the person's id there, the same on every visit; `Name` is the name the login shows, and
  `Groups` and `Roles` are empty for now. The runner serves the login under `/_aicoded/`, which no
  page folder may be named at any depth (E-GEN-016).
- `aicoded dev` and the runner of the simulated attacks serve apps through `runnerproto/server`,
  so an app meets the runner's checks on your computer too: the bounds of file names and spans
  below, and a call to another app that `services.calls` does not name is refused (E-RPC-008)
  before the runner looks for the app. An error of a file store that is not about the file, such
  as a store that cannot be reached, reaches the app as `internal error`.
- New codes for releases to production, which the platform refuses before anything runs:
  E-REL-001 to E-REL-008. E-MAIL-008 is a mailbox call where the platform keeps no mailbox yet;
  sending works there.
- The runner side of the runner protocol is public, for runners: `runnerproto/server` serves
  `runner.sock` to one app, and `mysql.sock` through `runnerproto/mysqlproxy`, with the building
  blocks behind provider interfaces. It checks what the app sends before any provider sees it,
  accepts the environments `dev`, `preview` and `production`, and hands the app the form key its
  runner chose, so two instances of an app with one key take each other's form tokens. A file
  name in a store is at most 1024 bytes, each part at most 255 bytes, with no control characters
  (E-FILE-001). Of the spans an app exports, the runner keeps at most 1024 per export, drops those
  with ids of the wrong size, cuts names, errors and attribute values at 4 KiB, and keeps at most
  64 attributes, whose keys are at most 256 bytes. Apps cannot import either package (E-LINT-001).
- The delivery pipeline attacks the app it built, as the security checks of layer L7, in two new
  steps after `tests`, which run only when the tests passed. `attacks` starts the app, sends
  requests without a valid session to every page, form, live connection and served function
  (E-GATE-029), sends a viewer with no role to every page whose access rules name a role
  (E-GATE-030), tests each guarded page with another viewer, who holds only the roles that the
  access rules ask for up to the page that declares the `Guard` (E-GATE-031 and E-GATE-032, and
  E-GATE-033 for a guarded page of which it reached no record), and posts markup in every text
  field (E-GATE-034); an app that does not start, or stops, is E-GATE-036. `personal-data`
  searches the app's output and spans for every value entered in its forms (E-GATE-035), and
  fails an app that writes more than it reads (E-GATE-037). A page the attacks did not reach is
  the note E-GATE-038. `checks` gains the value `all`, which `aicoded publish` and
  `aicoded status` print as
  `checks: the security checks of layers L1 to L5 and the simulated attacks (L7) ran`, for a
  publish whose `attacks` step ran. The new guide `guides/simulated-attacks` says what each
  attack does, who the test viewers are, and how to let the attacks reach every page: link every
  page from a page its viewers reach, and let a form on a page without an id create the records.
- The runner protocol's `HelloResponse` gains `app_socket_open`, for a runner that reaches
  `app.sock` as another user, such as the one the delivery pipeline runs the simulated attacks
  with. When it is set, the app makes `app.sock` mode 0666 right after it listens; otherwise
  `app.sock` stays 0600. `runnerproto/socket` adds `Share`, which makes a socket usable by every
  user, and `ListenShared`, which listens and shares. The protocol stays 3: an app built with an
  older framework ignores the field, so the delivery pipeline needs framework v0.4.0 or newer to
  attack it.
- `aicoded describe --json` and the MCP tool `describe` give each app `routes`: every page and
  layout, sorted by path, with its `template`, `layout`, URL `params` and their kinds, `require`,
  `guard`, `guard_at` (the path of the route whose template declares the nearest `Guard`),
  `shared`, `live`, `calls`, and the `forms` of its own template with each field's `name`,
  `kind`, `go_type`, `required` and `multiple`. The delivery pipeline builds its simulated
  attacks from them. The text summary does not change.
- A page with an id in its URL says whose records it shows. Every template at or below a
  parameter folder, page or layout, needs `guard="true"` on its own `<ssr:access>` or on that of
  a template between it and its deepest parameter folder, when its `Guard` decides who sees each
  record, or the new `shared="true"`, when everyone the rules admit may see every record.
  `aicoded generate` refuses a template with neither (E-GEN-054), and `shared="true"` next to
  `guard="true"`, on a template whose URL has no parameter, or below a template with
  `guard="true"` (E-GEN-055). `guard="true"` below `shared="true"` narrows it, and
  `role="*" shared="true"` keeps the rules above, as `role="*" guard="true"` does. An app with
  such a page fails `aicoded check` until each one declares: add `shared="true"` to the layout
  or page at the parameter folder, such as `<ssr:access role="staff" shared="true"/>`, or
  `guard="true"` and a `Guard`. The permission list's `access` entries gain `shared: true`
  (`manifest.Access.Shared`), and an entry with both `guard` and `shared` is E-MAN-023. The
  difference between two permission lists writes an entry as `require <rules>`, then `; guard`
  or `; shared`, then `; calls <names>`. `aicoded describe` shows `shared` next to the page, and
  `pages[].shared` in `--json`.
- `aicoded dev` reports an app as `failed`, with its problems, or as `stopped` as soon as its
  address shows that, and prints the failure then. It used to wait until the app's old process
  had ended, which takes seconds while that process still serves a request; until then
  `what_broke` and the dev UI said `starting` or `running`.
- Apps are on Go 1.26: the framework's `go.mod` says `go 1.26.0`, and so does the `go.mod` of an
  app that `aicoded init` creates. An app's `go` line selects Go's security defaults, and the
  delivery pipeline refuses a `go` line older than the release of the Go it builds with, such as
  `go 1.25.0` when it builds with Go 1.26 (E-GATE-026). When an app moves to framework v0.3.0,
  `go get aicoded.dev/framework@v0.3.0` raises its `go` line; otherwise run
  `go mod edit -go=1.26.0`, then `go mod tidy`. `aicoded` from v0.3.0 on, and every app, need
  Go 1.26: with the default `GOTOOLCHAIN=auto` an older go command downloads it, and with
  `GOTOOLCHAIN=local` it refuses. The fix of E-CHK-005 now asks for Go 1.26 or newer.
- `aicoded generate` ends the code that it writes from a page's template with a comment
  `//line route_gen.go:<n>`, so the go command, `aicoded check` and the delivery pipeline's checks
  report a problem in the code after it at its own line of `route_gen.go`, not at a line of the
  page that it does not come from, which could be past the page's end. Every page needs its code
  generated again: run `aicoded generate`, or `aicoded check`, which does; until then
  `aicoded check --frozen` and `aicoded publish` report the old file (E-CHK-001).
- `aicoded check` runs the tests with `-count=1`, as the delivery pipeline does, so a result in
  the go command's test cache never stands for a run: every test runs each time.
- `aicoded generate` writes each `ssr:else-if` as an `if` inside the `else` block of the branch
  before it, not as `else if`, which staticcheck would offer to turn into a `switch` (QF1003) in
  code nobody can change. The page shows the same branch as before. A page with `ssr:else-if`
  needs its code generated again: run `aicoded generate`, or `aicoded check`, which does.
- A go command that a signal stops while `aicoded check` or `aicoded dev` runs it, such as the
  `go test` that a test kills, is the new E-CHK-008, which names the command and the signal,
  rather than E-CHK-002: its output is cut short, so it reports nothing else. In the delivery
  pipeline the tests step reports it as E-GATE-028.
- `aicoded check` reports what `go vet` finds (E-CHK-003) with Go 1.26 too, which prints it on
  stdout; with Go 1.26 it used to pass over those findings. When `go vet` prints anything else it
  cannot read, the check fails with E-CHK-002, which quotes what `go vet` printed. It runs `go vet`
  with `-v=false -x=false`, so a GOFLAGS of `-v` or `-x` adds nothing to that output.
- A publish has notes: findings in the shape of problems that do not stop it. `aicoded publish` and
  `aicoded status` print each after the problems, on a line that starts with `note:`;
  `aicoded status --json` and the `release_status` tool of `aicoded mcp` return them as `notes`,
  after `problems`. The last line of a failed publish still counts the problems only. A platform
  that sends no notes shows none. The delivery pipeline's steps are `checkout`, `modules`,
  `check`, `lint` (golangci-lint with staticcheck's checks of bugs and style but not its
  simplifications or quick fixes, gosec, errcheck, bodyclose and sqlclosecheck), `secrets`
  (gitleaks over the commit and its history), `vulnerabilities` (OSV-Scanner and govulncheck),
  `licences` (go-licenses), `sbom` (Syft), `capabilities` (capslock), `build` and `tests`.
  `checks` gains the value `all-but-l7`, printed as
  `checks: the security checks of layers L1 to L5 ran; simulated attacks (L7) come later`, for a
  publish whose `lint` step ran. `partial` is now printed as
  `partial checks: not every security check ran; the steps above say which`: a publish whose
  `lint` step did not run has it, and so has every publish to an older platform that runs only
  `aicoded check` and the tests. The steps from `check` to `capabilities` run whatever one of
  them finds, except that when `check` finds Go that does not compile (E-CHK-002) or
  `go mod tidy` fails (E-CHK-006), `lint`, `vulnerabilities`, `licences` and `capabilities` are
  `skipped`, while `secrets` and `sbom` still run. `//nolint`, `#nosec` and `//gosec:disable`
  are honoured for now, but each is a note that security sees: fix what the check reports
  instead. E-GATE-011 now means only an `aicoded.yaml` that names another app; one that is
  missing, cannot be read or names no app is E-GATE-027. The guide `guides/publishing` lists the
  steps and their layers. New codes: E-GATE-000 (a finding with no code of its own), E-GATE-013 to
  E-GATE-017 (staticcheck, gosec, errcheck, bodyclose and sqlclosecheck), E-GATE-018 and
  E-GATE-019 (a secret in the code or in its history), E-GATE-020 (a critical known weakness the
  app calls), E-GATE-026 (a `godebug` line in `go.mod`, a `//go:debug` comment in a Go file, or
  a `go` line older than the Go of the delivery pipeline, which change Go's security defaults),
  E-GATE-027 (an `aicoded.yaml` that is missing, cannot be read or names no app), E-GATE-028
  (tests that stopped the checks), and the notes E-GATE-021 to E-GATE-025 (a known weakness that
  the app calls but that is not critical or is in the Go standard library, one that the app does
  not call, a licence that is forbidden or not recognised, a capability reached without a building
  block, and a directive that silences a check).
- `aicoded describe` and the `describe` tool of `aicoded mcp` show the new fields of the
  permission list, each only when the app has it. The text gains the lines `class`, `owner`,
  `audience` and `external audience` after the `app` line, `connectors` after `files`, `egress`
  and one `schedule <job>  cron <expression>` for each job after the mail, and `size`,
  `resources` and `ttl` after `modules`. The JSON gains `class`, `owner`, `audience` (with
  `internal` and `external`), `connectors`, `egress`, `schedule` (with `job` and `cron`),
  `size`, `resources` and `ttl`. The surface counts each scheduled job as an entry point, and
  each connector and each `egress` host as an effect.
- The permission list, `aicoded.yaml`, takes every field: besides `app`, `data`, `access`,
  `services`, `email`, `settings`, `secrets` and `modules`, the optional `class` (the app type),
  `owner` (`group:<name>`), `audience` (`internal`: `group:<name>` or `everyone`; `external`:
  `idp:<name>` or `magic-link`), `egress` (host names, such as `api.partner.example`), `schedule`
  (`{cron: "0 6 * * *", job: daily-summary}`, five numeric cron fields in UTC), `size` (`S`, `M`
  or `L`), `resources` (`small`, `medium` or `large`) and `ttl` (`1d` to `3650d`). A field left
  out or empty is not stated. Write `owner` and `audience` when the person says who owns and
  uses the app; leave `class`, `size`, `resources` and `ttl` out unless the person or their
  administrator gives them. The platform records these fields and shows their changes in the
  change record; nothing holds the app to them yet. An unknown key, at the top level or in a
  section with fixed keys, is now an error (E-MAN-014), and so are anchors, aliases and merge
  keys, `&name`, `*name` and `<<` (E-MAN-003). Every command that reads the permission list
  reports all its problems at once, in line order, instead of the first: fix them all, then run
  `aicoded check` again. The guide `guides/permission-list` covers every field. The permission
  list's schema is now the public package `aicoded.dev/framework/manifest`, with `Load` and
  `Parse`, for runners and the platform; app code may not import it (E-LINT-001). The package
  also has `Diff`, which lists what changed between two permission lists field by field, as the
  platform's change records show it. New codes: E-MAN-014 (an unknown key), E-MAN-015
  (`class`), E-MAN-016 (`owner`), E-MAN-017 (`audience`), E-MAN-018 (`egress`), E-MAN-019
  (`schedule`), E-MAN-020 (`size`), E-MAN-021 (`resources`) and E-MAN-022 (`ttl`).
- New commands publish an app to the platform: `aicoded publish [--app <name>] [-m <summary>]
  [--no-wait] [dir]` sends the commit `HEAD` names, of an app folder that is the top level of its
  own git repository, to the platform's delivery pipeline, once nothing is left uncommitted and
  `aicoded check --frozen --no-tests` finds no problem, and waits for the outcome; `aicoded status
  [--json] <id>` shows a publish's steps, problems and status. The first publish of a name creates
  the app, owned by the builder. A publish sends a git bundle of the history since the app's last
  verified publish, or all of it, at most 32 MiB, and needs git 2.31 or later. `aicoded mcp` gains
  the tools `publish`, which takes an app and a summary and returns a publish id at once, and
  `release_status`, which takes that id. Publish only when the person asks, commit first, report
  the outcome, and fix its problems as those of `aicoded check`; on E-CLI-004, ask the person to
  run `aicoded login`. When the platform does not accept the sign-in's token, or lacks an app's
  scopes in it, both commands and both tools refresh the sign-in once and ask again; only a token
  it still refuses is E-CLI-004. The guide "Releasing" is now "Publishing", `guides/publishing`.
  New codes: E-PUB-001 to E-PUB-014 (publishing) and E-GATE-001 to E-GATE-012 (the checks of the
  delivery pipeline).
- `aicoded check --no-tests` runs every step of `check` but the tests, and does not probe
  `-race`; the report has `"no_tests": true` in JSON, and its text ends with
  `tests did not run (--no-tests)`. The `check` tool of `aicoded mcp` does not take it: run the
  full check. Commands that use the sign-in to the platform at the same time now take turns
  through `credentials.lock`, next to `credentials.json`, so that only one refreshes it. When
  the platform cannot refresh the sign-in right now (no connection, no answer in time, a 5xx
  status, `server_error` or `temporarily_unavailable`), the sign-in is kept and the command fails
  with E-CLI-009: try again in a minute. `aicoded login` with an organisation the platform does
  not know fails with E-CLI-006, whose fix says to check the name with your administrator; Ctrl-C
  during `aicoded login` prints `sign-in cancelled`. `AICODED_PLATFORM` may end in `:443`, which
  names the same platform as the address without it. New codes: E-CLI-009 (a sign-in the
  platform could not refresh right now).
- New commands sign a builder in to the platform: `aicoded login [--org <organisation>]
  [--device]` signs in, at an address it prints for a browser on this computer, or, with
  `--device` on a computer without a browser, with a code entered in a browser on any device,
  and never opens a browser itself; `aicoded logout` revokes the sign-in and deletes it;
  `aicoded whoami [--json]` prints the organisation, email and scopes of the sign-in. The first login needs `--org`, and later ones
  remember it. `AICODED_PLATFORM` names the platform, `https://api.aicoded.cloud` by default. The
  sign-in needs a person and a browser, so no MCP tool offers it: when a command says you are not
  signed in (E-CLI-004), ask the person to run `aicoded login`. New codes: E-CLI-004 (not signed
  in), E-CLI-005 (an address in `AICODED_PLATFORM` that is not valid), E-CLI-006 (a sign-in the
  platform refused), E-CLI-007 (a credentials file that others can read) and E-CLI-008 (a sign-in
  not finished in time).
- The fixes of E-LINT-010 and E-MAN-007 put code in code spans, such as `filestore:<name>`.
- The framework's module path is now `aicoded.dev/framework` (it was
  `gopkg.aicoded.cloud/framework`). Imports, the `require` and `replace` lines of an app's
  `go.mod` and `go doc` use the new path, such as `aicoded.dev/framework/web/form`, and the CLI's
  module is `aicoded.dev/framework/cmd/aicoded`. Docs links are under `https://aicoded.dev/docs/`,
  such as the `docs:` line of every error, `https://aicoded.dev/docs/errors/<code>`.
- `aicoded generate` refuses an `<ssr:access>` that adds nothing to a rule above it on the path
  (E-GEN-053): a list of two or more different roles that includes every role of that rule, such
  as `role="staff,people"` below `role="staff"`, with or without `guard="true"`, since a list
  admits anyone with one of its roles; and `role="*"` without `guard="true"` below a rule that is
  not `*`. A single role repeated from above, `*` below `*`, and a single role or `*` with
  `guard="true"` are allowed. The error names the nearest such rule, and its fix lists only the
  roles the page adds. AGENTS.md and the access guide say that a list admits anyone with one of
  its roles, and that two roles are required by putting them on templates at different levels
  of the path.
- The `Init<Form>` stub that `aicoded generate` writes says that the hook runs every time the
  page shows or receives the form, on a GET too, and must not change data: `Process<Form>` does.
  AGENTS.md, the forms guide and `tasks/add-form` say so too. AGENTS.md lists the framework's
  packages for app code, among them `aicoded.dev/framework/web/form` for the types of form
  fields.
- A new recipe, `tasks/list-by-role`, lists a viewer's own records, or every record for a role,
  with one constant statement for each case, from the room-maintenance example. E-LINT-007's
  page and fix point to it. `tasks/ownership-check` says that the framework calls a page's
  `Guard` only with `guard="true"` in its own `<ssr:access>` (E-GEN-032).
- `aicoded check` and `aicoded dev` name the framework's package when an app imports a path
  under `aicoded.dev/framework` that the framework does not have. The E-CHK-002 of the
  import adds the packages for app code whose last path element is the same, and its fix imports
  them instead: an import of `aicoded.dev/framework/form` gets
  `import "aicoded.dev/framework/web/form" instead`. The packages named are the ones
  that `aicoded explain E-LINT-001` lists.
- `dev.yaml` takes `env:` per workspace: `dev`, the default, or `preview`, which runs the
  workspace's apps as a preview. Under `preview`, `app.Env` returns `preview`, each app's
  database and user are `ac-preview-<app>`, and the framework records errors and panics by their
  kinds and codes only, as outside `aicoded dev`. Any other value is E-DEV-020.
- The framework has a third example app, `examples/room-maintenance`, the reference for records
  with an owner: hotel staff report problems in rooms and see and edit only their own tickets,
  and `hotel-ops` see every ticket and change its status, which shows live in every open list
  that holds the ticket. Every page has an access rule, a `Guard` on each ticket answers
  `web.Forbidden()`, the SQL filters by the author too, and a live list wakes only when a ticket
  its viewer may open changes, through a `reactive.Topic` keyed by author, and reads its tickets
  again with the viewer's own rights. Its `README.md` shows where each check is. The examples'
  personas gain dana, with the roles `staff` and `hotel-ops`.
- E-LINT-008 follows outside data through the setters of form fields, such as `SetError`,
  `SetValue` and `SetOptions`, so logging a field's error that quotes outside data is refused,
  and through `WriteHtml` of a select field's options; through the `String`, `Error`, `Format`
  and `MarshalJSON` methods that `fmt`, `log/slog` and `encoding/json` call on a value and on what
  it holds through pointers, elements, exported fields and embedded structs, and a context held
  there, which prints its values; and through more functions of the standard library that write
  into an argument, such as `Sum` of a hash, `slices.Insert`, `slices.Replace`, `io.CopyBuffer`
  and `ExpandString` of a `regexp.Regexp`. A call of a function value that may record through
  several functions is refused once, naming them all.
- E-LINT-008 follows outside data along more paths. Into a context: through any value whose
  type is or can become a context, such as a struct that embeds `context.Context` and holds the
  viewer's name, or an interface type of the app with the methods of `context.Context`, also
  when the value is written after it became a context; through the key and the value of
  `context.WithValue`; and through every call of a function value of type `func(error)`, such
  as the cancel function of `context.WithCancelCause`. Out of a context: through `Value`,
  `context.Cause`, a type assertion, the app's own methods, or the context itself in a log line.
  What one context of the app holds counts for all of them. And through the `Append` functions,
  such as `fmt.Appendf`, `strconv.AppendQuote` and `AppendEncode` of `base64.StdEncoding`, into
  the slice they are given.
- E-LINT-008 also checks the code that `aicoded generate` writes from templates, and points to
  the template's line: with a `*slog.Logger` in `log`, `{{ log.With('q', form.Q.GetValue()) }}`
  is refused like the same call in Go. The people example returns the errors of its file store
  as they are, since the framework records them without the file names outside `aicoded dev`,
  and `nameless` is gone. AGENTS.md names E-LINT-008, and the guides list it among the checks.
- E-LINT-008: lint refuses outside data in a log line, a print or a span: a form value, a URL
  parameter, the request, the viewer's identity, a value from the database, a mail from the
  inbox, a stored file, a secret, the input of a page call, `Validate` hook or RPC function, or
  another app's answer, or any string, error or struct made from one, that reaches `log/slog`,
  `fmt.Print`, `fmt.Printf`, `fmt.Println`, `print`, `println`, the name of `telemetry.Start` or
  `SetAttr` of a span. Numbers and booleans may be recorded; returned errors and `RecordError`
  are not checked.
- The framework records no error text outside `aicoded dev`. Wherever it logs or traces an
  error, it keeps only the error's kinds and codes, such as `E-FILE-001`,
  `MySQL error 1062 (23000)`, `fs.PathError write: fs.ErrNotExist`, `HTTP 403`, `rpc not_found`
  or `*errors.errorString`, and a panic's value only by its Go type: for an error a hook returns
  that answers 500, a refused live value, a failed subscription, page call or function, a panic,
  `Span.RecordError` and the error `app.Main` prints. Under `aicoded dev` it records the whole
  text and value. Generated live pages log through `web.LogError`, which is for generated code
  only (E-LINT-005), and `Snapshot` of `web.Reactive` takes the connection's context.
- E-LINT-004 holds `main` to one form: the options of `app.Main` and `app.Run` are an
  `app.Options` literal written in the call, such as
  `app.Main(app.Options{Handler: pages.NewHandler(d), OnStart: d.Start})`. A conversion such as
  `app.Options(o)`, a value of an unnamed struct type with the same fields, a variable, and
  options that a function returns, also one of a declared module, are refused, and so is any
  use of `app.Main` or `app.Run` other than a direct call, such as `f := app.Main`.
- In a declared module, E-LINT-003 also refuses `slog.SetDefault`, `slog.SetLogLoggerLevel` and
  `slog.NewLogLogger`, and a change of a package-level variable of the standard library or the
  framework, such as `time.Local = loc`, `*time.Local = ...`, `crc32.IEEETable[0]++`, a `range`
  that assigns `rand.Reader`, or `&time.Local`.
- E-LINT-007 also refuses constant SQL that holds more than one statement, such as
  `DELETE FROM drafts; DROP TABLE notes` (a `;` may only end the statement), and SQL that reads or
  writes a file of the database server with `INTO OUTFILE`, `INTO DUMPFILE` or `LOAD_FILE`.
- `aicoded check` runs lint's precheck of GOFLAGS and the `vendor` folder for every app before
  any other go command, so a GOFLAGS entry such as `-toolexec` never reaches `go build`; an app
  it refuses (E-LINT-011) gets no other step. `aicoded describe` warns that the surface counts no
  writes when the precheck stops lint. Package `lint` exports `Precheck`, `Result.Stopped` and
  `Framework`, the framework's module path.
- E-LINT-001 refuses the import of a package of the app that the checks do not read, in
  `testdata`, in a folder whose name starts with `_` or `.`, or in a folder that an `ignore`
  directive of `go.mod` names, and says so; and a path under `aicoded.dev/framework` that
  is not a package of the framework module. E-LINT-010 says when a Go file is in a folder that
  `go.mod` ignores. A finding or error that quotes the go command gives the first line of what it
  printed that is not a `go: downloading` notice, writes the module cache as `$GOMODCACHE`, and a
  file of a module as `module@version/path`. When `go env` itself cannot run, such as for a
  `go.mod` that asks for a Go that `GOTOOLCHAIN` cannot download, E-LINT-011 says to fix what it
  reports, such as the `go` line of `go.mod` or `GOTOOLCHAIN`.
- E-GEN-042 also reserves the package-level names that a page's generated files declare, in
  expressions, loops, `<ssr:var>` names and the types of `<ssr:var>` and `<ssr:call>`:
  `routeKey`, `route`, `state`, `NewRoute`, `RouteData`, `RouteDataProvider`, `ReactiveState`,
  `NewHandler`, `assets`, `assetsDir`, names starting with `renderBlock_`, and a form's
  `Form<Name>Values`.
- E-LINT-004 refuses a composite literal whose type is a type parameter or a pointer to one,
  such as `T{h, ...}` or each `{...}` in `[]T{{...}}`, whatever the constraint, and a field named
  `Handler` or `RPC` whose type mentions a type parameter, wherever it is set, such as
  `g.Handler = h` in a generic struct: use the concrete type. A literal that only holds values of
  a type parameter, such as `[]T{a, b}`, is allowed, and a keyed field such as `Handler:` is
  checked in every literal. E-LINT-009 refuses a conversion to or from a pointer to a type
  parameter, or a type parameter whose type set holds a pointer type or cannot be listed, such as
  `(*logger)(p)` for a `p` of type `P *slog.Logger`; `int(v)` for a type parameter constrained to
  number types, and a conversion to an interface type that is not a type parameter, such as
  `any(v)`, stay allowed.
- E-LINT-009 now also refuses writing through a pointer whose pointee is a type parameter
  (`*p = v` in a generic function), and converting a pointer to a standard-library or framework
  named type into a different pointer type (`(*myLogger)(slog.Default())`); both could change a
  value the app may not. Writing through your own pointer to such a type, such as
  `*out = time.Now()` for an `out *time.Time`, is refused for the same reason: return the value
  instead.
- E-LINT-011 is now "replace, go.work or vendor not allowed": besides a `replace` line and a
  `go.work` file, `aicoded check` refuses a `vendor` folder at the app root, a module cache that
  `go mod verify` does not pass (fix: `go clean -modcache`), and every GOFLAGS entry outside a
  short list. Before lint runs a go command of its own, it reads GOFLAGS from the environment
  and then from `go env -json`, and splits each at spaces, tabs and line breaks; a quote, a
  backslash or a control character is refused, and only `-mod=mod`, `-mod=readonly`,
  `-modcacherw`, `-trimpath`, `-buildvcs=true`, `-buildvcs=false`, `-buildvcs=auto`, `-v` and
  `-x` are allowed. A `go env` that fails or prints anything else, as a GOFLAGS of `-u` or `-w`
  makes it do, is refused too.
  The one allowed `replace` is still the framework pointed at the checkout this `aicoded` was
  installed from.
- E-LINT-007 now accepts only statements whose first keyword is `SELECT`, `INSERT`, `UPDATE`,
  `DELETE`, `REPLACE`, `WITH`, `CREATE TABLE`, `CREATE INDEX`, `ALTER TABLE`, `DROP TABLE` or
  `DROP INDEX`; `SET`, `PREPARE`, `EXECUTE`, `CALL`, `TRUNCATE` and the like are refused, because
  they can run a string as SQL or change how SQL is lexed. Its parser follows MySQL's lexing, so a
  `--` comment needs a space after it and a doubled backquote inside a name is one backquote. In a
  declared module, E-LINT-003 also refuses `reflect.NewAt`, `reflect.Value`'s `Pointer`,
  `UnsafeAddr` and `UnsafePointer`, and every method of the `database/sql/driver` connection,
  statement, transaction and driver interfaces.
- E-LINT-004 also reads a literal whose type is left out, such as each element of
  `[]*options{{h, ...}}`. E-LINT-009 also refuses an assignment through `*` to a value of a
  named type of the standard library or the framework, such as `*slog.Default() = ...`;
  `sql.ColumnType.ScanType`; and any method or field of package `reflect` used on a
  `reflect.Value` or `reflect.Type` the app gets from a value it is given, such as
  `e.Type.MethodByName(...)` for an `e *json.UnmarshalTypeError` (reading the `Type` field itself
  is allowed).
- E-LINT-011: `aicoded check` refuses every `replace` line in an app's `go.mod`, and a `go.work`
  file that the go command reads for the app. The one exception is the framework's `replace`
  that `aicoded init` writes from a framework checkout, accepted only by the `aicoded` installed
  from that checkout. In a declared module, E-LINT-003 also refuses a Go file that the checks
  cannot parse.
- E-LINT-007 also refuses SQL that comes from a call with several results, such as
  `db.QueryContext(statement())`, and SQL that holds an executable comment, `/*!` or `/*M!`. A
  method of an interface, or of a type parameter's constraint, is checked as a method of
  `database/sql` that takes SQL when its name and signature match once each type parameter in it
  stands for any type, such as `QueryContext(ctx context.Context, query string, args ...any) (R,
  error)`; one with such a name whose signature has a type parameter and does not match is
  refused. E-LINT-005, E-LINT-006 and E-LINT-009 match interface methods the same way. The
  surface counts the write that follows a `WITH` clause. In a declared module, E-LINT-003 refuses
  `reflect.Value`'s `Call`, `CallSlice`, `Method` and `MethodByName` and `reflect.Type`'s
  `Method` and `MethodByName`.
- Lint also reads the code that `aicoded generate` writes from templates: E-LINT-006, E-LINT-007
  and E-LINT-009 apply to it, and a problem in it points to the template's line, such as
  `pages/index.html:12`. So `{{ store.DB.QueryRow('SELECT ' + q) }}` is refused like the same
  call in Go, and the tables a template's SQL writes count in the surface. App code may use
  `sql.Named` and `sql.ErrConnDone` (E-LINT-009).
- The guide `guides/rules` lists every rule that lint applies to app code: what not to do, what
  to do instead, and the error code. AGENTS.md points to it, and its "Never" bullets name
  imports and calls that lint refuses, such as `os`, `log`, `sql.Open`, `web.New` and
  `http.Get`.
- E-LINT-007: the SQL passed to `Query`, `QueryContext`, `QueryRow`, `QueryRowContext`, `Exec`,
  `ExecContext`, `Prepare` and `PrepareContext` of `*sql.DB`, `*sql.Tx` and `*sql.Conn`, or of an
  interface with such a method, is a constant expression, and these methods are only called
  directly. A list for `IN` goes in as one JSON array read with `JSON_TABLE`, as
  `guides/sql-database` shows. A declared module runs no SQL at all (E-LINT-003).
- `aicoded describe`, the `describe` tool and `aicoded check` show each app's surface: the larger
  of its entry points (pages, page calls for each page that offers them, functions served) and
  its effects (each table its constant SQL writes, once per kind of write, and each mail
  domain). `describe` lists the writes as `writes INSERT users`, and its JSON has `surface` with
  `size`, `entry_points`, `effects` and `writes`; `check`'s JSON has `surface` for every app
  that lint has read. `describe` now runs lint to read the SQL, and warns when it cannot.
- The permission list has a hand-written `modules:` section: the third-party Go modules the app's
  code uses, by module path, such as `golang.org/x/text`, each once and without a version
  (E-MAN-013). Lint refuses a third-party module that the app, or a declared module, imports
  without declaring it (E-LINT-002); the framework, the modules only it imports and the modules
  only tests use need no entry. It checks every package of a declared module that the app's
  build uses (E-LINT-003): no import of `os/exec`, `net`, `syscall`, `plugin`, `unsafe`, `C`,
  `crypto/tls`, `log/syslog`, `go/build`, `go/importer`, the framework or any `net/...` package
  other than `net/http`, `net/url`, `net/mail` and `net/netip`; no `os.StartProcess`,
  `os.FindProcess` or `os.Process`; no `//go:linkname`; no assembly or other source that is not
  Go; only the names of `net/http` app code may use; and no way to open a database or reach its
  driver. `aicoded describe` and the `describe` tool list the declared modules.
- Lint has four more rules for hand-written code. E-LINT-004: `app.Options.Handler` is a direct
  call of the generated `pages.NewHandler(...)` and `app.Options.RPC` of the generated
  `rpc.Server()`, set in the `app.Options` literal, never a raw mux or a wrapped handler.
  E-LINT-005: functions for generated code, whose go doc now says "Generated code only.", such
  as `rpc.Call`, `web.New`, `r.CSRFToken()`, a form field's `Process` and
  `reactive.HTMLBinding`, are not called, and an unexported name of a generated file is not
  used. E-LINT-006: `sql.Open`, `sql.OpenDB`, `sql.Register` and `db.Driver()` are refused; the
  database comes from `sqldb.Open`. E-LINT-009: from `net/http` only the request, response,
  header and cookie types, `StatusText`, `DetectContentType` and the constants are used, from
  `database/sql` its types, isolation levels, `ErrNoRows` and `ErrTxDone`, and `conn.Raw`,
  `slog.SetDefault`, `slog.SetLogLoggerLevel` and `slog.NewLogLogger` are refused; nor does app
  code change a variable of the standard library or the framework, such as `rand.Reader` or
  `time.Local`.
- `aicoded check` and the `check` tool lint every app that builds and vets cleanly, before its
  tests. Lint applies the rules for app code, whose problems have E-LINT codes; test files are
  not linted, and nothing in the code, such as `//nolint`, turns a finding off. E-LINT-001: an
  app imports only its own packages, the building blocks and the standard packages that its page
  lists, so never `os`, `net`, `reflect`, `unsafe` or `runnerproto`; `embed`, `rpc/wire`,
  `web/render` and `protowire` are for generated files, and a file counts as generated only when
  `aicoded generate` wrote it. E-LINT-010: an app holds only plain Go files built on every
  machine, with no assembly, C or object files, no cgo, and no `//go:build` line or `_<os>` or
  `_<arch>` file name that leaves a file out of this build. When the go command is a newer Go than the one `aicoded` was built with,
  lint cannot run and every app gets E-CHK-007, whose fix names both versions.
- `aicoded init <name>` and the `app_create` tool also write `AGENTS.md`: the rules for AI
  assistants that build the app, what they must never do, the loop of `aicoded dev` and
  `aicoded check`, and where to read more. The framework repository has the same file at its
  root. The `next` of `app_create` says to read it first.
- Every package an app imports documents itself: `go doc aicoded.dev/framework/<package>`
  prints what the package is for, its rules and the guide that covers it, and the package's
  `Example` functions show it in use.
- The framework has two example apps. `examples/people` has pages, forms with every field type,
  live values, a database, a file store, mail and a call to `examples/contacts`, which serves
  that call from its own database and checks ownership again. Neither puts personal data in its
  logs or spans. `examples/README.md` says how to run them with `aicoded dev`.
- The docs are built into `aicoded`: guides, task recipes, the changelog and the error pages.
  `aicoded explain <topic>` and the `howto` tool print a page by its path, such as
  `guides/overview`, `tasks/add-form`, `changelog` or `E-DEV-001`. Without a topic, both list
  the guides, the tasks and `changelog`, then the error codes, and `howto` gives each page its
  `summary`. A topic that names no page is E-CLI-001, now titled "no page for this topic or
  error code". The pages are also the resources `aicoded://docs/<path>`, such as
  `aicoded://docs/guides/forms`, and the MCP server's instructions start at
  `howto guides/overview`. The task recipes take their code from the example apps, and a test
  keeps it the same. `llms.txt` at the framework's root lists every guide and task, and a test
  refuses hidden Unicode in the repository.
- `aicoded dev --manual <app> [dir]` runs an app by hand, as under a debugger: `aicoded dev`
  keeps its runner up in a run folder that stays the same, never builds or starts the app, and
  prints the command that starts it:
  `cd <dir> && AICODED_RUNNER_DIR=<run folder> go run .`. The `preview` tool reports such an app
  with `state: "manual"` and the fields `command` and `runner_dir`, which only that state has;
  `preview` generates it and keeps its runner, unless its permission list or `dev.yaml` values
  changed. A `--manual` name that no app has is E-DEV-014. E-RUN-001's fix now names manual mode.
- `aicoded dev` serves a dev UI for the developer at `http://localhost:<port>`, behind a login
  link it prints; that address no longer lists the apps, so take an app's address from `preview`.
  The developer can stop an app there: its address then answers 503 and it is not rebuilt when
  its files change, until `preview` or the developer starts it again. An `aicoded dev` for a
  folder above a running one is E-DEV-012 too. A token file of the dev UI that is not valid is
  E-DEV-018, and a request to the dev UI without logging in is E-DEV-019. No tool result holds
  the dev UI's token.
- `aicoded init <name>` creates an app: `go.mod`, `aicoded.yaml`, `main.go` and `pages/index.html`.
  A bad or taken name is E-CLI-002; an `aicoded` that knows no framework version is E-CLI-003.
- `aicoded check [--frozen] [--json] [--app <name>] [dir]` runs `aicoded generate`, the held
  snapshot check, `go build`, `go vet` and `go test` for every app, and lists each problem with
  its code, `file:line` and fix: E-CHK-002 (build), E-CHK-003 (vet), E-CHK-004 (test), E-CHK-005
  (no `go`) and E-CHK-006 (`go mod tidy`). `--frozen` writes nothing and reports each generated
  file that is out of date as E-CHK-001. Tests run with `-race` when cgo works, and otherwise
  without it, with a note.
- `aicoded describe [--json] [--app <name>] [dir]` summarises the apps and never writes;
  `aicoded explain [CODE]` prints an error page or lists them.
- `aicoded mcp [dir]` serves the tools `app_create`, `check`, `preview`, `what_broke`, `describe`,
  `howto`, `logs`, `traces`, `trace`, `mail_list`, `mail_get` and `mail_receive` over stdio, and
  the resources `aicoded://errors/<CODE>` and `aicoded://changelog`. Tools take app names, never
  paths; a name no app of the workspace has is E-DEV-014. It uses the `aicoded dev` that runs for
  the folder, or runs one itself for the session.
- `aicoded dev` watches the apps and rebuilds one when its files change. An app that fails to
  generate, holds a broken snapshot, fails to build or start, lacks `dev.yaml` values, exits or
  gets a new name on its `app:` line (E-DEV-015) stops alone, and its address answers 503 with
  its problems until a change builds. `dev.yaml` values are read at every start of an app. A port
  in use is E-DEV-011; a second `aicoded dev` for the same workspace is E-DEV-012, and one of
  another version is E-DEV-013. A control socket path that holds something else is E-DEV-016,
  and one too long for a Unix socket is E-DEV-017. Logs, spans and caught mail survive restarts,
  with secret values of 4 bytes or more shown as `[secret <name>]`.
- `aicoded generate` checks every snapshot the workspace's apps hold of this app before it writes
  anything, so a breaking change to `rpc/` fails with E-RPC-013 and leaves `.aicoded/rpc.json` as
  it was. A file other than `client_gen.go` in `services/<app>/` is E-RPC-014. It prints esbuild
  warnings.
- `aicoded dev` carries calls between the apps it runs and checks each one against both
  permission lists. It refuses a call that `services.calls` does not name (E-RPC-008), a call to
  an app that is not running (E-RPC-011), and a viewer token that the runner did not issue to the
  calling app, that is an app's own, or that it issued more than 10 minutes ago (E-RPC-012): call
  with the context of the request or call being served. An app whose held snapshot a called app
  broke fails alone (E-RPC-013); a snapshot of an app outside the workspace only prints a warning.
- `aicoded dev` run in a folder above apps runs all of them. It generates each app, starts each
  one after the apps it calls, and keeps the others running when one fails. Of apps that call
  each other, the first in folder order starts first, so never call, in `OnStart`, an app that
  calls this app too (E-RPC-011). Two apps with one name are refused (E-DEV-010). The folder may
  be reached through a symbolic link; links below it are not followed. An app with no pages that
  serves calls has no address. Without `personas`, `all-roles` has the roles of every app's pages
  and functions.
- `aicoded rpc add <app>`, run in the calling app, finds `<app>` in the folder above it and
  copies its snapshot to `.aicoded/services/<app>.json`. `aicoded generate` then writes the client
  `services/<package>/client_gen.go`, whose package is `<app>` without dashes, and
  `services.calls`. Before it writes anything in the calling app, `rpc add` refuses a name that no
  app or two apps there have, the calling app itself and an app with no function in `rpc/`
  (E-RPC-007), and a package name that is a Go keyword, is predeclared or is taken (E-RPC-006).
- `services.calls` lists the client functions the app's code names, found without
  type-checking: a local variable named like a client package can add a function the app never
  calls, and a client imported with `.` is not seen, so its calls are refused (E-RPC-008). Keep
  the client's name for the client alone.
- For an app with `rpc/`, `aicoded generate` writes `rpc/server_gen.go`, the snapshot
  `.aicoded/rpc.json` and `services.serves`; never edit them. An app with no pages gets
  `access: {}`.
- Calls between apps: exported functions in `rpc/` (`package rpc`) of the shape
  `func Name(ctx context.Context, in In) (Out, error)`, each with
  `//ssr:access caller=<apps> role=<a|b> apps=true`. `caller=` and one of `role=` and
  `apps=true` are required. A function without the line is E-RPC-001; a malformed line, a line on
  anything but an exported function and a line written `// ssr:access` are E-RPC-002; another
  shape, or a name that Go or `rpc/server_gen.go` uses, is E-RPC-003. A function with
  `apps=true` and no `role=` takes no viewer's calls. Fields are `bool`, `int32`, `int64`,
  `uint32`, `uint64`, `float32`, `float64`, `string`, `[]byte`, `time.Time`, exported structs of
  `rpc/`, slices of these, and pointers for optional values; `int`, maps, other packages' types,
  slices of pointers and pointers to slices are refused (E-RPC-004).
- `.aicoded/rpc.json` pins every field's number, and a removed field's number is never used
  again in its struct. A struct that no function reaches any more, or that is renamed, loses its
  numbers, and its fields are numbered afresh. Renaming or removing a function or field, or
  changing a field's type or number, breaks its callers. A snapshot file that is not valid is
  E-RPC-005.
- `rpc.Error(code, msg)` and `rpc.Errorf` with `rpc.InvalidArgument`, `NotFound`,
  `AlreadyExists`, `PermissionDenied`, `FailedPrecondition` or `Unavailable` reach the caller
  with their message, cut at 1 KiB. Any other error or a panic reaches it as `rpc.Internal`
  "internal error". `rpc.CodeOf(err)` reads the code and `rpc.Caller(ctx)` names the calling
  app. A call gets 10 s when its context has no deadline, and at most 30 s; one cut short
  matches `context.DeadlineExceeded` or `context.Canceled` with `errors.Is`.
  `app.Options.RPC` serves the generated `rpc.Server()`, and an app with only `RPC` needs no
  `Handler`.
- Runner protocol 3 adds calls between apps: `RpcService.Call` on `runner.sock` and
  `AppService.Serve` on `app.sock`. `runnerproto` adds `DefaultCallDeadline` (10 s),
  `MaxCallDeadline` (30 s) and `MaxForwardedTokenAge` (10 min), and `OriginHeader` and
  `OriginRunner`: the runner marks its own refusals with the error metadata
  `Aicoded-Origin: runner`. Only a refusal with that mark reaches the caller as a coded error,
  whose text starts with the code and carries its fix line; a called app's own refusal reaches the
  caller as plain text, whatever it looks like. `rpc.CodeOf` reads the status of every error.
  Viewer tokens gain `Claims.App`, for a call an app makes as itself, and
  `viewer.VerifyIssued` checks a token an app hands back to the runner. An app built with this
  framework needs an `aicoded` that speaks protocol 3; the runner refuses a mismatch when the app
  starts (E-RUN-002).
- `sqldb.Open(ctx)` returns the app's own MySQL database as a `*sql.DB`, with no DSN or password;
  it needs `- source: sqldb` under `data` (E-MAN-010). Open it once in `OnStart` and pass values
  with `?` placeholders; one statement runs per call, and times are in UTC.
- `mailer.Send(ctx, mailer.Message{…})` sends from `email.from` to `email.to_domains` only
  (E-MAIL-003); `IdempotencyKey` is required, and a repeated key sends nothing. `mailer.List`,
  `Get`, `Delete` and `Move` read the app's one mailbox: `mailer.Inbox`, `Archive` and `Trash`.
- `filestore.Open(ctx, name)` returns `filestore:<name>` as an `fs.FS` with `Create`, `WriteFile`,
  `Mkdir`, `Remove` and `Rename`; a file appears only when `Close` succeeds. Names are paths inside
  the store (E-FILE-001), a file is at most 1 GiB (E-FILE-002), an undeclared store is E-MAN-011.
- `aicoded dev` offers the personas `all-roles`, with every role the `access` section names, and
  `no-roles` when `dev.yaml` names none.
- `aicoded generate` writes the `access` section of `aicoded.yaml`: one entry per page a viewer can
  open, keyed by URL pattern, with `require`, `guard` and `calls`. Never edit it. The file must be
  one YAML document in block style, or generate refuses it (E-MAN-003).
- Runner protocol 2 adds the file and mail services. An app built with this framework needs an
  `aicoded` that speaks protocol 2; the runner refuses a mismatch when the app starts (E-RUN-002).
- `<ssr:assets/>`, `<ssr:content/>` and `<html>` inside `ssr:if`, `ssr:else-if`, `ssr:else` or
  `ssr:for` are refused (E-GEN-051), and so is a page that renders without an `<html>` element
  (E-GEN-052).
- The permission list (`aicoded.yaml`) gains `data`, entries of `source` (`sqldb`,
  `filestore:<name>`, `connector:<name>`) with their `classes`, and `email` with `from` and
  `to_domains` (E-MAN-007..009). Using an undeclared database, store or mail is E-MAN-010..012.
- Pages: folders under `pages/` with an `index.html` are pages; `aicoded generate` writes their
  code. Every page path needs `<ssr:access role="a,b"/>`, with lower-case role names; rules along a
  path are combined, so the viewer needs a role from each, and `role="*"` admits every viewer.
- Parameter folders: `s_name` captures one URL part as a string and `n_name` a whole number made
  of digits; a part that is not one answers 404. Read both with `r.URLParam("name")`;
  `r.URLParamInt("name")` returns an `n_` value as an `int64`. Folder names are ASCII letters,
  digits and `_`, starting with a letter, and not `main` or a Go keyword. No folder under `pages/`
  starts with `_` or is named `testdata`.
- A page with pages below it is their layout when it contains `<ssr:content/>`, and their gate
  when it does not. A layout shows the page below where `<ssr:content/>` stands. Opening it
  sends the viewer to its default page, or answers 404 without one. Name the default by the
  folders of a page below the layout, relative to it, as `<ssr:content default="settings"/>` in
  `pages/admin/index.html` for `/admin/settings`. `aicoded generate` refuses a default that
  names no such page, or a parameter folder (E-GEN-049); otherwise leave `default` out and
  return the page from `DefaultRoute`. A gate's access rule and `Guard` apply to every page
  below it, but its forms, `Data`, live values, calls, markup and assets stay on its own page,
  which opening it shows: put a list at `pages/notes` and its items at `pages/notes/n_id`. When
  the root page is a gate, each page below it writes its whole document: `<!doctype html>`,
  `<html>`, a `<head>` with `<ssr:assets/>`, and `<body>`.
- `<ssr:assets/>` writes the scripts and styles of its page and of every page shown inside it;
  a page whose scripts or styles would never load is refused (E-GEN-050).
- `<ssr:access … guard="true"/>` adds `Guard(ctx, r) error` to the page's data provider; return
  `web.Forbidden()` for records the viewer may not see, or `web.NotFound()` only when even their
  existence must stay hidden.
- Hooks run in this order: the access rules of every page on the path, then their `Guard`s, root
  first, then the form token (on a post), and `Init<Form>`, `Process<Form>` (only the posted
  form, and only when it is valid) and `Data` for the layouts on the path and the page itself.
  Hooks get `*web.Request` (`r.URLParam(name)`) and `web.ResponseWriter`, which has only
  `Header()`: set a cookie with `w.Header().Add("Set-Cookie", c.String())`.
- End a request with `web.NotFound()`, `web.Forbidden()`, `web.Error(status, message)` or
  `web.Redirect("/path")`; redirects go only to paths on the same site.
- Templates escape `{{ }}` for where the value lands (text, attribute, URL). In
  `href="/{{ slug }}"` a leading `/` of the value is encoded and an empty value becomes `.`, so the
  link never leads to another site. Inline `<script>` code, `srcdoc`, `<style>`, `on*` and `style`
  attributes are errors: put code in `index.ts` and styles in `index.css` next to `index.html`.
  Pass data to scripts with `<ssr:json name="id" value="expr"/>`, one name per template.
- `{{$ expr }}` writes markup, only in element text, and takes only `web.SafeHTML`
  (`web.HTMLConst`, `web.EscapeHTML`, `web.JoinHTML`). Declare such a variable with
  `<ssr:var name="intro" type="web.SafeHTML"/>`: a variable's type may be an exported type of
  package `web`, but of no other package.
- A variable the template declares but never reads, or only binds to an input, builds.
- Whitespace between elements shows as one space, as in the browser: `<b>a</b> <i>b</i>` shows
  "a b". Text in `<pre>`, `<textarea>` and raw-text elements such as `<noscript>` keeps its
  whitespace as written.
- Page scripts import only files of the app, by a path such as `./label`; packages and
  `node_modules` are refused. Images in `<img src>`, next to the template or as `/assets/<file>`,
  are embedded in the app and served under `/_aicoded/assets/`. `pages/assets_gen/` holds no
  source maps.
- Select fields accept only the options `Init<Form>` set.
- Live values: `<ssr:var … reactive="true"/>` with `Subscribe(ctx, r, state)` and
  `state.Set<Name>(v)`; `client-writable="true"` adds `Validate<Name>`. Page scripts import
  `ssr` from `./reactive_gen`. `ssr:bind` works on `<input>` (not `type="file"`, and only with a
  fixed `type`), `<select>` and `<textarea>`.
- Page calls: `<ssr:call name="star" in="StarIn" out="StarOut"/>` adds
  `CallStar(ctx, r, in StarIn) (StarOut, error)` to the page's data provider; the page script calls
  `await ssr.call("star", {...})` over the page's live connection. Access rules and `Guard` run again
  for every call; the roles are those the connection opened with, so a role change takes effect
  when the page reconnects, at the latest after 10 minutes. A failed call rejects with
  `{status, message}`; only `web.Error` messages reach the page.
- `app.Main(app.Options{Handler: h})` runs an app under its runner. Every request reaching `h`
  has a verified viewer; there is no login code in apps.
- `app.Run(ctx, opts)` does the same until `ctx` is done and returns the error instead of
  exiting; use it in tests or to embed the app. `main` calls `app.Main`.
- `app.Options.OnStart(ctx)` runs after the handshake and before the app reports ready; its `ctx`
  can read settings and secrets. An error stops the app.
- `app.Name(ctx)`, `app.Env(ctx)` and `app.Version(ctx)` return the app's name, environment (for
  example `dev`) and release version.
- `auth.Viewer(ctx)` returns the viewer: `.Subject`, the stable id to store as a record's owner,
  `.Name`, `.HasRole(r)`, `.InGroup(g)`.
- `config.String(ctx, name)` reads a setting declared under `settings:` in `aicoded.yaml`.
- `secrets.Get(ctx, name)` reads a secret declared under `secrets:`; call `.Reveal()` only where
  the value is used. Printing or logging a secret shows `[REDACTED]`.
- `telemetry.Start(ctx, name)` starts a span; `defer span.End()`. `span.SetAttr(key, value)`
  records an attribute and `span.RecordError(err)` marks the span as failed.
- `aicoded dev` runs apps locally with test personas. It runs `aicoded generate` first, so
  pages are always built from their current templates.
