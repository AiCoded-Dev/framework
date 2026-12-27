# E-MAN-038: visitor login that no page uses

The permission list (`aicoded.yaml`) has a `visitors` section, but no entry of the `access` section has `visitor`: the app has no visitors' page, and no public page that recognises a signed-in visitor. `aicoded generate` writes `visitor: required` in the entry of a page whose `<ssr:access>` has `role="visitor"`, and `visitor: optional` in the entry of a public page that has `visitor="optional"`.

See [the permission list](../guides/permission-list.md).

**Fix:** remove `visitors`, or make a visitors' page with `<ssr:access role="visitor">` and run `aicoded generate`
