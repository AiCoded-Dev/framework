# Tools: the aicoded commands

`aicoded` creates apps, generates their code, checks them, describes them, explains its errors
and docs, connects apps that call each other, runs them on your computer and reads what went wrong
there, signs you in to the platform, publishes apps to it, runs their previews there and uploads
their data files. Your AI
assistant runs these commands in its own shell. Every problem it reports has a code, a
`file:line` where there is one, a one-line fix and a docs link.

## The commands

```text
aicoded init [--org <organisation>] <name>
aicoded org <organisation> [dir]
aicoded generate [dir]
aicoded check [--frozen] [--no-tests] [--json] [--app <name>] [dir]
aicoded describe [--json] [--app <name>] [dir]
aicoded explain [topic]
aicoded rpc add <app>
aicoded dev [--manual <app>] [dir]
aicoded dev --detach [--manual <app>] [dir]
aicoded dev status [dir]
aicoded dev restart <app> [dir]
aicoded dev stop [dir]
aicoded what-broke [--app <name>] [--json] [dir]
aicoded mail list <app> [--limit <n>] [--json]
aicoded mail get <app> <id> [--json]
aicoded mail receive <app> --from <address> [--subject <subject>] [--text <text>]
aicoded login [--org <organisation>] [--device]
aicoded login --begin [--org <organisation>]
aicoded login --code <code>
aicoded logout [--org <organisation> | --all]
aicoded whoami [--json]
aicoded publish [--app <name>] [-m <summary>] [--release] [--no-wait] [--org <organisation>] [dir]
aicoded status [--json] [--org <organisation>] <id>
aicoded release [--no-wait] [--org <organisation>] <id>
aicoded preview [--org <organisation>] <id>
aicoded preview end [--org <organisation>] [dir]
aicoded files put [--local] [--dev <folder>] [--org <organisation>] <store> <file> <name>
aicoded files ls [--uploads] [--org <organisation>]
aicoded files rm <store> <name>
aicoded files drop [--org <organisation>] <sha256>
aicoded logs --env <env> [--app <name>] [--since <time>] [--until <time>] [--level <level>] [--trace <id>] [--contains <text>] [--limit <n>] [--json] [--org <organisation>] [dir]
aicoded traces --env <env> [--app <name>] [--since <time>] [--until <time>] [--trace <id>] [--limit <n>] [--json] [--org <organisation>] [dir]
aicoded health [--env <env>] [--app <name>] [--since <time>] [--until <time>] [--json] [--org <organisation>] [dir]
aicoded version
```

`dir` is the current folder by default. `aicoded` exits with 0 when it succeeds, 1 when it
reports a problem and 2 when the command line is not valid. `aicoded dev` has its own guide,
[aicoded dev](dev.md). Next to these commands your AI assistant uses the aicoded.cloud MCP, for
your organisations and apps, the sign-in of `aicoded`, releases, previews and the platform's logs:
see [the aicoded.cloud MCP](remote-mcp.md).

## aicoded init

`aicoded init [--org <organisation>] <name>` creates an app in a new folder `<name>`: `go.mod`, a
permission list with `app: <name>` and an audience of everyone in the company, `main.go`, one
page and `AGENTS.md`, the rules for AI assistants that build the app. It then runs
`aicoded generate` and `go mod tidy`.

