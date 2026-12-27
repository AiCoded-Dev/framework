# E-MAN-036: invalid visitor role

`roles` under `visitors` in the permission list (`aicoded.yaml`) names the visitor roles, which the app may give to its visitors. A name starts with a lower-case letter, has only lower-case letters, digits and dashes, at most 63 of them, and is listed once; there are at most 20. `public` and `visitor` are reserved.

A visitor role is never a role of the company login, so it may not have the name of a `group:` in `audience.internal` or of a role in any `require`.

```yaml
visitors:
  login: aicoded
  roles: [premium]
```

See [the permission list](../guides/permission-list.md).

**Fix:** name each visitor role once, in lower-case letters, digits and dashes, such as `premium`: not `public` or `visitor`, no group or role of your employees, and at most 20
