# Error catalogue

Every error the framework, the generator, the CLI or a runner reports on purpose has a code
`E-<AREA>-<NNN>`, a one-line fix and a page here named after the code.

| Area | Reported by |
|---|---|
| GEN | generator and templates |
| WEB | web runtime |
| RPC | calls between apps: the generator, `aicoded rpc add`, the runner and the called app |
| MAN | aicoded.yaml |
| RUN | app↔runner protocol, what a runner refuses to serve, a runner's copy of an app's data files into its file store, and a runner's enrolment and connection to the platform |
| DEV | `aicoded dev`, its control socket and its dev UI, the commands that reach it (`aicoded dev status`, `restart` and `stop`, `what-broke`, `mail`, and `logs` and `traces` with `--env dev`), and the apps of a workspace in `aicoded check` and `aicoded describe` |
| CHK | `aicoded check` and the Go build it runs, also in `aicoded dev` |
| LINT | the rules for app code that `aicoded check` applies after `go vet`, listed in [the rules guide](../guides/rules.md) |
| CLI | `aicoded init`, `aicoded explain`, `aicoded login`, `logout` and `whoami`, the sign-in and the version of `aicoded` that the platform's commands use, and the `howto` tool of the aicoded.cloud MCP |
| PUB | `aicoded publish`, `aicoded status`, `aicoded release`, `aicoded preview`, `aicoded logs`, `traces` and `health`, the app's uploads with `aicoded files`, the app's organisation they use, and the tools of the aicoded.cloud MCP that read a publish or an app |
| MCP | the tools of the aicoded.cloud MCP, at `https://api.aicoded.cloud/mcp` |
| GATE | the security checks of the platform's delivery pipeline, in the problems and notes of a publish |
| REL | the platform's release of a publish to production, the approval of an approval card in the console, and an app's preview |
| DATA | notes on where the app's data goes, in `aicoded check` and the delivery pipeline: they never stop a check or a publish |
| MIG | schema changes: the draft `.aicoded/migration.sql` in `aicoded check`, `aicoded dev` and the delivery pipeline, and the migrations applied to a database |
| SQL | the app's database connection (mysql.sock) |
| FILE | file stores, and the app's data files in `.aicoded/files.json` |
| MAIL | mail rules, the mailbox where a target keeps none, the messages a runner takes at once, a preview's messages, received messages and folders a runner cannot read, a company mail relay a runner cannot sign in to, and the operator's mail domains |
| OUT | the requests an app sends to outside services with `outbound.Client()`, which the runner checks against `egress` |
| LOGIN | company login, which signs people in to the apps of their organisation |
| ORG | the platform operator's deletion of an organisation, and the removal of an organisation's domain |

Calls between apps use these codes:

- E-RPC-001 to E-RPC-004: the functions in `rpc/`.
- E-RPC-005: snapshot files.
- E-RPC-006 and E-RPC-007: `aicoded rpc add` and the generated clients.
- E-RPC-008 to E-RPC-012: a call the runner or the called app refuses.
- E-RPC-013: a held snapshot that the called app broke.
- E-RPC-014: a file in the folder of a generated client.
- E-RPC-015: a call to or from an app with public pages, also in the request of a visitor.

Workspaces use these codes:

- E-DEV-010: two apps with one name in a workspace, in `aicoded dev`, `aicoded check`,
  `aicoded describe`, `aicoded generate` or `aicoded rpc add`.
- E-DEV-015: an app whose `app:` line changed while `aicoded dev` runs.
- E-DEV-016 and E-DEV-017: a control socket that `aicoded dev` cannot make, because something
  else is at its path or the path is too long.
- E-DEV-018 and E-DEV-019: the dev UI's token file, and a request to the dev UI from a browser
  that did not log in.
- E-DEV-022: `aicoded dev status`, `restart` or `stop`, `aicoded what-broke`, `aicoded mail`, or
  `aicoded logs` or `traces` with `--env dev`, in a folder no `aicoded dev` runs for.

The permission list uses these codes for what its fields may hold:

- E-MAN-008: a data class other than `public`, `internal`, `confidential` and `personal`.
- E-MAN-024: a permission list that is *Not allowed* whatever the app type: an audience that
  lists no one, or a data source with the class `health`, `hr` or `card`.
- E-MAN-025: a key bound to a host in `egress` with a secret that is not declared, a bad header
  or a bad prefix.
