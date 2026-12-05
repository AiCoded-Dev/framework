# E-MAN-029: a public audience with no public page

The permission list (`aicoded.yaml`) says `public: true` under `audience`, but no entry of the `access` section is public, so nothing in the app is open to anyone on the internet. A page is public when its `<ssr:access>` has `role="public"`; `aicoded generate` then writes `public: true` in its entry.

See [access](../guides/access.md).

**Fix:** remove `public` from `audience`, or make a page public with `<ssr:access role="public">` and run `aicoded generate`
