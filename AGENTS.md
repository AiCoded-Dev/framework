# AGENTS.md

Rules for AI assistants that build apps with the aicoded framework, `aicoded.dev/framework`, not for
changing the framework itself. Follow them in every change.

## What an app is

- An app is a Go module with a permission list, `aicoded.yaml`, and a `main.go` that calls
  `app.Main`. The permission list names the app and everything it reaches: its SQL database,
  file stores, mail, settings, secrets, outside services and other apps. The runner enforces it.
- Pages are folders under `pages/`, each with an `index.html` template and a `dataprovider.go`
  whose hooks fill it: `pages/notes/n_id/` is `/notes/42`. `aicoded generate` makes them Go code.
- App code imports the framework's packages `app`, `auth`, `config`, `filestore`, `mailer`,
  `outbound`, `rpc`, `secrets`, `sqldb`, `telemetry`, `web`, `web/form` and `web/reactive`: each is
  `aicoded.dev/framework/<name>`, so `form.SelectOption` is in `aicoded.dev/framework/web/form`.
- What every page shares, such as the database, is `type Deps` in `deps/`. Its `Start` method
  opens the building blocks, and `main` passes it to `app.Main` as `OnStart`.
- Functions that other apps call are in `rpc/`. The client of another app is in
  `services/<app>/`, made by `aicoded rpc add <app>`.
- An app has no login code: viewers sign in through the company login first, visitors of a public
  site on its `role="visitor"` pages. `auth.Viewer(ctx)` and `auth.Visitor(ctx)` tell who they are.

## Always

- Put `<ssr:access role="..."/>` on the path of every page. Roles are lower-case names joined by
  commas, and a list admits anyone with one of its roles; `role="*"` admits every viewer, and
  `role="public"` anyone on the internet (`tasks/public-form`). Every rule on the path applies:
  to require two roles, put one on a layout, such as `staff`, and `hr` on the page below it.
- A page with an id in its URL declares `guard="true"` in its `<ssr:access>` and checks the viewer
  in its `Guard`, or `shared="true"` when everyone its rule admits may see every record. A `Guard`
  checks ownership: it compares the record's owner with `auth.Viewer(ctx).Subject` and returns
  `web.Forbidden()` to refuse the viewer, or `web.NotFound()` only to hide that the record exists.
- Put an `//ssr:access caller=<apps> role=<roles>` line right above every function of `rpc/`. Apps
  are joined by commas and roles by `|`; `apps=true`, in place of or next to `role=`, lets the apps
  call with no viewer. Check ownership again in each one that returns a viewer's records, and refuse
  anyone else with the code `PermissionDenied`.
- Store `auth.Viewer(ctx).Subject` as a record's owner, never the viewer's name. Before any use
  of `Subject`, in SQL, a call or an assignment, return when `!viewer.Authenticated()`; only a
  comparison may say `viewer.Authenticated() && viewer.Subject == owner` to allow instead, or
  `!viewer.Authenticated() || viewer.Subject != owner` to refuse (E-LINT-014).
- Store a visitor's own records under `auth.Visitor(ctx).ID`, checked likewise, and let a record's
  page answer anyone else with `web.NotFound()` in its `Guard` (`tasks/visitors-own-records`).
- Give every mail an `IdempotencyKey` that names what it is about, such as `invoice-42-reminder`:
  a retry within 24 hours sends nothing again. Send it after the data it reports is committed.
- Declare in `aicoded.yaml` who uses the app (`audience`, `visitors`), its addresses (`domains`) and
  every data source, mail address, setting, secret, outside service (`egress`) and module it uses.
- Open the database and file stores once, in `OnStart`; elsewhere use the request or call context.
  Ship data files with `aicoded files put`; start and serve without them (`tasks/ship-data-files`).
- Schema changes go in `.aicoded/migration.sql`; never commit it; `aicoded publish` sends it.
- To end a request from a hook, return `web.NotFound()`, `web.Forbidden()`,
  `web.Error(status, message)` or `web.Redirect("/path")`; otherwise return nil, or the error.
  The viewer sees only these messages; any other error shows "Something went wrong.", logged.
