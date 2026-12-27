# App types: what needs approval and what does not

Security approves what a kind of app may do, not each app's code. It does that with app types:
an app type says who its apps may serve, the outside data they may read, where their mail may
go and which outside services they may call. When a publish passes the security checks, the
platform compares the app's permission list with its app type and decides whether the release is
*Pre-approved*, *Needs approval* or *Not allowed*. This guide covers app types, that decision,
public pages, the group map, the source registry, and what `aicoded publish` shows.

Your organisation's security admin defines its app types and its source registry, and its admin
its group map, in the console; every change has a change record.

## App types

`class` in `aicoded.yaml` names the app's type. An app without `class` is an *Internal tool*,
`internal-tool`, which every organisation has. Every organisation also has *Public site*,
`public-site`, for apps with public pages:

| The app type allows | Internal tool | Public site |
|---|---|---|
| Who uses it, `audience.internal` | anyone in the company: `everyone` and every group | the same, for the pages that are not public |
| Public pages, `audience.public` | no | yes, once the organisation allows them |
| Data, the highest class of an outside source in `data` | `internal` | none: no outside source |
| Mail, `email.to_domains` | the company's own domains: those its people sign in with, and its verified mail domains | the company's own domains |
| Outside services, `egress` | none | none |

Visitor login, `visitors` in the permission list, needs an app type that allows public pages, such
as *Public site*, and is allowed by it: a type has no setting of its own for it.

The approval cards of a *Public site* go to the organisation's security admins.

Your security admin may define other types, such as `finance`, with other limits, and may change
the Internal tool for your organisation. A `class` that your organisation has no type of fails the
publish (E-REL-019), and the problem lists the types it has. An AI assistant leaves `class` out
unless you or your administrator name a type.

## The decision

When a publish passes, `aicoded publish` and `aicoded status` show one of these before the status
line:

- **Pre-approved.** The permission list stays within the app type, and nothing else needs an
  approver. Once its owner asks for its release, after the preview it is held for or at once with
  `aicoded publish --release`, the platform releases it on its own, with no one to ask:

  ```text
    Pre-approved by app type internal-tool: going live.
  ```

  The line then says `live` once the new version serves.

- **Needs approval.** The permission list asks for more than the app type allows, or the release
  holds a change that always needs an approver. Each reason is a line with its code:

  ```text
    Needs approval:
      E-GATE-041: mail to partner.example, which the app type internal-tool does not allow
    An approver must approve it before it goes live.
  ```

  Once its owner asks for its release, an approver sees an approval card in the console that
  lists only what is new compared with the app type, and approves or declines it: the app type's
  `approvers` group, or the security admins when the type names none, and never the publish's
  builder or the person who asked for its release. An approved release goes live; a
  declined one never does, and `aicoded status` shows who declined it and why. The reasons are
  notes of the step `decision` too, each with its fix.

- **Not allowed.** Some things no app may do, whatever its type: an audience that lists no one,
  and health, HR or payment card data. `aicoded check` refuses them in the permission list
  (E-MAN-024), and the source registry can mark a source so (E-REL-021). An app with public pages
  that lets outside people sign in, reads an outside source, calls or serves other apps, or mails
  a domain outside the organisation's own is *Not allowed* too
  ([E-REL-045](../errors/E-REL-045.md)).

A publish that passes but is not released says `Not released:` and why, such as a newer publish
of the app that came after it, or what the platform does not run yet, such as scheduled jobs
(E-REL-017). One whose release did not go live where the app runs says `Release failed:` and why.

### What always needs approval

Whatever the app type allows, a release needs approval when:

- people outside the company may use the app (E-GATE-043). For now no release with an
  `audience.external` goes live (E-REL-004);
- its schema changes hold a destructive one (E-GATE-044, E-MIG-003);
- data from the app's database, files, inbox or secrets reaches mail in a way the live version
  did not have (E-GATE-045, E-DATA-001);
- a page is open to more people than in the live version (E-GATE-046): its roles are not among
  those it had, it loses its `Guard`, or it becomes `shared` or public. A new page is not;
- a page becomes open to anyone on the internet ([E-GATE-051](../errors/E-GATE-051.md)): every
  public page that is not public in the live version, a new one included, has its own reason, and
  the approval card lists them, such as
  "Open to anyone on the internet: /signup, /prices". A page that stops being public, or is
  removed, is not;
- visitor login is new or its `login` changed, a visitor role is new, a visitors' page is new or
  opens to more visitors, a public page begins to recognise visitors, or a page moves between
  employees and visitors ([E-GATE-054](../errors/E-GATE-054.md) to
  [E-GATE-058](../errors/E-GATE-058.md), and E-GATE-046 for a page open to more visitors). The
  approval card says how visitors sign in and lists the pages. Removing visitor login does not need
  approval;
- a key that `egress` binds to an outside service is new, or goes to its host in another way than
  in the live version (E-GATE-048): the approval card shows which key goes to which service;
- a function of `rpc/` is open to more callers than in the live version (E-GATE-047): a new app
  in `caller=`, a first `role=` or `apps=true`, or a `role=` that admits more viewers. A new
  function is not. For now no app that serves calls is released (E-REL-007).

### What the app type decides

Each of these is *Pre-approved* within the app type, and needs approval beyond it:

- an entry of `audience.internal` the type does not allow (E-GATE-039);
- an outside source whose class in the source registry is above the type's highest one
  (E-GATE-040), or that has no class there yet (E-GATE-049);
- a domain in `email.to_domains` the type does not allow (E-GATE-041);
- a host in `egress` the type does not allow (E-GATE-042).

