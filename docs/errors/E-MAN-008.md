# E-MAN-008: invalid data class

A data source in the permission list (`aicoded.yaml`) names a class that is not one of the four: `public`, `internal`, `confidential` and `personal`, written in lower case. Classes in the permission list are optional and decide nothing: your security admin sets the class of each outside source in the console, so `aicoded check` notes every `classes` it finds (E-MAN-026). The classes `health`, `hr` and `card` are not allowed at all (E-MAN-024).

An app whose `go.mod` requires `aicoded.dev/framework` older than v0.14.0 still needs classes on every data source: the delivery pipeline checks it with that framework, so `aicoded check` reports a data source without classes with this error too, fixed by `classes: [internal]` on the source or by updating the framework to v0.14.0 or newer.

```yaml
data:
  - source: sqldb
    classes: [secret]              # wrong: not a class
  - source: filestore:invoices     # right: no classes
```

See [the permission list](../guides/permission-list.md).

**Fix:** remove classes from the source, or use public, internal, confidential or personal; on a framework older than v0.14.0, add classes: [internal] to the source, or update aicoded.dev/framework to v0.14.0 or newer
