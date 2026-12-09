# The aicoded.cloud MCP: the tools for your AI assistant

The aicoded.cloud MCP, at `https://api.aicoded.cloud/mcp`, is where your AI assistant starts. It
signs you in, lists the organisations where you are a builder and your apps there, gives the steps
to start an app with the exact `aicoded` version the platform builds, signs that `aicoded` in with
a one-time code, follows and asks for releases, runs previews, reads logs, traces and health on
the platform, and serves these docs. Everything that needs the files on your computer runs with
the `aicoded` CLI in the assistant's own shell. No tool runs a shell command or takes a file path.

## Connecting

Add the server to your assistant once, as [connect your AI assistant](assistant-setup.md) shows
for Claude Code, Codex and Cursor, or in the Claude desktop app as a connector on its Plugins
page, which its Code tab uses. The assistant then signs you in through your browser: Google,
Microsoft, or your company's SSO by your organisation's name, then a consent page that names the
assistant and the organisations it will act in. One sign-in reaches every organisation where you
are a builder; each tool that acts in one names it in its `org` argument.

A connector added on the Claude desktop app's Plugins page belongs to your Claude account, not to
one computer. Claude's servers keep its sign-in and call the MCP for you, so the consent page names
"Claude" from claude.ai and returns to `https://claude.ai`. The connector then appears in every
Claude app you sign in to: in the desktop app's Code tab the assistant also has a shell and works
with `aicoded` as below; in a Claude chat, on the web or on your phone, it has no shell, so only
the MCP's tools work there, such as `orgs`, `apps`, `release_status`, `release`, previews, logs
and `howto`. To stop it, disconnect or remove the connector on the Plugins page.

What the assistant can do through it is what you can do as a builder: create apps, ask for their
release, run their previews, read their logs, traces and health, and sign in your `aicoded` CLI.
It never deploys to production by itself, approves an approval card, runs SQL, reads secret
values or reaches an organisation where you are not a builder. Whether a release goes live at
once or waits for an approver is decided by the platform, against the app's app type.

## Choosing an organisation

- `orgs` lists the organisations where you are a builder now. Being a viewer of an app, or
  signing in to the console, is not enough.
- With one organisation, the assistant uses it. With several, it asks you which one, and never
  guesses.
- `orgs` marks with `new: true` an organisation in which you have never acted. The assistant names
  it to you before it uses it: an organisation can list your company's domain without your asking.
- For an app that exists, the organisation is the one its `.aicoded/platform.json` names, which
  `aicoded init --org` and `aicoded org` write and which is committed with the app. The `aicoded`
  commands in its folder use it too.
- An `org` you have no access to, or that does not exist, is E-MCP-001, with the same text in both
  cases. A refusal never names another organisation, its apps or its people.

## The tools

