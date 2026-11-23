# E-GATE-040: an outside source above the app type's class

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and `aicoded publish` lists it under `Needs approval:`. The app reads an outside source, such as a connector, whose class of data, as your security admin set it in the source registry, is above the highest one its app type allows. The classes go from the least sensitive to the most: `public`, `internal`, `confidential` and `personal`; the Internal tool allows up to `internal`. Only the registry's class counts: `classes` in `data` decide nothing (E-MAN-026). The app's own database and file stores have no class and never give this note; before platform v0.16.0 they could give it too, so older change records and approval cards may show it for them. No target provides connectors yet, so for now a publish whose permission list names one fails when the platform decides on its release (E-REL-040). See [app types](../guides/app-types.md).

```yaml
data:
  - source: connector:crm          # the source registry says personal, above internal
```

**Fix:** an approver sees the outside source and its class on the approval card; to stay Pre-approved, read only outside sources the app type allows, or ask your security admin for an app type that allows the class
