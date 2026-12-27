# E-MAN-037: visitor login in an app that is not public

The permission list (`aicoded.yaml`) has a `visitors` section, but `audience` does not say `public: true`. Anyone on the internet can sign in and become a visitor, so an app has visitor login only when its audience says that it is open to anyone.

```yaml
audience:
  public: true
visitors:
  login: aicoded
```

See [the permission list](../guides/permission-list.md).

**Fix:** add `public: true` under `audience` if anyone on the internet may become a visitor, or remove `visitors`
