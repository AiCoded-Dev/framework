# E-MAN-028: a public page in an app that is not open to anyone

An entry of the `access` section of the permission list (`aicoded.yaml`) has `public: true`, a page open to anyone on the internet, but `audience` does not say `public: true`. An app has public pages only when its audience says so. The problem is at the entry's path.

```yaml
audience:
  public: true                     # anyone on the internet may open the public pages
```

See [access](../guides/access.md).

**Fix:** add `public: true` under `audience`, or give the page a role other than `public` in its `<ssr:access>` and run `aicoded generate`
