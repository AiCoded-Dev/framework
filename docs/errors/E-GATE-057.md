# E-GATE-057: a visitors' page became an employees' page

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and
`aicoded publish` lists it under `Needs approval:` as
`page <path> opens to employees, and no longer to visitors`. In the version that runs now the page
is a visitors' page, `<ssr:access role="visitor">`, and in this publish its rules admit people who
sign in with the company login. Employees and visitors are different people, so neither page is
narrower than the other: employees who could not open the page now can. Whatever the app type
allows, such a change always needs an approver. The other way round, an employees' page that opens to
visitors, is [E-GATE-056](E-GATE-056.md). See [access](../guides/access.md) and
[app types](../guides/app-types.md).

```html
<!-- pages/requests/index.html: it was role="visitor" -->
<ssr:access role="workshop"/>
```

**Fix:** an approver sees the page on the approval card; to stay Pre-approved, keep role="visitor" on the page and make another page for employees
