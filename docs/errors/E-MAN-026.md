# E-MAN-026: data classes in the permission list

This is a note: it never stops `aicoded check` or a publish. A data source in the permission list (`aicoded.yaml`) lists `classes`. They no longer decide anything: your security admin sets the class of each outside source, such as a connector, in the console, and the app's own database and file stores are protected by who may open the app and each page, and by where data may leave it. A class that is not one of `public`, `internal`, `confidential` and `personal` is still an error (E-MAN-008), and `health`, `hr` and `card` are still not allowed (E-MAN-024). `aicoded check` shows the note at the source's line. With `aicoded.dev/framework` older than v0.14.0 in `go.mod`, update the framework first, or keep `classes`: the delivery pipeline checks the app with the framework version in its `go.mod`, which still refuses a data source without classes (E-MAN-008).

```yaml
data:
  - source: sqldb
    classes: [internal]            # noted: remove this line
  - source: filestore:invoices     # right
```

See [the permission list](../guides/permission-list.md).

**Fix:** remove classes from the source once go.mod requires aicoded.dev/framework v0.14.0 or newer: your security admin sets the class of each outside source in the console