- E-MAN-026: a note on a data source that lists `classes`, which decide nothing: the security
  admin sets the class of each outside source in the console. It never stops `aicoded check`.
- E-MAN-027 to E-MAN-032: public pages: a public access entry with other rules, a public page
  without `public: true` under `audience`, that audience with no public or visitors' page, with
  `external`, with a `connector:` source, or with calls between apps.
- E-MAN-033: an app with public pages and a page that is not public, with no one under
  `internal` in `audience`.
- E-MAN-034: a host in `domains` that is not a lower-case host name, is local or of the
  platform, is listed twice, or is one more than 10 in its list.

Public pages use these generator codes:

- E-GEN-056: `role="public"` with another role, `guard="true"` or `shared="true"`.
- E-GEN-057: `role="public"` below a template whose rule is not public.

Visitors' pages use these generator codes:

- E-GEN-061: `visitor` with another role, or `visitor-role` or `visitor="optional"` where it means
  nothing.
- E-GEN-062: a rule for visitors and a rule for employees on one path.
- E-GEN-063: `visitor="optional"` on a layout with pages below it.

E-LINT-016 refuses a visitor's `Email` that is compared, passed to a call or looked up in a map
where `EmailVerified` is not checked.

Downloads, root files and the app's error page use these codes:

- E-WEB-008 to E-WEB-010: `web.Download` with a name that is not a file name, with more than
  32 MiB, or returned where a page cannot answer with a file.
- E-WEB-011: the app's error page in `errorpage/` that failed or took longer than 2 seconds.
- E-GEN-058: a `pages/robots.txt` or `pages/favicon.ico` that cannot be served.
- E-GEN-059: what only a page can have, such as a form or an access rule, on the error page.
- E-LINT-015: an import in `errorpage/` that reaches the app's data.

Search engines and sharing use these codes:

- E-WEB-012: `web.AbsURL` with a path that is not a path on this site, or a request whose host is
  not a host name.
- E-WEB-013: a sitemap entry that is not a public page, a language tag that is not one, or more
  than 1,000 images on a page.
- E-WEB-014: a sitemap of more than 50,000 pages or 52,428,800 bytes.
- E-GEN-060: a `Sitemap` method with another signature, of a data provider other than the root
  page's, or in an app with no root page.

Signing in to the platform uses these codes:

- E-CLI-004: no sign-in to the platform, or one that has ended.
- E-CLI-005: an address in `AICODED_PLATFORM` that is not valid.
- E-CLI-006: a sign-in that the platform refused.
- E-CLI-007: a credentials file or folder that others can read.
- E-CLI-008: a sign-in that was not finished in time.
- E-CLI-009: a sign-in that the platform could not refresh right now.
- E-CLI-010: a platform older than this `aicoded`, which does not hold publishes for their
  owner's preview.
- E-CLI-011: an `aicoded` older than the platform accepts.
- E-CLI-012: `aicoded mcp`, the local MCP that is gone.
- E-CLI-013: a one-time sign-in code that is not valid or was given for another organisation,
  or `aicoded login --code` without a current `aicoded login --begin --org <organisation>`.
- E-CLI-014: `aicoded login`, `login --begin` or `logout` without `--org`, in a folder with no
  `.aicoded/platform.json`.
- E-CLI-015: `aicoded dev` or the tests of `aicoded check` on a system where `aicoded` cannot
  keep its inherited files from the apps: not Linux or macOS, or Linux without `/proc`.

The aicoded.cloud MCP uses these codes:

- E-MCP-001: an organisation you have no access to, or that does not exist.
- E-MCP-002 and E-MCP-003: more than 120 tool calls in a minute, and more than 10 sign-in codes
  in an hour.
- E-MCP-004 and E-MCP-005: for `app_create`, an app name that someone else owns, and a name that
  is not an app name.
- E-MCP-006: a refusal of the platform that has no code of its own.
- E-MCP-007: an argument that is not valid.
- E-MCP-008: an app you do not own, or that does not exist.

Publishing uses these codes:

- E-PUB-001 to E-PUB-004 and E-PUB-012: a commit that `aicoded publish` refuses before it sends
  anything: not the top level of a git repository with a commit, changes not committed, an
  `--app` of another name, problems that `aicoded check` found, and git missing or too old.
- E-PUB-005 to E-PUB-010: a publish that the platform refuses: another builder's app, an
  archived app, a commit already published, too many new apps, a bundle too large, and a bundle
  not as claimed.
