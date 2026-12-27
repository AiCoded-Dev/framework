# E-RUN-028: visitor role not declared

The app gave a visitor a role with `auth.SetVisitorRoles` that `roles` under `visitors` in the
permission list (`aicoded.yaml`) does not name, or the app declares no `visitors` at all. The
runner checks the permission list of the release that runs. No role changed, not even the declared
ones of the same call.

```yaml
visitors:
  login: aicoded
  roles: [premium]
```

A new visitor role needs an approval card when the app is released.

**Fix:** add the role to `roles` under `visitors` in `aicoded.yaml`, or correct its name in the call
