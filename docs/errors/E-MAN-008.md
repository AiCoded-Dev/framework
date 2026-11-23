# E-MAN-008: invalid data class

A data source in the permission list (`aicoded.yaml`) names a class that is not one of the four: `public`, `internal`, `confidential` and `personal`, written in lower case. Classes in the permission list are optional and decide nothing: your security admin sets the class of each outside source in the console, so `aicoded check` notes every `classes` it finds (E-MAN-026). The classes `health`, `hr` and `card` are not allowed at all (E-MAN-024). With `aicoded.dev/framework` older than v0.14.0 in `go.mod`, update the framework first, or keep `classes`: the delivery pipeline checks the app with the framework version in its `go.mod`, which still refuses a data source without classes with this error.

```yaml
data:
  - source: sqldb
    classes: [secret]              # wrong: not a class
  - source: filestore:invoices     # right: no classes
```

See [the permission list](../guides/permission-list.md).

**Fix:** remove classes from the source, or use public, internal, confidential or personal