- E-PUB-011 and E-PUB-014: a publish that ended in `error` or `refused`.
- E-PUB-013: a publish id that the platform does not know in your organisation.
- E-PUB-015 to E-PUB-021: a read of an app's logs and traces on the platform, with
  `aicoded logs`, `aicoded traces` or their tools in the aicoded.cloud MCP, that it refuses: a range over
  7 days, over 1000 rows, a value that is not valid, a store that cannot be read right now, an app
  that is not on the platform, an answer too large, and rows that cannot be read. A read of its
  health with `aicoded health` or the `health` tool is refused with E-PUB-017 to E-PUB-021 the same
  way.
- E-PUB-022: a read of an app's health or usage, with `aicoded health`, its tool or the console,
  over a time range that the platform keeps none for.
- E-PUB-023 to E-PUB-027: the organisation whose sign-in a command for an app uses, chosen from
  `--org`, the app's `.aicoded/platform.json` and the sign-ins kept: no sign-in to it, several
  sign-ins and nothing to choose by, an `--org` other than the file's, a file that names another
  platform, and a file that is not valid.
- E-PUB-028 to E-PUB-033: the app's uploads with `aicoded files put`, `ls` and `drop`, and a
  publish of data files: uploads over 10 GiB, an upload that does not match, a data file that is
  not uploaded, uploads not available where the organisation's apps run, an upload still in use,
  and a name that held other data in an earlier publish.
- E-GATE-001 to E-GATE-008: `go.mod`, `go.sum` and the modules an app uses.
- E-GATE-009 and E-GATE-010: the files of the commit.
- E-GATE-011 and E-GATE-027: the commit's permission list, which must name the app and be
  readable.
- E-GATE-012 and E-GATE-028: a step that ran out of time, memory or disk, and tests that stopped
  the checks.
- E-GATE-000: a finding of a check that has no code of its own.
- E-GATE-013 to E-GATE-017: what staticcheck, gosec, errcheck, bodyclose and sqlclosecheck find.
- E-GATE-018 and E-GATE-019: a secret in the commit, in the draft of schema changes the publish
  carried, or in its history.
- E-GATE-020: a critical known weakness that the app calls.
- E-GATE-021 to E-GATE-025 are notes, which do not stop a publish: known weaknesses that the app
  calls but that are not critical or are in the Go standard library, known weaknesses that the app
  does not call, licences, capabilities reached without a building block, and directives that
  silence a check.
- E-GATE-026: a `godebug` setting in `go.mod`, a `//go:debug` comment in a Go file, or a `go`
  line older than the Go of the delivery pipeline, which change Go's security defaults.
- E-GATE-029 to E-GATE-037: what the simulated attacks find in the running app: a page that
  answers a request without a valid session, or lets in a viewer without the role its access
  rule names; another viewer who saw or changed a record through a guarded page; a guarded page
  of which the attacks reached no record; what someone entered, served as markup or found in the
  app's log or telemetry; an app that did not start or stopped; and more log or telemetry than
  the checks read.
- E-GATE-038 is a note, which does not stop a publish: a page the simulated attacks did not
  reach.
- E-GATE-039 to E-GATE-049 are notes, which do not stop a publish, that say why its release
  *Needs approval*: an audience group, an outside source's data class, a mail domain or an
  outside service that the app type does not allow, people outside the company, a destructive
  schema change, data that reaches mail in a new way, a page open to more people than before, a
  function of `rpc/` open to more callers than before, a key bound to an outside service that is
  new or changed, and an outside source that has no class in the source registry yet.
- E-GATE-051 is a note of the same kind: a page open to anyone on the internet that is not
  public in the version that runs now.
- E-GATE-052 is a note of the same kind: an address in `domains` that the version that runs now
  does not list in the same list.
- E-GATE-053 is a note, which does not stop a publish: a secret in a commit of an earlier publish
  that a rewritten history no longer holds.
- E-GATE-054 to E-GATE-058 are notes, which do not stop a publish, that say why the release of an
  app with visitor login *Needs approval*: visitor login added or changed, a new visitor role, a
  page that became a visitors' page, a visitors' page that became an employees' page, and a public
  page that begins to recognise visitors.

Schema changes use these codes:

- E-MIG-001: a draft too large, not UTF-8, with no statement, not a file in the app's folder,
  committed to git, or sent with a publish that has not ended.
