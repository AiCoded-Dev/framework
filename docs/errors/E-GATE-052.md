# E-GATE-052: a new address needs approval

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and `aicoded publish` lists it under `Needs approval:`, saying that address `<host>` is new; the security team approves each new address once. An address of the app, in `domains.production` or `domains.preview` of its permission list, is new when the version that runs now does not list it in the same list: the address is new, it moved between `production` and `preview`, or the app was never live. Whatever the app type allows, the first release with such an address needs an approver, and the approval card lists it. A release that keeps an address in its list, or removes one, gives no note. See [Your domain](../guides/permission-list.md).

```yaml
domains:
  production: [rooms.acme.example, www.rooms.acme.example]   # www.rooms.acme.example is new
```

**Fix:** nothing to fix: ask for the release, and the approval card lists the address