- `Data` may return a file, `web.Download("a.csv", b)`; `errorpage/` is the app's own error page.
  Public pages take search tags and a sitemap: `tasks/search-and-sharing-tags`, `tasks/sitemap`.
- Put scripts in `index.ts` and styles in `index.css` by the template; pass data with `<ssr:json>`.
- Run `aicoded check` after every change, fix every problem it lists, and commit generated files.

## Never

- Never write a password, key, token or DSN into code, `aicoded.yaml`, tests or docs. Read
  settings with `config.String` and secrets with `secrets.Get`; call `Reveal()` only where used.
  Bind an outside service's key to its host in `egress`; the runner adds it to each request.
- Never import `os`, `os/exec`, `net`, `syscall`, `reflect`, `unsafe` or `log`, a cloud SDK or
  a database driver: the building blocks reach everything through the runner, and `log/slog`
  logs. App code imports only its own packages, the building blocks, the standard packages that
  `aicoded explain E-LINT-001` lists, and the modules that `modules:` in `aicoded.yaml` declares.
  Tests open the test database with `sqltest.Open(t)` of `aicoded.dev/framework/sqldb/sqltest`.
- Never call `sql.Open`, `sql.OpenDB`, `rpc.Call`, `web.New`, `http.Get`, `http.Post`,
  `http.ListenAndServe` or `http.NewServeMux`, or make an HTTP client: get the database from
  `sqldb.Open`, call another app through its generated client in `services/<app>/`, call outside
  services with `outbound.Client()` kept in an unexported field, and call `app.Main` with an
  `app.Options` literal written in the call, whose `Handler` and `RPC` are only
  `pages.NewHandler(...)` and `rpc.Server()`, which `aicoded generate` writes.
- Never edit generated files: `*_gen.go`, `*_gen.ts`, `pages/assets_gen/`, `.aicoded/` but
  `migration.sql`, and the `access` and `services` sections of `aicoded.yaml`. Change the
  template, `rpc/` or the rest of the permission list, and run `aicoded generate`.
- Never put a form value, a name, an email address, a phone number or any other personal data in
  a log line, a print or a span: `aicoded check` refuses every value from outside the app that
  reaches one, such as a form value, the viewer's or visitor's identity, a database row or a secret
  (E-LINT-008). Return errors instead of logging them: outside `aicoded dev`, the framework
  records an error without its text. Log ids, counts and codes.
- Never build SQL from values: write it as a constant, pass values with `?`, and pass a list
  for `IN` as one JSON value that `JSON_TABLE` reads. When the viewer's role decides which rows
  to read, write one constant statement for each case and choose one in Go (`tasks/list-by-role`).
- Never change data in a form's `Init<Form>` hook: it runs on a GET too, so opening the page would
  change the data. Do it in `Process<Form>`, which runs only for a post with every field valid.
- Never write inline `<script>` code, `<style>` elements, `on*` or `style` attributes, or `{{$ }}`
  of anything but a `web.SafeHTML` from `web.HTMLConst`, `web.EscapeHTML` or `web.JoinHTML`.
- Never add a `replace` line to `go.mod`, a `go.work` file or a `vendor` folder: `aicoded check`
  refuses them (E-LINT-011) but for the framework's `replace` that `aicoded init` writes from a
  checkout, and the delivery pipeline refuses every one (E-GATE-001). Require released versions.
- Never set or read a cookie whose name does not start with `__Host-`. Set each with `Path: "/"`,
  `Secure: true` and no `Domain`, as `w.Header().Add("Set-Cookie", c.String())` (E-LINT-012).
- Never put staff data on a `role="public"` page or its layouts, which anyone may open; a public
  layout also runs above the staff pages. A public page has no viewer and no `Guard`.
