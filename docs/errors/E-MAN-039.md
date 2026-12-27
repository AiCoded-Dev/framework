# E-MAN-039: a page for visitors that the visitors section does not cover

An entry of the `access` section of the permission list (`aicoded.yaml`) has `visitor`, but there is no `visitors` section, so no visitor could sign in. Or its `visitor_roles` names a role that `roles` under `visitors` does not declare. The problem is at the entry's path.

```yaml
visitors:
  login: aicoded
  roles: [premium]                 # every role that visitor_roles names
```

`visitor` is a reserved role name: `<ssr:access role="visitor"/>` opens a page to anyone who signs in as a visitor. An app that named a role of its employees `visitor` now gets this error. Keep such a page for employees: give the role another name, in its `<ssr:access>` and in the company login, and run `aicoded generate`.

See [the permission list](../guides/permission-list.md).

**Fix:** if `visitor` is a role of your employees, rename it in `<ssr:access>` and in the company login, as the name is now reserved, and run `aicoded generate`; if the page is meant for visitors, add `visitors: {login: aicoded}`; for a visitor role that is not declared, add it to `roles` under `visitors`, or correct its name in `<ssr:access>` and run `aicoded generate`
