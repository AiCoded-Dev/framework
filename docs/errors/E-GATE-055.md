# E-GATE-055: a new visitor role

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and
`aicoded publish` lists it under `Needs approval:` as `the app can give visitors the role <role>`. A
role in `roles` under `visitors` of the permission list is not there in the version that runs now,
or the app was never live. The app itself decides which visitor gets a role, with
`auth.SetVisitorRoles` on an employees' page, so whatever the app type allows, an approver sees each
new role once. Each new role has a note of its own; a role removed gives none. See
[access](../guides/access.md) and [app types](../guides/app-types.md).

```yaml
visitors:
  login: aicoded
  roles: [premium]                 # new: the app can give it to a visitor
```

**Fix:** an approver sees each new visitor role on the approval card; once a release with the role has gone live, later releases that keep it stay Pre-approved
