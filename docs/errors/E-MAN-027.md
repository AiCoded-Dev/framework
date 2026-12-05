# E-MAN-027: a public access entry has other rules

An entry of the `access` section of the permission list (`aicoded.yaml`) has `public: true` and also `require`, `guard: true` or `shared: true`. A public page is open to anyone on the internet, so no role rule, `Guard` or sharing applies to it. `aicoded generate` writes the section from the pages' `<ssr:access>` and never writes both, so the section was edited by hand. The problem is at the entry's path.

See [access](../guides/access.md).

**Fix:** run `aicoded generate` and do not edit the `access` section by hand