- E-MIG-002: a statement that a schema change may not hold, such as one that changes data, an
  executable comment, `DELIMITER` or a name with a database in front.
- E-MIG-003: a note on a destructive statement, such as `DROP TABLE` or `ALTER TABLE … DROP
  COLUMN`: the release needs an approval, and the app stops briefly while it is applied.
- E-MIG-004: migrations that differ from those the database ran, and on the platform a release
  of a publish whose schema changes were rejected after a step failed on production data, or a
  publish made on top of the schema changes of a publish whose approval card was declined.
- E-MIG-005: a step that failed while it was applied; on the platform, the schema changes after
  a step that MySQL refused on production data are rejected, and a step that could not finish is
  tried again with the next release.
- E-MIG-006: a draft while the permission list declares no `sqldb`.
- E-MIG-007: a rollback to a release before a destructive schema change that ran in production.

E-LINT-013 refuses a schema change in app code, which goes in the draft, and SQL in app code that
names `aicoded_migrations`, the platform's journal of migrations.

Notes on where data goes, which never stop a check or a publish, use these codes:

- E-DATA-001: data from the app's database, its files, its inbox or a secret that a call of
  `mailer.Send` may send.
- E-DATA-002: no longer reported; it noted a data class that the permission list added.

Releasing uses these codes, each a release that the platform refuses before anything runs:

- E-REL-001: a publish that did not pass the delivery pipeline, has no built app, or has a
  permission list that the platform cannot read; and a rollback to a release that never went live
  or is live already.
- E-REL-002: an organisation that the platform's operator has not placed on a server.
- E-REL-003: an app built with a framework older than v0.6.0.
- E-REL-004, E-REL-007 and E-REL-017: what the platform does not run yet: people outside the
  company, calls between apps, schedules, and outside services of an app built with a framework
  older than v0.10.0.
- E-REL-005: secrets where the target of the organisation's server does not keep them.
- E-REL-006, E-REL-008 and E-REL-013: an `email.from` address in a domain that the organisation
  has not verified, or, In your own cloud, whose records SES has not found yet, that another app of
  the organisation has, or of which the hosting makes no mailbox.
- E-REL-014: an `email.from` other than the address the app sends from already.
- E-REL-010: an app that has a release pending already.
- E-REL-011: a building block that the target of the organisation's server does not offer, or,
  In your own cloud, more file stores or mail domains than one app's role there holds, or a read
  of an app's traces, usage or health, which are not available there yet.
- E-REL-033 to E-REL-036: a target In your own cloud that the platform cannot sign in to, whose
  guest zone is not installed as the platform needs it, whose database provisioner refused, or
  where a mail domain has another MAIL FROM domain than `bounce.<domain>`.
- E-REL-018: an app whose resources were made at another target than the one of its organisation's
  server.
- E-REL-012: an app whose name, or whose organisation's slug, cannot be a label of its host.
- E-REL-015: an app that the platform's operator archived.
- E-REL-019 to E-REL-021: an app type that the organisation does not have, a group or a role
  that its group map does not have, and a data source that its source registry marks *Not
  allowed*. Each also fails a publish when the platform decides on its release.
- E-REL-022: a setting or a secret that the permission list declares and that has no value set
  in the console.
- E-REL-023: a release or a rollback that *Needs approval*, asked for by the platform's operator.
- E-REL-040: a permission list that names a connector, which no target provides yet; a publish
  with one fails when the platform decides on its release, and a preview is refused the same way.
- E-REL-041: a release that needs a newer runner: one with visitor login, on a server whose runner
  is older than v0.27.0, with data files, on one older than v0.23.0, with addresses in `domains`, on
  one older than v0.19.0, with public pages, on one older than v0.18.0, or with a data source without
  `classes`, on one older than v0.16.0; or a runner that has not said its version. A preview is refused the same way.
- E-REL-042 and E-REL-043: public pages that the organisation does not allow, while its *Public
  pages allowed* is off, or that the app type does not allow. Each also fails a publish when the
  platform decides on its release, and refuses a preview the same way.
- E-REL-044: public pages of an app built with a framework older than v0.16.0; a preview is
  refused the same way.
- E-REL-045: public pages together with people outside the company, outside data, calls between
  apps or mail to a domain outside the organisation's own: *Not allowed*. It also fails a publish
  when the platform decides on its release.
