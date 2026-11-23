# E-REL-040: a connector that no target provides

The app's permission list names a connector, `connector:<name>`, in `data`, and no target the platform runs apps on provides connectors yet. The runner could not give the app what the list asks for, so a publish whose list names one fails when the platform decides on its release, at the end of the delivery pipeline: it gets no preview and no approval card. A release or preview of an older publish that names one is refused before anything runs, and the version that runs now keeps running. The message names each connector, as `crm (connector:crm)`. See [the permission list](../guides/permission-list.md).

```yaml
data:
  - source: sqldb
  - source: connector:crm          # refused: no target provides connectors yet
```

**Fix:** remove the connector from data in aicoded.yaml, commit, and publish again