- `--org` also writes `.aicoded/platform.json`, which names the platform and the organisation the
  app is built for; see [the app's organisation](#the-apps-organisation). The aicoded.cloud MCP's
  `app_create` gives this command with the organisation filled in. Without `--org` it writes no
  such file.

- The name is 2 to 63 lowercase letters, digits and dashes, starting with a letter and ending
  with a letter or digit, and no folder there may have it (E-CLI-002).
- `go.mod` requires the framework version this `aicoded` was built with. An `aicoded` installed
  with `make install` in a framework checkout writes a `replace` line to that checkout instead and
  says so. `aicoded check` accepts that line only from the `aicoded` installed from that very
  checkout, and refuses every other `replace`, any `go.work` file, a `vendor` folder, a module
  cache that `go mod verify` does not pass and every GOFLAGS entry outside the short list it
  allows (E-LINT-011); the delivery pipeline refuses a `replace` line too (E-GATE-001), so
  require a released version before you publish.
  An `aicoded` that knows neither refuses (E-CLI-003).
- When `go mod tidy` fails, often for want of a network, `aicoded init` removes the new folder
  (E-CHK-006).

## aicoded org

`aicoded org <organisation> [dir]` writes `.aicoded/platform.json` in the app in `dir`, the
folder that holds its `aicoded.yaml`, with the platform's address and the organisation, and
prints `aicoded org: <path> names <organisation> at <address>; commit it with the app`. A folder
without `aicoded.yaml` is a command line that is not valid. Commit the file: it holds no secret,
and everyone who works on the app then uses the same organisation. No other command but
`aicoded init --org` writes it.

## The app's organisation

The commands that work with an app on the platform, `publish`, `status`, `release`, `preview`,
`preview end`, `logs`, `traces` and `health`, use the sign-in to one organisation, the first of:

1. the one `--org` names;
2. the one the app's `.aicoded/platform.json` names, in the app's folder, or in the current
   folder for `status`, `release` and `preview <id>`;
3. the only organisation you are signed in to.

- No sign-in to that organisation is E-PUB-023: ask your assistant for a code, or run
  `aicoded login --org <organisation>`.
- Several sign-ins and no file and no `--org` is E-PUB-024: pass `--org`, or run
  `aicoded org <organisation>` and commit the file.
- An `--org` other than the file's is E-PUB-025.
- A file that names another platform than the one `aicoded` connects to is E-PUB-026: the address
  in the file never chooses where `aicoded` connects, which `AICODED_PLATFORM` does, so an app
  copied from elsewhere cannot send your sign-in or a publish to another host.
- A file that `aicoded` cannot read, such as a symbolic link or one that is not one small JSON
  object, is E-PUB-027.

Each of these stops the command before it sends anything. The published migrations that
`aicoded dev` and `aicoded check` fetch use the same rule, without `--org`, for each app from its
own folder.

## aicoded generate

`aicoded generate [dir]` writes the generated files of the app in `dir`: the code of its pages, a
`dataprovider.go` in a page folder that has none, the code and the `dataprovider.go` of its error
page in `errorpage/`, the built assets, the server and snapshot of its `rpc/` functions, the clients
of the apps it calls, and the `access` and `services` sections of its permission list. `aicoded
dev`, `aicoded check` and `aicoded rpc add` run it themselves. It needs `go.mod` next to
`aicoded.yaml` (E-GEN-037).

## aicoded check

`aicoded check [--frozen] [--no-tests] [--json] [--app <name>] [dir]` checks every app under the
folder, or the one named.

- It first runs lint's precheck for every app, before any other go command: GOFLAGS and a
  `vendor` folder decide what the go command builds and runs, so an app whose GOFLAGS or
  `vendor` folder lint refuses (E-LINT-011) gets no other step.
- For each app it runs `aicoded generate`, which completes a permission list whose `access` section
  is missing or old, and lists the files it wrote, checks the snapshots the app holds, and runs
  `go build`, `go vet`, lint and `go test`; a step that fails skips the later steps of that app.
  Every problem has its code, `file:line`, fix and docs link (E-CHK-001 to E-CHK-008, and the E-LINT
  codes of lint). A go command that a signal stops, such as the `go test` that a test kills, is
  E-CHK-008, with no position.
- Lint applies the rules for app code to every file but the tests, and nothing in the code can
  turn a finding off. [Rules for app code](rules.md) lists each rule, what to do instead and its
  E-LINT code. A file counts as generated, with what generated files may import and call, only
  when `aicoded generate` wrote it. When the go command is a newer Go than the one `aicoded` was
  built with, lint cannot read the code, and every app gets E-CHK-007.
- Once lint has read an app, the report gives its surface, as `aicoded describe` does.
- With `--frozen` it writes nothing and reports every generated file that is out of date
  (E-CHK-001), as the security checks will.
- It checks the app's `.aicoded/files.json`, which pins its data files, when there is one
  (E-FILE-004); see [aicoded files](#aicoded-files).
- The tests run with `-race` when cgo works (`go env CGO_ENABLED` is `1` and its C compiler is on
  `PATH`, as the first app that passes the precheck sees them); otherwise they run without it and
  `check` says so, since the delivery pipeline will run them with `-race`. They always run with
  `-count=1`: a result in the go command's test cache never stands for a run. They get none of
  the files `aicoded` inherited from your shell or your AI assistant, and where `aicoded` cannot
  keep those, on a system other than Linux and macOS or on Linux without `/proc`, they do not
  run (E-CLI-015).
- With `--no-tests` it skips the tests and does not probe `-race`; every other step runs. The
  report says so: `no_tests` is `true` in JSON, and the text ends with
  `tests did not run (--no-tests)`.
- `--json` prints the same report as JSON.
- It exits with 1 on any problem.

```text
ok  people
  surface 5 (5 entry points, 2 effects)
aicoded check: ok
```

## aicoded describe

`aicoded describe [--json] [--app <name>] [dir]` summarises each app for your AI assistant:
its app type, owner and audience, pages with their access rules, functions served and called,
database, file stores, connectors, mail, outside services, scheduled jobs, settings, the names of
its secrets, the modules it declares, its size, resources and review period, the tables its SQL
writes, its surface, generated files that are out of date, and its local setup in `dev.yaml`,
never a value of it: see [aicoded dev](dev.md). Each line shows only when the app has the
item. It writes nothing. For the room-maintenance example, in a workspace whose `dev.yaml` names
`mysql:` and one persona, it prints:

```text
app room-maintenance (/home/me/apps/room-maintenance)
  class internal-tool
  owner group:hotel-ops-leads
  audience group:hotel-staff
  page /tickets  require staff
  page /tickets/report  require staff
  page /tickets/{id}  require staff  guard
  page /tickets/{id}/edit  require staff  guard
  page /tickets/{id}/status  require staff, hotel-ops  guard
  database
  size S
  resources small
  ttl 180d
  writes INSERT rooms, INSERT tickets, UPDATE tickets
  surface 5 (5 entry points, 3 effects)
  local workspace /home/me/apps
  local mysql set
  local persona alice  roles staff, hotel-ops  groups lisbon
```

The `local` lines come from `dev.yaml`, as `aicoded dev` run in the described folder uses it: the
workspace it holds for that folder; `local mysql set` or `not set`, for an app that declares
`sqldb`; each persona with its roles and groups, or `local personas none` when `aicoded dev` uses
`all-roles` and `no-roles`; and `local setting <name> set` or `not set`, and the same for each
secret, by name. When `dev.yaml` holds no workspace for the folder itself, `local note:` says
what `aicoded dev` does then, and names the nearest folder above it that has one, whose values
`aicoded dev` uses only when it runs there; when `aicoded dev` cannot read `dev.yaml`,
`local problem:` gives the code, such as E-DEV-001.

An app with more in its permission list gets more lines, such as `connectors crm` after
`files`, `egress api.partner.example` and `schedule daily-summary  cron 0 6 * * *` after the
mail, and `external audience magic-link` after `audience`. A page with an id in its URL shows
`guard` or `shared`, as [access](access.md) explains: the people example prints
`page /users/{login}/info  require staff  shared`. An app with public pages, which anyone on the
internet may open, prints `public audience: anyone on the internet` after `audience`, and
`public` in place of `require` on each public page: the event-signup example prints
`page /signup  public`. An app with its own error page prints `error page` after its pages, and
`--json` has `"error_page": true`.

`--json` prints the same summary as JSON, and the delivery pipeline builds its simulated attacks
from it. Each app's `pages` hold what the lines above show, with no `require` on a public page or
a visitors' page, and its `routes` list every page and layout, sorted by path:

- `path` and `require`, as the `access` section of the permission list writes them, with an
  empty `require` on a public page and on a visitors' page;
- `public`: `true` for a public page or layout, whose own rule and every rule above it are
  `role="public"`;
- `visitor`: `"required"` for a visitors' page or layout, `"optional"` for a public page with
  `visitor="optional"`, and `""` for any other; `visitor_roles`, the visitor roles the page asks
  for, as the `access` section writes them;
- `template`, the route's `index.html` in the app folder;
- `layout`: `true` for a layout with pages below it, which only redirects to one of them and has
  no entry in the `access` section unless it is public or for visitors;
- `params`, the parameters of the URL in path order, each with its `name` and a `kind` of
  `number` (an `n_` folder) or `string` (an `s_` folder);
- `guard`: `true` when a `Guard` runs on the path; `guard_at` is the path of the route whose
  template declares the nearest one, or `""`;
- `shared`, as in the `access` section;
- `live`: `true` when the page opens a live connection, because it or a layout above it has
  live values or page calls;
- `calls`, the page calls of the page and the layouts above it;
- `forms`, the forms of the route's own template, each with its `name` and its `fields`: `name`,
  `kind` (`input`, `file`, `textarea` or `select`), `go_type`, `required` and `multiple`.
  Radio buttons or checkboxes that share a name are one field.

In the room-maintenance example, `/tickets/{id}/status` has `"guard": true` and
`"guard_at": "/tickets/{id}"`: the `Guard` of the ticket's page runs before the status page.

The surface is the app's size: the larger of its entry points and its effects. Its entry points are
its pages, its page calls, counted once for each page that offers them, the functions it serves
other apps and its scheduled jobs; its error page is none. Its effects are the tables its SQL
writes, counted once for each of `INSERT`, `UPDATE`, `DELETE` and `REPLACE`, its connectors, the
outside services it may call and the domains it may mail. The writes come from lint, which reads the
SQL; when the app does not compile, or lint's precheck refuses its GOFLAGS or `vendor` folder,
`describe` counts no writes and says so in a warning. Only `INSERT`, `UPDATE`, `DELETE` and
`REPLACE` count, and a write to several tables counts its first table; a `SELECT` and a `CREATE`,
`ALTER` or `DROP` of a table or index are not writes, and statements lint refuses outright, such as
`CALL`, `TRUNCATE`, `SET`, `PREPARE` and `EXECUTE` (E-LINT-007), never reach the surface. Nothing
compares the surface with `size` yet.

## aicoded explain

`aicoded explain <topic>` prints a page of the docs built into `aicoded`: a guide such as
`guides/overview`, a task recipe such as `tasks/add-form`, the changelog for AI assistants
(`changelog`) or the page of an error code such as `E-DEV-001`. `aicoded explain` with no topic
lists them all, with their titles. The pages are the same as in the repository's `docs/` folder,
and need no network. An unknown topic is E-CLI-001.

## aicoded rpc add

`aicoded rpc add <app>`, in the folder of an app, lets it call the functions of the app named
`<app>`: it copies that app's snapshot to `.aicoded/services/<app>.json` and generates the client
`services/<app>/client_gen.go`. See [calls between apps](calls-between-apps.md).

## aicoded what-broke

`aicoded what-broke [--app <name>] [--json] [dir]` prints what went wrong in the `aicoded dev`
that runs for `dir`: the problems of each app that failed, with code, `file:line`, fix and docs
link, then the last error log lines and the last failed spans, each after its app, as
`aicoded logs` and `aicoded traces` print them. `--app` keeps one app, and `--json` prints
`problems`, `errors` and `failed_spans`. With nothing wrong it prints
`Nothing broke in aicoded dev.` Without a running `aicoded dev` it fails with E-DEV-022: run
`aicoded dev --detach`.

## aicoded mail

`aicoded dev` catches the mail its apps send, and keeps each app's mailbox. These commands read
and fill it, in the `aicoded dev` that runs for the current folder, and fail with E-DEV-022
without one:

- `aicoded mail list <app>` lists the app's caught mail and mailbox, newest first, with each
  message's `id`, folder, time, sender, recipients and subject: 100 messages by default, and up
  to 1000 with `--limit`. `--json` prints them as JSON.
- `aicoded mail get <app> <id>` prints one message: its headers, the names of its attachments,
  its text and its HTML. `--json` prints it as JSON.
- `aicoded mail receive <app> --from <address> --subject <subject> --text <text>` delivers a test
  message to the app's inbox, as if it had arrived by mail, and prints its id. `--from` must be
  given.

Apps are named by the `app:` line of their `aicoded.yaml`, never by a folder. See
[mail](mail.md).

## aicoded login

`aicoded login --org <organisation> [--device]` signs you in to the platform, as a builder of
your organisation; `--org` is the organisation's name on the platform. Without `--org`, it signs
in to the organisation that the current folder's `.aicoded/platform.json` names, and fails with
E-CLI-014 in a folder without one. Sign-ins to several organisations are kept side by side.

- It prints the address of the sign-in: open it in a browser on this computer. You sign in with
  your organisation's company login or, in an organisation that invites its builders, with the
  account you were invited with. The browser then comes back to `aicoded`, which listens for it
  on `127.0.0.1` only, and refuses an answer that does not belong to this sign-in. It waits 5
  minutes (E-CLI-008). `aicoded` does not open the browser itself.
- On a computer without a browser, such as a remote server, use `--device`: it prints an address
  and a code instead. Open the address in a browser on any device, enter the code there, and
  confirm. The code expires after 10 minutes (E-CLI-008).
- When the platform refuses you, the error quotes its reason (E-CLI-006). When you are not in
  your organisation's builder group, or not invited, ask your administrator to add you to it.
  When no organisation has the name you gave, check the name with your administrator.
- Your assistant signs you in with a one-time code from the aicoded.cloud MCP instead: it runs
  `aicoded login --begin --org <organisation>`, which keeps a secret on this computer for 10
  minutes with the organisation and prints the challenge, never the secret, gives the challenge
  and that organisation to the MCP's `cli_login`, and runs `aicoded login --code <code>` with the
  code it gets, which works once, for one minute. Without `--org`, `--begin` uses the
  organisation that the current folder's `.aicoded/platform.json` names, and fails with E-CLI-014
  in a folder without one. The code is useless without the secret, which never leaves this
  computer, and `--code` signs in only to the organisation `--begin` named. A code that is not
  valid, one given for another organisation, or one without a current `--begin` fails with
  E-CLI-013. `--code` excludes `--begin`, `--org` and `--device`, and `--begin` excludes
  `--device`.
- Ctrl-C stops the sign-in, and `aicoded login` prints `sign-in cancelled`.
- It prints `Signed in to <organisation> as <email>.` A new sign-in to an organisation replaces
  and revokes the one to it before; the sign-ins to other organisations stay.

```text
To sign in to acme, open this address in a browser on this computer, or run aicoded login --org acme --device on a computer without one:

    https://api.aicoded.cloud/oauth/authorize?client_id=aicoded&...

Signed in to acme as ana@acme.example.
```

The sign-in lives in `credentials.json` in your user configuration folder, next to `dev.yaml`,
with one entry per platform address and organisation. It works like a password: the file must have mode 600 and
its folder mode 700, and `aicoded` refuses to use them while others can read them (E-CLI-007).
Commands that use the sign-in at the same time take turns through `credentials.lock`, a file
next to it, so that only one of them refreshes the sign-in and the others use the result; a
command waits at most 30 seconds for its turn, and then fails with an error that names the file.
`AICODED_PLATFORM` names the platform, `https://api.aicoded.cloud` by default; it must be an
`https` address, with or without `:443`, or `http://127.0.0.1:<port>` for a platform on this
computer (E-CLI-005).

Your AI assistant signs `aicoded` in with `--begin --org`, the MCP's `cli_login` and `--code`, as
above, and needs no browser for it; see [the aicoded.cloud MCP](remote-mcp.md). The browser
sign-in is for you, when you work without an assistant.

## aicoded logout

`aicoded logout [--org <organisation> | --all]` deletes a sign-in from this computer and asks the
platform to revoke it: the one to `--org`, every one with `--all`, and, with neither, the one to
the organisation that the current folder's `.aicoded/platform.json` names (E-CLI-014 in a folder
without one). It deletes the sign-in even when the platform cannot be reached, and then says
that it stays valid on the platform until it expires, within 30 days.

## aicoded whoami

`aicoded whoami [--json]` prints the organisation, the email address and the scopes of each of
your sign-ins, one line each, as the platform sees them; `--json` prints them as an array. It refreshes the sign-in first when it is about to expire.
A sign-in it cannot tell gets the line `<organisation>  <code>: <message>; fix: <fix>`, and in
`--json` an entry with `org`, `error` and `fix`: E-CLI-009 when the platform cannot refresh it
right now, which keeps the sign-in, and E-CLI-004 when the platform no longer accepts it. When no
sign-in works, it also prints the first one's error, with its fix and docs link, and exits with 1.
Without a sign-in it fails with E-CLI-004.

```text
acme  ana@acme.example  app:create
beta  E-CLI-004: beta at the platform at https://api.aicoded.cloud no longer accepts your sign-in; fix: run aicoded login --org <your organisation>
```

## aicoded publish

`aicoded publish [--app <name>] [-m <summary>] [--release] [--no-wait] [dir]` sends the commit `HEAD` names,
of the app in `dir`, to the platform's delivery pipeline, which checks it and writes its change
record. [Publishing](publishing.md) tells the whole story.

- `dir` must hold `aicoded.yaml` and be the top level of a git repository with a commit
  (E-PUB-001), with nothing left uncommitted (E-PUB-002). `--app` refuses an app of another name
  (E-PUB-003). It needs git 2.31 or later (E-PUB-012).
- It runs `aicoded check --frozen --no-tests` as a released `aicoded` does, and prints its
  problems and sends nothing when it finds any (E-PUB-004).
- It sends a git bundle of the commit with its history since the app's last verified publish,
  or all of it on the first publish, at most 32 MiB (E-PUB-009), with the app's name and a
  summary: `-m`, or the commit's subject. The first publish of a name creates the app, owned by
  you.
- It sends the draft of schema changes, `.aicoded/migration.sql`, with the commit, and refuses a
  commit that holds it (E-MIG-001). Once the publish passed, it deletes the draft, as
  `aicoded status` does after `--no-wait`. See [Schema changes](schema-changes.md).
- It prints `Published <app> at <commit> as <id>.`, then waits for the outcome, asking every 3
  seconds for up to 35 minutes, and prints the steps, the problems as `aicoded check` prints
  them, the notes, which do not stop a publish, the decision on releasing a publish that passed,
  and the status. It exits with 0 when the publish passed and 1 otherwise. Ctrl-C stops the
  waiting, not the publish. `--no-wait` returns at once, and says how to start the preview and
  release the publish once it passed.
- The platform holds a publish that passed for your preview: the end of the waiting says
  `Held for preview, not live: its owner asks for its release with aicoded release <id>.`, then
  it starts the app's preview with the publish and prints it, as `aicoded preview <id>` does, with
  a line on what the preview does not do as production does, and
  `It is not live. When the app's owner asks for its release: aicoded release <id>.` A preview
  that does not start is printed with its code, then what to do; the publish stays held, and the
  command exits with 0. See [publishing](publishing.md).
- `--release` skips the preview: once the publish passed, it goes live by itself or waits for an
  approver, and the command says so after the id. `aicoded publish --release --no-wait` sends it
  and returns at once. `--preview`, from older versions, exits with 2: holding is the default.
- When the platform refuses the sign-in for want of an app's scopes, or does not accept its
  token, as when this computer's clock is off, it refreshes the sign-in once and asks again. That
  is how a sign-in gets the scopes of the app its first publish created. A token the platform
  still does not accept is E-CLI-004. `aicoded status` does the same.

## aicoded status

`aicoded status [--json] <id>` prints a publish as the end of `aicoded publish` does, at once:
its steps, its problems, its notes, the decision on releasing it, with `Live at <address>` once
the release is live, and its status, `queued`, `running`, `passed`, `failed`, `refused` or
`error`. `--json` prints the publish as JSON, the address as `release.url`. It exits
with 1 when the publish failed, was refused or ended in error. An id is `pub_` and 26 lowercase
letters and digits; another shape exits with 2. An id the platform does not know in your organisation is E-PUB-013, a publish of
another builder's app E-PUB-005, and one of an app of yours that was archived E-PUB-006.
When the app's preview runs this publish and could not start it, such as when copying its data
files failed, a last line `Preview trouble: <reason>` gives the coded reason, and `--json` gives
it as `preview_trouble`.

## aicoded release

`aicoded release [--no-wait] <id>` asks for the release of the publish `<id>`, held for its
owner's preview by `aicoded publish`; only the app's owner may. The platform decides again against the app
type: the publish goes live by itself, waits for an approver, or is not released, with the
reason. It then waits, as `aicoded publish` does, until the release is live, waits for an approver
or ends otherwise, printing each state, such as `going live ...`, and prints the publish as
`aicoded status` does; `--no-wait` prints it at once. It exits with 1 when the release was refused
or failed. A publish that is not held, as one published with `--release`, is E-REL-037, and one
that a newer publish of the app superseded E-REL-038; asking again for a release already asked for prints the
publish as it is. An id is `pub_` and 26 lowercase letters
and digits; another shape exits with 2.

## aicoded preview

`aicoded preview <id>` runs the publish `<id>` as its app's preview on the platform, and
`aicoded preview end [dir]` ends the preview of the app in `dir`; see
[publishing](publishing.md). Only the app's owner may do either. `aicoded preview <id>`
prints the preview's address and when it expires, in RFC 3339:

```text
Preview of demo at https://demo.acme.preview.aicoded.cloud/ until 2026-11-13T10:00:00Z.
Invite up to five people in the console.
```

A publish that has not passed its checks is E-REL-029, and one whose permission list declares a
setting or a secret with no value for the preview E-REL-030. An id is `pub_` and 26 lowercase
letters and digits; another shape exits with 2. `aicoded preview end` prints
`Preview of <app> ended; its data is being deleted.`, or exits with 1 and says that no preview of
the app is running.

## aicoded files

`aicoded files` handles the app's data files: files you upload, which the commit pins in
`.aicoded/files.json` and a publish's preview, then its release, copies into one of the app's file
stores. [File stores](file-stores.md) says how an app uses them. It works on the app
whose `aicoded.yaml` is in the current folder, and on the platform with the sign-in of the app's
organisation, as `aicoded publish` does. Only the app's owner may upload, list the uploads or drop
one (E-PUB-005; E-PUB-006 for an archived app). The app must have been published once, since the
first publish creates it and makes you its owner: before that, the platform has no app of its name
(E-PUB-019). The platform refuses an upload before any byte is sent with E-PUB-031 in two cases:
the organisation's apps run In your own cloud, where data files are not available yet, or the
organisation is not placed on a server yet, which the platform's operator does.

- `aicoded files put [--local] <store> <file> <name>` uploads the local file `<file>` and pins it
  as `<name>` in the store `<store>`. It first checks that `aicoded.yaml` declares the store
  (E-MAN-011), that the name is valid in a store (E-FILE-001), that the file is a regular file of
  1 byte to 1 GiB (E-FILE-004, E-FILE-002), and that `.aicoded/files.json` does not pin that store
  and name to other content (E-FILE-005). Then it hashes the file, starts its upload into the app's
  uploads on the platform, copies it into the `aicoded dev` store, sends the parts the platform
  does not hold yet and pins it, in that order, so a refusal changes nothing. The platform refuses
  before any byte is sent a name that an earlier publish pinned to other content (E-PUB-033) and
  uploads over 10 GiB (E-PUB-028). A file the app's uploads hold already is not sent again. Every 2
  seconds it prints `aicoded files put: sent <n> of <m> parts of <size>` to stderr. When the
  connection breaks, it sends the parts again, up to 5 times in one run; then run the same command
  again, and it continues from the first part the platform does not hold. It ends with the file's size and sha256: commit
  `.aicoded/files.json` and publish.
- `--local` only copies the file into the `aicoded dev` store and pins it, without signing in. A
  publish that pins a file the app's uploads do not hold fails (E-PUB-030): run
  `aicoded files put` without `--local` before you publish.
- It copies the file into the store of the `aicoded dev` that runs for the app's folder.
  `--dev <folder>` names another folder that `aicoded dev` runs for, which must be a folder above
  the app's, such as a workspace of several apps; any other folder exits with 2. A running
  `aicoded dev` sees the file at once.
- `aicoded files ls` prints each pinned file's store, name, size and sha256 and, when you are
  signed in, whether it is `uploaded`, `uploading (<n> of <m> parts)` or `missing`. `--uploads`
  lists the app's uploads instead: each one's sha256, size, state, `uploaded`,
  `uploading (<n> of <m> parts)` or `being deleted`, and what keeps it, `live`, `release <id>`,
  `pending release <id>`, `publish <id>`, `preview` or `nothing`. Neither reads a
  store of a running app.
- `aicoded files rm <store> <name>` unpins a file in `.aicoded/files.json`, and exits with 1 when
  the file is not pinned. It changes no store: a store keeps the file until the app removes it
  with `filestore.Remove`.
- `aicoded files drop <sha256>` deletes an upload that nothing keeps from the app's uploads, and
  refuses one that something keeps, naming what (E-PUB-032). The platform deletes an upload that
  nothing keeps by itself 30 days after it was last pinned or finished, and an unfinished one 24
  hours after its last part. A `<sha256>` that is not 64 of `0-9` and `a-f` exits with 2.

## aicoded logs

`aicoded logs --env <env> [dir]` prints the log lines of an app, oldest first, as
`<time> <level> <text>`, with `trace <id>` after a line that has a trace. It reads the app that
`aicoded.yaml` in `dir` names, or the one `--app` names: in the `aicoded dev` that runs for `dir`,
or on the platform with your sign-in, which must carry the app: you must own it.

- `--env` is `dev`, `preview` or `production`, and must be given; without it, or with another
  value, `aicoded logs` exits with 2. Production logs hold what the app logged while people used
  it: read them only to find out why something fails, and never copy them anywhere else.
- `--env dev` reads the newest lines that `aicoded dev` keeps of the app, with the values of its
  secrets hidden, as the dev UI shows them; without a running `aicoded dev` it fails with
  E-DEV-022. `--contains` keeps the lines whose text holds a text, in any case, in `aicoded dev`
  only. `--since`, `--until` and `--org` read the platform only, and are a command line that is
  not valid with `--env dev`.
- `--since` and `--until` bound the time read: a time in RFC 3339, such as
  `2026-10-24T09:00:00Z`, or a while ago, such as `30m`, `6h` or `2d`. By default it reads the
  hour up to now. They may be at most 7 days apart (E-PUB-015), and the platform keeps 30 days.
- `--level` keeps the lines of that level or higher: `DEBUG`, `INFO`, `WARN` or `ERROR`. `--trace`
  keeps the lines of one trace.
- `--limit` is how many of the newest lines to read: 100 by default, at most 1000 (E-PUB-016).
- `--json` prints the lines as JSON, newest first, each with its `time`, `level`, `body`,
  `trace_id`, `span_id`, `release`, `env` and `attributes`.
- A value that is not valid is E-PUB-017, an app of another builder E-PUB-005, an archived app
  E-PUB-006, an app that is not on the platform E-PUB-019, and a platform that cannot read logs
  right now E-PUB-018. More rows than one answer holds, at most 16 MiB, is E-PUB-020: ask for
  fewer, or a shorter time. A time whose rows the platform cannot read is E-PUB-021. Like
  `aicoded status`, it refreshes your sign-in once when it lacks the app's scope.

Every read, and every refusal, is written to the platform's audit log: who asked for which app, the
outcome, and the range and filters, never the lines.

```text
2026-10-24T09:12:03.120Z INFO  page served
2026-10-24T09:12:04.007Z ERROR form failed: E-SQL-001  trace 4bf92f3577b34da6a3ce929d0e0e4736
```

## aicoded traces

`aicoded traces --env <env> [dir]` prints the spans of an app, oldest first, each with its name,
duration, `failed` and its status message when it failed, and its trace. With `--trace <id>` it
prints the spans of that trace instead, indented below the span that holds them. It takes
`--env`, `--app`, `--since`, `--until`, `--limit`, `--json` and `--org` as `aicoded logs` does,
and refuses the same way. With `--trace`, `--limit` is how many of the trace's newest spans to
read, 1000 by default. With `--env dev`, it reads the spans of the newest 200 traces that
`aicoded dev` keeps, and with `--trace` and no `--app` the spans of every app in that trace, each
line after its app, and in JSON with its `app`. With
`--trace 4bf92f3577b34da6a3ce929d0e0e4736` it prints:

```text
2026-10-24T09:12:04.001Z HTTP POST  12.4ms  failed: E-SQL-001
2026-10-24T09:12:04.003Z   sql.exec  9.1ms  failed: E-SQL-001
```

## aicoded health

`aicoded health [dir]` prints the health of an app on the platform: for each minute, or each hour
of a longer or older time, with requests, how many came per second, the median, 95th and 99th
percentile of how long the app took to answer them in milliseconds, and the shares that failed
and that the app refused as the client's error (4xx); then, for each page and each outside service
the app calls, its requests, 95th percentile and failed share. A latency that was not timed, as of
a live connection, shows as `—`. It reads the app as `aicoded logs` does, with your sign-in, and
holds nothing about who used the app; see [telemetry](telemetry.md) for what the platform records.

- `--env` is `preview` or `production`, `production` by default.
- `--since` and `--until` bound the time read, as `aicoded logs` takes them; by default it reads
  the hour up to now. The platform keeps health by the minute for 14 days, read so for a day at
  most, and by the hour for 90 days; a time outside them, empty or in the future, is E-PUB-022.
- `--json` prints the health as the platform answers it: `step_seconds`, `series` (`at`,
  `per_second`, `p50_ms`, `p95_ms` and `p99_ms`, null when none was timed, `failed_share` and
  `client_4xx_share`), `targets` (`kind`, `route` for a page and `outbound` for an outside
  service, `target`, `requests`, `p95_ms`, 0 when none was timed, and `failed_share`) and
  `not_recorded`.
- It refuses as `aicoded logs` does, and an app In your own cloud with E-REL-011: health is not
  available there yet. Every read is written to the platform's audit log.

```text
Health of rooms in production from 2026-10-24 09:00 to 10:00 UTC, by the minute:
time              requests/s  p50 ms  p95 ms  p99 ms  failed  client errors (4xx)
2026-10-24 09:12  2.50        12.0    80.3    140.0   1.3%    3.0%
2026-10-24 09:13  0.50        —       —       —       0.0%    0.0%
Steps without requests are left out.

kind             target           requests  p95 ms  failed
page             /rooms/{id}      150       80.3    1.3%
outside service  api.example.com  4         —       25.0%

3 requests were not recorded.
```

## The control socket

One `aicoded dev` runs per workspace. It serves a control socket, `control.sock` with mode 600,
in the workspace's private state folder under `~/.local/state/aicoded`. `aicoded dev status`,
`restart` and `stop`, `aicoded what-broke`, `aicoded mail`, `aicoded logs --env dev`,
`aicoded traces --env dev` and a second `aicoded dev` talk to the running one through it, for the
folder or a folder above it; with none running, the commands fail with E-DEV-022. The second
`aicoded dev` refuses (E-DEV-012) and
prints the login link of the running one's dev UI, and an `aicoded` of another version gets
E-DEV-013. A file there that is not a socket (E-DEV-016), or a path too long for a Unix socket
(E-DEV-017), stops `aicoded dev`.

## Installing aicoded

`go install aicoded.dev/framework/cmd/aicoded@latest` installs the released `aicoded`, or
`@<version>` that version, from v0.11.0 on; `aicoded init` writes that framework version into a
new app's `go.mod`. The aicoded.cloud MCP names the version the platform builds, and your AI
assistant installs that one; `aicoded version` prints the version installed, or `(devel)` for one
built from a checkout. `aicoded` sends its version with every request to the platform, which
refuses one older than it accepts with E-CLI-011, whose message names the command that installs
the current one. `make install`, in a framework checkout, installs `aicoded` from it, with the
path of the checkout built in for `aicoded init`.

## See also

- [aicoded dev](dev.md): running the apps.
- [The aicoded.cloud MCP](remote-mcp.md): the tools your AI assistant uses next to these
  commands.
- [Connect your AI assistant](assistant-setup.md): adding the aicoded.cloud MCP to Claude Code,
  Codex and Cursor.
- [Publishing](publishing.md): sending an app to the platform, and reading the outcome.
- [Telemetry](telemetry.md): what the logs and traces hold, and what the platform records about each request.
- [The error catalogue](../errors/README.md): every code with its page.