- E-REL-046 and E-REL-047: an address in `domains` that is not under a domain the organisation
  verified, or whose domain lost its TXT record, and one that another app uses or that is still
  being freed. Each also fails a publish when the platform decides on its release.
- E-REL-048: In your own cloud, more custom addresses than the load balancer has room for.
- E-REL-049: an address that another customer of Hosted by us holds.
- E-REL-050: a data file of the publish whose upload is no longer in the app's uploads; a
  rollback and a preview are refused the same way.
- E-REL-051 to E-REL-054: visitor login In your own cloud, which does not offer it yet;
  `login: [google]` whose keys are not entered in the console; visitor login of an app built with a
  framework older than v0.26.0; and `login: aicoded` where the platform's operator has not set it
  up. A preview is refused the same way. E-REL-051 also fails a publish when the platform decides on
  its release. E-REL-052 is also a note, of `aicoded check` and on a publish that passed, which
  stops neither.

Approving an approval card in the console uses these codes, each an approval that the platform
refuses, so that nothing is released. The card still waits, unless E-REL-026 refuses it because
it was approved or declined already:

- E-REL-024: an approver who built the publish.
- E-REL-025: an approver who signed in more than five minutes ago.
- E-REL-026: a card that changed since the approver opened it: a newer publish, another
  permission list, built app or decision, or a card already approved or declined.
- E-REL-027: a person who is not in the app type's approver group.

Starting a preview with `aicoded preview` or the aicoded.cloud MCP's `preview_start` uses these codes, each a
start that the platform refuses, so that a preview that runs keeps its version:

- E-REL-029: a publish that has not passed its checks, or whose approval card was declined.
- E-REL-030: a setting or a secret that the permission list declares and that has no value set
  for the preview in the console.

Asking for the release of a publish held for its owner's preview, with `aicoded release`, the
aicoded.cloud MCP's `release` or the console, uses these codes, each a request that the platform refuses, so
that nothing is released:

- E-REL-037: a publish that is not held for its owner's preview, as one published with
  `--release` or one that has not passed its checks, or a request by the platform's operator, for
  a held publish or one that was held and whose release was never asked for.
  Anyone else but the app's owner is refused with E-PUB-005, or in the console with 403.
- E-REL-038: a publish superseded by a newer publish of the app.

E-REL-039 is a note on a held publish, for an `aicoded` older than v0.13.0, which does not know
the held state.

E-REL-031 refuses the app's owner a sixth person to see the app's preview, in the console.

E-REL-032 refuses a release or a preview that the platform could not sign, so that nothing is
released.

E-REL-009 refuses the operator's purge of a publish that a live or pending release, or the app's
running preview, runs.

E-REL-016 refuses the operator's renaming or archiving of an app that has a release live or
pending: such an app keeps its name and stays active until releases can be stopped.

E-REL-028 refuses the operator's setting or deleting a secret of an app of another organisation:
the app's owner or a security admin sets it in the console.

The operator's deletion of an organisation with `admin orgs delete` uses these codes:

- E-ORG-001 to E-ORG-004 and E-ORG-006: a deletion refused before anything changed: the
  operator's own organisation, an organisation In your own cloud, a confirmation that is not the
  slug, an organisation whose release, preview change or other deletion is under way, and a slug
  that no organisation has.
- E-ORG-005: a step that failed after the organisation was closed; it stays closed, and the same
  command run again resumes the deletion.

E-ORG-007 refuses the removal of an organisation's domain, by an admin in the console or by the
platform's operator, while apps list addresses under it.

E-FILE-003 refuses an app's list, or removal, of a folder of a file store that holds more than the
runner lists of files and folders directly in it: 10 000 entries In your own cloud, a listing of
4 MiB Hosted by us.

E-FILE-004 refuses a pin file, `.aicoded/files.json`, that breaks one of its rules or limits; the
message names which. E-FILE-005 refuses `aicoded files put` of a store and name that the pin file
pins to other content.

E-MAIL-009 refuses the operator's adding or verifying a mail domain of an organisation that has no
target to register it at: one placed on no server, or whose server's target the platform cannot
reach.

E-MAIL-010 refuses, on the platform, a message with a new idempotency key while 10 000 of the app's
messages are being sent, and, In your own cloud, a read of a message that waited until its call's
deadline while two of the mailbox's messages were being read.

E-MAIL-011 refuses, in a preview on the platform, a message over 1 MiB: a preview sends no mail,
and keeps each message for the app's owner to read in the console.

