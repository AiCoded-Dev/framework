# E-MAN-024: not allowed

The permission list (`aicoded.yaml`) asks for something no app may do, whatever its app type: the release would be *Not allowed*, so `aicoded check`, the delivery pipeline and the runner refuse it. One of these is true:

- `audience` lists no one: it is left out, or it has no entry in `internal` or `external` and does not say `public: true`. Every app is used by someone who signs in, or has public pages open to anyone on the internet.
- A data source lists the class `health`, `hr` or `card` in `classes`: health, HR and payment card data stay out of apps. Leave `classes` out: they decide nothing (E-MAN-026).

```yaml
audience:
  internal: [everyone]             # every employee; or [group:<name>] for a group
data:
  - source: sqldb                  # no classes: never health, hr or card
```

See [the permission list](../guides/permission-list.md).

**Fix:** list who uses the app under `audience`, such as `internal: [everyone]`, or add `public: true` with a public page; remove the class `health`, `hr` or `card`, and the data it names, from the app.
