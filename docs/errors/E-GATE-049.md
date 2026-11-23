# E-GATE-049: an outside source with no class

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and `aicoded publish` lists it under `Needs approval:`. The app reads an outside source, such as a connector, that has no class of data in the source registry yet. Only security knows what an outside source holds, and `classes` in `data` decide nothing (E-MAN-026), so a source nobody has classed is never taken as *Pre-approved*, even when the app's live version reads it already. The app's own database and file stores have no class and never give this note. No target provides connectors yet, so for now a publish whose permission list names one fails when the platform decides on its release (E-REL-040). See [app types](../guides/app-types.md).

```yaml
data:
  - source: connector:crm          # no class in the source registry yet
```

**Fix:** an approver sees the outside source with no class on the approval card; to stay Pre-approved, ask your security admin to set its class in the console
