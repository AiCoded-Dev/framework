# E-GEN-062: rules for visitors and for employees on one path

The template says `role="visitor"` and a template above it on the path from `pages/` has a rule
for employees, such as `role="staff"` or `role="*"`, or the other way round. Every rule on the
path applies, and a visitor is never signed in as an employee, so nobody could open the page.
Only `role="public"` and `role="visitor"` may stand above a visitors' page, and only
`role="public"` and rules for employees above an employees' page. Templates above with no
`<ssr:access>` are allowed.

```text
pages/index.html           <ssr:access role="public"/>    a public layout
pages/account/index.html   <ssr:access role="visitor"/>   visitors' pages from here down
pages/admin/index.html     <ssr:access role="staff"/>     employees' pages from here down
```

A page with no rule of its own below `role="visitor"` is a visitors' page.

The error is at the lower template's `<ssr:access>` and names both templates. If `visitor` is a
role of your employees, give it another name, in its `<ssr:access>` and in the company login: the
name is reserved. See [access](../guides/access.md).

**Fix:** keep visitors' pages and employees' pages in separate folders, with only `role="public"`
above both; rename an employee role called `visitor`
