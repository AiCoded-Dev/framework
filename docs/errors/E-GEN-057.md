# E-GEN-057: a public page below a rule that is not public

The template says `role="public"`, but a template above it on the path from `pages/` has an
`<ssr:access>` with another rule, such as `role="staff"` or `role="*"`. Every rule on the path
applies, so only people that rule admits could open the page, and nobody who is not signed in
ever could. A page is public only when its own rule and every rule above it are
`role="public"`; templates above it with no `<ssr:access>` are allowed. A public layout may sit
above pages that are not public, such as a public site layout above an admin area, but not the
other way round.

```text
pages/index.html          <ssr:access role="public"/>   a public layout
pages/events/index.html   <ssr:access role="public"/>   a public page
pages/admin/index.html    <ssr:access role="staff"/>    only staff, below the public layout
```

The error is at the public page's `<ssr:access>` and names the nearest template above it whose
rule is not public. See [access](../guides/access.md).

**Fix:** move every `<ssr:access>` that is not `role="public"` from above the public page down to
the pages that need it, or move the public page out from below it
