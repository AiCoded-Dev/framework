# E-REL-040: a connector that no target provides

The app's permission list names a connector, `connector:<name>`, in `data`, and no target the platform runs apps on provides connectors yet. The runner could not give the app what the list asks for, so the platform refuses the release, and a preview, before anything runs; the version that runs now keeps running. A publish held for preview is refused when its release is asked for, so it never gets an approval card. The message names each connector, as `crm (connector:crm)`. See [the permission list](../guides/permission-list.md).

```yaml
data:
  - source: sqldb
  - source: connector:crm          # refused: no target provides connectors yet
```

**Fix:** remove the connector from data in aicoded.yaml, commit, and publish again
