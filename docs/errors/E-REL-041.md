# E-REL-041: a runner too old for data sources without classes

The app's permission list has a data source without `classes`, and the runner of the server the app runs on is older than v0.16.0, the first that takes such a list, or has not said its version. An older runner refuses such a list, so the platform does not start the release, or a preview, there; the version that runs now keeps running. The message names the server, and its runner's version when the runner reported a released one. A *Pre-approved* publish whose release was asked for waits, and goes live by itself once the runner is updated; meanwhile `aicoded status` shows it as `waiting to go live` with this message. `classes` decide nothing, so keeping them changes no decision: `aicoded check` notes each (E-MAN-026), and the note does not stop a publish.

```yaml
data:
  - source: sqldb
    classes: [internal]            # keep until the server's runner is v0.16.0 or newer
```

**Fix:** the platform's operator updates the runner of the server; until then keep classes in data