| Tool | Arguments | What it does |
|---|---|---|
| `orgs` | none | your organisations: `slug`, `name`, `create`, whether you may create apps there, and `new` |
| `apps` | `org` | the apps you own there that are not archived: `name`, `live_version`, the id of the publish that is live, `latest_publish` with its `id` and `state`, and `preview` with its `address` and `ends` |
| `app_create` | `org`, `name` | checks the name (E-MCP-005), that you may create apps there, that no one else owns an app of that name (E-MCP-004), and that your own app of that name is not archived (E-PUB-006), then returns the steps to start the app: what your computer needs, the `go install` command of the exact `aicoded` version, the sign-in of the CLI, and `aicoded init --org <org> <name>`. It records nothing: the app appears on the platform at its first publish |
| `cli_login` | `org`, `challenge` | a one-time `code` that signs `aicoded` in to the organisation, the `command` `aicoded login --code <code>`, and `expires_in`, 60 seconds; see [signing the CLI in](#signing-the-cli-in) |
| `release_status` | `org`, `publish` | shows a publish, as `aicoded status --json` does: its status (`queued`, `running`, `passed`, `failed`, `refused` or `error`), its steps, its problems with their code, `file:line` and fix, its notes, which do not stop a publish, the decision on releasing it in `release`, with the address of a live release in `release.url`, and `next`, what to do for a publish held for preview or one that replaced another |
| `release` | `org`, `publish` | asks for the release of a publish held for preview, as `aicoded release --no-wait` does, only when you ask; the platform decides again against the app type, and the publish goes live by itself, waits for an approver, or is not released, with the reason |
| `preview_start` | `org`, `publish` | runs a publish that passed as its app's preview, as `aicoded preview <id>` does, and returns its address and when it expires |
| `preview_end` | `org`, `app` | ends the app's preview, as `aicoded preview end` does, which deletes its data |
| `logs` | `org`, `app`, `env`, `since`, `until`, `level`, `trace_id`, `limit` | the newest log lines of the app, as `aicoded logs` reads them |
| `traces` | `org`, `app`, `env`, `since`, `until`, `errors_only`, `limit` | the newest traces of the app, from its newest 1000 spans |
| `trace` | `org`, `app`, `env`, `trace_id`, `since`, `until` | the app's spans of one trace, in start order; it looks in the hour before `until` (by default the last hour) unless `since` says otherwise |
| `health` | `org`, `app`, `env`, `since`, `until` | the app's health: `step_seconds`; `series`, only the steps that had requests, each with its requests per second, median, 95th and 99th percentile latency in ms (null when none was timed), and the shares that failed and that were the client's error; `targets`, each with its `kind`, `page` or `outside service`, its requests, `p95_ms` (null when none was timed) and failed share; and `not_recorded` |
| `howto` | `topic`, optional | a page of these docs, or, with no topic, the overview and the list of every page |

- `env` is `preview` or `production`. `since` and `until` take a time in RFC 3339 or a while ago,
  such as `30m`, `6h` or `2d`, as `aicoded logs` does. With no `since`, a read covers the hour
  before `until` (by default the last hour), so a trace id from older logs needs a `since` that
  reaches back to them. `logs`, `traces` and `trace` read only apps you own: any other app is
  E-MCP-008. Otherwise they refuse what `aicoded logs` refuses (E-PUB-015 to E-PUB-018, E-PUB-020
  and E-PUB-021); an answer holds at most 4 MiB (E-PUB-020).
- Production logs hold what the app logged while people used it, which can be personal data. The
  app's `AGENTS.md` tells the assistant to read them only when you ask, such as to find why a
  published app fails. `health` holds nothing about who used the app.
- `release`, `preview_start` and `preview_end` change what runs on the platform. The server's
  instructions say to call `release` only when you ask. `release_status`'s `next` says to start
  the preview of a held publish; the app's `AGENTS.md` says to start or end a preview otherwise
  only when you ask, and to invite no one to it: you pick who sees it, in the console.
- `release_status` only reads the platform. The draft of schema changes that a publish carried,
  `.aicoded/migration.sql`, is deleted on your computer once the publish passed by
  `aicoded publish` when it waits, by `aicoded status <id>` in the app's folder, or by the next
  `aicoded publish`; see [schema changes](schema-changes.md).
- Every tool that names an app acts only on the apps you own in that organisation and their
  publishes. Any other app is E-MCP-008, whether or not it exists.

Every error has a code, a one-line fix and a docs link, as the CLI's do:

```text
E-MCP-001: you have no access to an organisation with that name
  fix: call orgs and use a slug it lists; ask your administrator if yours is missing
  docs: https://aicoded.dev/docs/errors/E-MCP-001
```

The tool's structured answer holds the same as `code`, `message`, `fix` and `docs`.

## Signing the CLI in

The `aicoded` CLI on your computer needs its own sign-in to publish and to read the platform. The
assistant gets it from the MCP, with no second browser sign-in, in one go:

1. `aicoded login --begin --org <organisation>` keeps a secret on this computer for 10 minutes,
   in `aicoded`'s config folder, with the organisation, and prints the challenge, never the
   secret, and the organisation to give `cli_login`. In an app folder whose
   `.aicoded/platform.json` names the organisation, `--org` can be left out; elsewhere that is
   E-CLI-014.
2. `cli_login` with that `org` and that `challenge` returns a one-time code.
3. `aicoded login --code <code>`, run at once: the code works once, for 60 seconds, and only for
   the organisation `--begin` named. It prints `Signed in to <organisation> as <email>.`

The code is useless without the secret, which never leaves your computer, so a code that shows up
in a transcript or a log signs no one in. A code that someone else got for your challenge, with
their own sign-in in another organisation, does not sign your CLI in there: `aicoded login --code`
names the organisation `--begin` kept, and the platform and `aicoded` both refuse a code given for
another one. The platform uses a code up at its first try, whether or not it signs in, and
refuses an expired, used or unknown code, or one made for another challenge or organisation, with
E-CLI-013: run `aicoded login --begin --org <organisation>` again and ask for a new code.
`cli_login` checks again, at that moment, that you are a builder in the organisation, and gives at
most 10 codes an hour (E-MCP-003). The sign-in it makes is the one a browser sign-in would give
you, in that one organisation, and ends with the assistant's sign-in.

`aicoded login --org <organisation>` signs in in the browser, or with `--device` on a computer
without one, for people who work without an assistant; see [the tools](tools.md).

## The version

The platform builds apps with the framework versions it knows, and names one of them, the version
it is built with, as the current one: X below.

- Every `howto` answer starts with `Docs of aicoded <X>.`: the docs describe that version only.
- `app_create` names the command that installs it,
  `go install aicoded.dev/framework/cmd/aicoded@<X>`. The assistant runs it when `aicoded version`
  fails or prints another version, and `aicoded init` then writes X into the new app's `go.mod`.
- An app whose `go.mod` requires an older framework version is upgraded before you change it:
  with `aicoded` X installed, run `go get aicoded.dev/framework@<X>` and `go mod tidy` in its
  folder, run `aicoded check` and fix what it lists, and commit. `howto changelog` lists what
  changed. A publish of a framework version the platform no longer builds fails with E-GATE-007,
  which `release_status` shows.
- An `aicoded` older than the platform accepts, or one built from a checkout with no version, is
  refused with E-CLI-011, whose message names the `go install` command of X. Its sign-ins are
  kept, and work again once the newer `aicoded` is installed.

## The docs

`howto` serves the pages that `aicoded explain` prints offline:

- with no topic, the overview, then every page of the docs with its summary and every error code
  with its title;
- with a topic, its text: a guide such as `guides/forms`, a task recipe such as
  `tasks/add-form`, `changelog`, or an error code such as `E-DEV-001`.

They are also the MCP resources `aicoded://docs/<path>` for the guides and the task recipes,
such as `aicoded://docs/guides/forms`, `aicoded://errors/<CODE>` for the error pages, and
`aicoded://changelog` for the [changelog for AI assistants](../changelog-agents.md). An unknown
topic is E-CLI-001.

## The loop

The server's instructions tell the assistant:

1. Start with `orgs`; with several organisations, ask you which one to use. Before using an
   organisation marked new, name it to you.
2. A new app starts with `app_create`. An existing folder's organisation is in its
   `.aicoded/platform.json`.
3. Sign the CLI in with `aicoded login --begin --org <org>`, then `cli_login` with the same
   `org`, then `aicoded login --code`, in one go: the code lives 60 seconds.
4. Local work runs with the `aicoded` CLI: `check`, `dev`, `what-broke`, `publish`.
5. Call `release` only when you ask.
6. Read `howto` before writing code.

`app_create` adds the steps of a new app: install `aicoded` if `aicoded version` is missing or not
X, sign the CLI in, and run `aicoded init --org <org> <name>`, which also writes the app's
`AGENTS.md`. That file, the rules for AI assistants in every app, adds:

- run `aicoded check` after every change; run the apps with `aicoded dev --detach`, read their
  state with `aicoded dev status`, restart one with `aicoded dev restart <app>`, and read what
  went wrong with `aicoded what-broke`, `aicoded logs --env dev`, `aicoded traces --env dev` and
  `aicoded mail list <app>`; see [the tools](tools.md) and [aicoded dev](dev.md);
- publish only when you ask, after committing everything, with `aicoded publish`, which sends the
  commit, waits for the outcome and starts the app's preview; follow a publish with
  `aicoded status <id>` or `release_status`, tell you the outcome and the preview's address, and
  fix problems as those of `aicoded check`;
- only when you ask: release a publish, publish straight to production with `--release`, start or
  end a preview, and read production logs; invite no one; a new publish replaces one waiting for
  approval;
- never open, print or copy `dev.yaml`, `credentials.json` or any other file of `aicoded`'s config
  folder, as they hold passwords and keys: `aicoded describe` tells which local values and
  personas are set, and `aicoded whoami` the organisations and the sign-ins.

The rules are in the app's folder, so an assistant that works outside one has only the server's
instructions. Whatever the assistant reads in production logs, it should never copy anywhere
else: see [find why a published app fails](../tasks/find-why-a-published-app-fails.md).

## The codes

- E-MCP-001: an organisation you have no access to, or that does not exist.
- E-MCP-002: more than 120 tool calls in a minute, more than 10 new sessions of one sign-in in a
  minute, or more than 20 open sessions of one sign-in.
- E-MCP-003: more than 10 sign-in codes in an hour.
- E-MCP-004 and E-MCP-005: an app name that someone else owns, or that is not an app name.
- E-MCP-006: a refusal of the platform that has no code of its own.
- E-MCP-007: an argument that is not valid.
- E-MCP-008: an app you do not own, or that does not exist.
- E-CLI-011 and E-CLI-013: an `aicoded` the platform no longer accepts, and a sign-in code that is
  not valid.
- E-GATE-007: an app on a framework version the platform does not build.

A tool that reads the platform shows the platform's own codes too, such as E-PUB-006 for an
archived app or E-REL-037 for the release of a publish that is not held.

## The local MCP

`aicoded mcp`, the MCP server that was built into `aicoded` and served one folder over standard
input and output, is gone: it fails with E-CLI-012. Connect your assistant to
`https://api.aicoded.cloud/mcp` instead, and let it run the `aicoded` CLI in its shell.

## See also

- [Connect your AI assistant](assistant-setup.md): adding the server to Claude Code, the Claude
  desktop app, Codex and Cursor.
- [Tools](tools.md): the `aicoded` commands the assistant runs in its shell.
- [Publishing](publishing.md): what a publish sends, and its outcome.
- [aicoded dev](dev.md): running the apps on your computer.