- Never use a visitor's email as a key: no lookup by it, no unique key on it (E-LINT-016).
- Never add `//nolint` or `#nosec`, skip a test or weaken a check: stop and tell the developer why.

## The loop

1. `aicoded init --org <org> <name>` creates an app in a new folder, with this file in it and
   `.aicoded/platform.json`, which names its organisation: commit it with the app.
2. `aicoded dev --detach`, in the app's folder or a folder above several apps, runs every app in
   the background, rebuilds an app when its files change, and prints each app's state and address,
   `http://<app>.localhost:8080/`; switch personas at `/_aicoded/persona`. `aicoded dev status`
   prints them again, `aicoded dev restart <app>` restarts one, and `aicoded dev stop` stops all.
3. When something fails, `aicoded what-broke` lists the failed apps' problems, error log lines and
   failed spans; `aicoded logs --env dev` and `traces --env dev` read an app's. Mail is never sent:
   `aicoded mail list <app>`, `mail get <app> <id>`, `mail receive <app> --from <address>`.
4. `aicoded check` generates, builds, vets, lints and tests every app, and lists each problem with
   its code, `file:line` and fix. `aicoded check --frozen` writes nothing and reports every
   generated file that is out of date: run it before you commit.
5. `aicoded explain [topic]` prints a page of the docs, such as `guides/forms` or `E-DEV-003`.

Local values live outside the repository, in the developer's `dev.yaml`. Never open, print or
copy it, `credentials.json` or any file of `aicoded`'s config folder: they hold passwords and keys.
`aicoded describe` tells which values, `mysql:` and personas are set; `aicoded whoami` tells the
organisations and sign-ins. Ask the developer to add a missing value (E-DEV-003; format: E-DEV-002).

The aicoded.cloud MCP has no shell: run every `aicoded` command yourself. Start with its `orgs`;
name one marked `new` to the developer before using it; with several, ask which one, never guess; an
existing app's is in `.aicoded/platform.json`. `app_create` and `howto` name the platform's version:
install it when `aicoded version` differs (E-CLI-011); upgrade older apps first (E-GATE-007). Sign
in at once: `aicoded login --begin --org <org>`, `cli_login`, `--code <code>` (E-CLI-013).

## Publishing

Publish only when the developer asks, and commit everything first: a publish sends the commit `HEAD`
names, never what is not committed. `aicoded publish -m <summary>`, in the app's folder, runs
`aicoded check --frozen` without the tests, gives a publish id, waits and starts the preview; if
your shell stops it, the publish goes on. `aicoded status <id>`, or MCP `release_status`, shows the
steps, problems, notes (which never stop a publish) and outcome. Tell the developer the outcome
and, once live, the address `Live at` or `release.url` gives; never guess one. Fix problems as
with `aicoded check`. Without a sign-in to the app's organisation (E-CLI-004, E-PUB-023), sign in
with a code as above. A publish is held for its owner's preview: give its address; it is not live.
Only when the developer asks: release it (`aicoded release <id>`, MCP `release`), publish straight
to production (`--release`), start or end a preview (`preview_start`, `preview_end`), or read
production logs (MCP `logs`). Invite no one. A new publish replaces one waiting for approval.

## Where to read

- `guides/overview` is the place to start: how an app works, with a link to every guide.
- `guides/rules` lists each rule lint applies to app code, what to do instead, and its code.
- The recipes `tasks/<name>`, besides those named above: `new-app`, `add-page`, `add-form`,
  `add-live-value`, `list-from-database`, `ownership-check`, `email-after-a-write`, `upload-a-file`,
  `offer-a-csv-download`, `own-error-page`, `call-another-app` and `call-an-outside-service`.
- `changelog` lists what changed in the framework; an error code, such as `E-DEV-003`, its error.
- `aicoded describe` summarises what each app serves, calls and reaches, and its generated files.
- `go doc aicoded.dev/framework/<package>` prints a package's overview and rules; its examples
  are in `example_test.go` in the folder `go list -m -f '{{.Dir}}' aicoded.dev/framework` prints.