E-MAIL-012 refuses, In your own cloud, an app's read of a received message the runner cannot hand
it: one over 10 MiB, or one that is not a message it can read. The message stays in the mailbox,
listed with its id and size, so the app can move or delete it.

E-MAIL-013 refuses, In your own cloud, an app's list of a mail folder of more than 20 000 messages:
the runner lists the newest 10 000 of a folder, and reads at most 20 000 to find them.

E-MAIL-014 refuses, In your own cloud, an app's message while the runner cannot read the sign-in of
the company's mail relay, which then sends every app's mail, or for a few seconds after the relay
refused it or refused AUTH PLAIN: nothing was sent, and the message can be sent again later with the
same idempotency key.

E-MAIL-015 refuses a message of an app with public pages while its mail is stopped: from the message
that would go over the app type's mails per hour until the app's owner resumes its mail, and while
the runner has not heard from the platform.

E-RUN-005 refuses an app's call to a building block the runner does not provide; none on the
platform today.

E-RUN-006 is the page a runner shows to a signed-in person whom the app's audience does not name,
and the page the platform shows at an app's preview to a person the preview does not admit.

E-RUN-009 is the reason a runner reports for a release whose grants it cannot tell the resources
of: a grant of a kind it does not know, or two of one kind.

E-RUN-011 refuses, on the platform, an app's read of a declared secret that has no value where the
app runs.

E-RUN-012 refuses, on the platform, an app's read of a secret past the runner's bound of its reads:
100 at once, then 20 a second, and 8 under way at once.

E-RUN-014 refuses the start of an app built with a framework older than v0.10.0 whose permission
list declares `egress`, and E-RUN-015 an app's read of a secret that `egress` binds to a host.

E-RUN-016 and E-RUN-017 are the reasons a runner reports for a release or a preview it refuses to
start: one with no signature of the platform, or one that does not match it, and one signed
earlier than the newest this server has served for the app in that environment.

E-RUN-013 is the page a runner shows, with status 503, for an app whose new version did not start
after a destructive schema change, which the earlier version cannot run on.

E-RUN-007, E-RUN-008 and E-RUN-010 are what the platform answers a server's runner that enrols or
connects: a refused enrolment token or certificate request, a runner certificate that is missing,
expired, revoked or of another server, and a runner of another protocol version.
E-RUN-018 is what it answers the runner of a server In your own cloud that enrols with its EC2
instance's role, and is refused.

E-RUN-019, E-RUN-020 and E-RUN-021 are the pages a runner shows, with status 403, on a public page:
while the app's public pages are closed, for a form post or live connection that does not come from
the app's own site, and for a request that reached the runner without the visitor's address.
`aicoded dev` answers E-RUN-020 too.

E-RUN-022 is the page a runner shows, with status 429 or 413, to a visitor of a public page over
one of the limits of the app's type, and what an app with public pages gets for a call to an
outside service or a file write over them.

E-RUN-023 is what a runner and `aicoded dev` log for a cookie an app sets whose name does not start
with `__Host-`, which they drop.

E-RUN-024, E-RUN-025 and E-RUN-026 are the reasons a runner reports for a release or a preview
whose data files it could not copy into the app's file store: a store that holds other content
under a data file's name, uploads that returned other bytes than the file's sha256, and an upload
that is gone.

E-RUN-027, E-RUN-028 and E-RUN-029 refuse an app's change of a visitor's roles: one that no
employee's request asks for, a visitor role the app does not declare, and a visitor with no account.

E-RUN-030 refuses the start of an app built with a framework older than v0.26.0 whose permission
list declares `visitors`.

E-RUN-031 is the page a runner and `aicoded dev` show, with status 403, to a signed-in visitor
without the visitor role that a visitors' page asks for.

E-RUN-032, E-RUN-033 and E-RUN-034 are the pages for a visitor who cannot sign in to a site: its
visitor login is closed, the outside provider refused the site's keys, or the visitor's account is
blocked.

E-LOGIN-001 refuses to sign a person in to an app when the sign-in provider gives them an issuer or
a subject of more than 255 characters, or an identity of more than 512 bytes joined.

`aicoded explain <CODE>` prints the page.

Retired codes are never reused:

- E-GEN-044 refused a page with pages below it and no `<ssr:content/>`. Such a page is now a gate: its access rule and `Guard` cover the pages below it, which are not shown inside it.
