# App types: what needs approval and what does not

Security approves what a kind of app may do, not each app's code. It does that with app types:
an app type says who its apps may serve, the outside data they may read, where their mail may
go and which outside services they may call. When a publish passes the security checks, the
platform compares the app's permission list with its app type and decides whether the release is
*Pre-approved*, *Needs approval* or *Not allowed*. This guide covers app types, that decision,
the group map, the source registry, and what `aicoded publish` shows.

Your organisation's security admin defines its app types and its source registry, and its admin
its group map, in the console; every change has a change record.

## App types

`class` in `aicoded.yaml` names the app's type. An app without `class` is an *Internal tool*,
`internal-tool`, which every organisation has:

| The app type allows | Internal tool |
|---|---|
| Who uses it, `audience.internal` | anyone in the company: `everyone` and every group |
| Data, the highest class of an outside source in `data` | `internal` |
| Mail, `email.to_domains` | the company's own domains: those its people sign in with, and its verified mail domains |
| Outside services, `egress` | none |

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
  (E-MAN-024), and the source registry can mark a source so (E-REL-021).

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
  those it had, it loses its `Guard`, or it becomes `shared`. A new page is not;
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
- E-GATE-039 to E-GATE-049: the reasons a release needs approval, as notes, which do not stop a
  publish.
- E-MAN-024: what is *Not allowed* in any permission list.
- E-RUN-006: the page of a viewer outside the app's audience.

## See also

- [The permission list](permission-list.md): every section of `aicoded.yaml`.
- [Publishing](publishing.md): what a publish checks and how to read its outcome.
- [Access](access.md): access rules, roles and Guards.
- [Schema changes](schema-changes.md): destructive changes and why they need approval.