To stay *Pre-approved*, keep the permission list within the app type, or ask your security admin
for an app type that fits the app.

### When things change before the release

The platform decides again when it releases, since the app type, the group map or the live version
may have changed since the publish passed. A release that was *Pre-approved* and now needs
approval waits, and `aicoded status` shows the new reasons. A newer publish of the app replaces
an older one that has not gone live yet.

A rollback releases an earlier publish again, decided against the app type as it is now. One past
a destructive schema change that ran is refused (E-MIG-007).

## Public pages

A public page is open to anyone on the internet; see [access](access.md). Security keeps control
of them in three ways:

- **Public pages allowed.** Each organisation has this switch, off until a security admin turns
  it on in the console; each change has a change record. While it is off, a release, a release
  request or a preview of an app with public pages is refused, and no approval overrides it
  ([E-REL-042](../errors/E-REL-042.md)). Turning it off closes every public page of the
  organisation at once: they answer 403 ([E-RUN-019](../errors/E-RUN-019.md)), and their live
  connections close. A copy that a visitor's browser or another cache kept lasts as long as the
  app allowed ([caching](caching.md)). Turning it back on opens those of the live releases again.
- **The app type.** Only an app type that allows public pages, such as *Public site*, lets an app
  have them; a release of an app with public pages whose type does not is refused, whatever an
  approver says ([E-REL-043](../errors/E-REL-043.md)). Such a type also sets the limits the runner
  holds every app of the type to. The
  *Public site* limits are, per client address, 120 requests and 10 form posts a minute, 4 live
  connections and 60 live messages a minute and 1 MiB per request; per app, 1000 public form
  posts, 500 mails, 1000 calls to outside services, 200 file writes and 500 MiB written an hour,
  and 10 MiB per file. Your security admin may change them. What goes over a limit is refused
  ([E-RUN-022](../errors/E-RUN-022.md)), and puts a notice on the app's page in the console, at
  most once an hour for each limit; the app's mail stops when it reaches its mail limit, until its
  owner resumes it in the console ([E-MAIL-015](../errors/E-MAIL-015.md)).
- **An approval card for every new public page**, as above, and for every new visitors' page.

Visitors' pages and visitor login stand under the same control. Turning *Public pages allowed* off,
or an app type that no longer allows public pages, closes them with the public pages. The limits of
the app type hold for visitors too, signed in or not, and count by client address as on a public
page. Visitor login works Hosted by us, and not yet In your own cloud, where a release that has it
is refused ([E-REL-051](../errors/E-REL-051.md)).

The platform also refuses a release with public pages built with a framework older than v0.16.0
([E-REL-044](../errors/E-REL-044.md)), or on a server whose runner is too old for them
([E-REL-041](../errors/E-REL-041.md)). A runner that has lost contact with the platform for more
than 5 minutes closes the public pages it serves until it is back (E-RUN-019), so a longer outage
of the platform takes public pages offline, In your own cloud too.

## The group map

People sign in with the company login, whose groups the app never sees. The group map gives
names to them: each name stands for a group of the company login or, in an organisation of
invited people, for a list of them. The app uses only these names:

- `group:<name>` in `audience.internal` is the people of the group map's `<name>`;
- a role in an access rule, `role="hr"`, is membership of the group map's `hr`;
- `everyone` is every person of the organisation, and needs no name.

A group or a role that the group map does not have fails the publish (E-REL-020), and the problem
lists the names it has. On the platform, `auth.Viewer(ctx)` gives the names the viewer is in, of
those the app uses, as both `Roles` and `Groups`. They are checked again every 15 minutes: a
viewer who left a group loses its role, and one who left the app's audience is signed out of it
and sees E-RUN-006.

## The source registry

A data class is known only for data that exists before the app: outside sources, which security
labels. The source registry lets your security admin set the class of each outside source an
app reads, such as `connector:crm`, in the console; `classes` in `data` decide nothing
(E-MAN-026). For an outside source:

- a registry class above the app type's highest one needs approval (E-GATE-040);
- no registry class yet needs approval too (E-GATE-049), until your security admin sets one.

No target provides connectors yet, so a publish whose permission list names one fails when the
platform decides on its release (E-REL-040).

The app's own database and file stores hold what people type into them, so they have no class:
they are protected by who may open the app and each page, and by where data may leave it. For
any source, the app's own included, `health`, `hr` or `card` in the registry is *Not allowed*
(E-REL-021): the app is never released.

## The codes

- E-REL-019, E-REL-020 and E-REL-021: a publish that fails when it is decided, and a release
  that is refused for the same reason.
- E-REL-040: a publish whose permission list names a connector, which no target provides yet.
- E-GATE-039 to E-GATE-049, E-GATE-051, E-GATE-052 and E-GATE-054 to E-GATE-058: the reasons a
  release needs approval, as notes, which do not stop a publish.
- E-REL-041 to E-REL-045: a release of an app with public pages that the platform refuses, and
  no approval overrides.
- E-RUN-019 to E-RUN-022 and E-MAIL-015: a public page that is closed, a request from another
  site or with no visitor's address, a limit of the app type, and the app's mail stopped at its
  limit.
- E-MAN-024: what is *Not allowed* in any permission list.
- E-RUN-006: the page of a viewer outside the app's audience.

## See also

- [The permission list](permission-list.md): every section of `aicoded.yaml`.
- [Publishing](publishing.md): what a publish checks and how to read its outcome.
- [Access](access.md): access rules, roles and Guards.
- [Schema changes](schema-changes.md): destructive changes and why they need approval.
