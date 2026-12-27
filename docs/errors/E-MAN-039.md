# E-MAN-039: a page for visitors that the visitors section does not cover

An entry of the `access` section of the permission list (`aicoded.yaml`) has `visitor`, but there is no `visitors` section, so no visitor could sign in. Or its `visitor_roles` names a role that `roles` under `visitors` does not declare. The problem is at the entry's path.

```yaml
visitors:
  login: aicoded
  roles: [premium]                 # every role that visitor_roles names
```

`visitor` is a reserved role name: `<ssr:access role="visitor"/>` opens a page to anyone who signs in as a visitor. An app that named a role of its employees `visitor` now gets this error. Keep such a page for employees: give the role another name, in its `<ssr:access>` and in the company login, and run `aicoded generate`.

See [the permission list](../guides/permission-list.md).

**Fix:** for a page meant for visitors, add `visitors: {login: aicoded}`, or the missing role to
`roles` under `visitors`

If `visitor` is a role of your employees, give the role another name, in `<ssr:access>` and in the
company login, and run `aicoded generate`. If a visitor role is only misspelt, correct it in
`visitor-role` of `<ssr:access>` and run `aicoded generate`.
