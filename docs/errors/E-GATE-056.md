# E-GATE-056: a new visitors' page

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and
`aicoded publish` lists it under `Needs approval:` as
`page <path> opens to visitors who signed in`, followed by `and have the role <role>` when the page
asks for a visitor role. The page is a visitors' page, `<ssr:access role="visitor">`, and is not one
in the version that runs now: it is new, it was for employees or public, or the app was never live.
Anyone on the internet who signs in to the site can become a visitor, so whatever the app type
allows, such a page always needs an approver. A page that was public has this note too, since the
site begins to recognise who opens it.

A visitors' page that later opens to more visitors, such as one that no longer asks for a role, is
[E-GATE-046](E-GATE-046.md). A visitors' page that stays as it was, asks for a role it did not ask
for before, or is removed gives no note. See [access](../guides/access.md) and
[app types](../guides/app-types.md).

```html
<!-- pages/requests/index.html: a new page for visitors who signed in -->
<ssr:access role="visitor"/>
```

**Fix:** an approver sees each new visitors' page on the approval card; once a release with the page has gone live, later releases that keep it as it is stay Pre-approved
