# E-MAN-029: a public audience with no page for the public

The permission list (`aicoded.yaml`) says `public: true` under `audience`, but no entry of the `access` section is a public page or a visitors' page, so no page of the app is open to anyone outside the company. A page is public when its `<ssr:access>` has `role="public"`; `aicoded generate` then writes `public: true` in its entry. A visitors' page has `role="visitor"`, and its entry `visitor: required`.

The sitemap, `/sitemap.xml`, is public too, but it is not a page: it only lists the public pages
for search engines. An app whose only open entry is the sitemap gets this error.

See [access](../guides/access.md).

**Fix:** remove `public` from `audience`, or open a page with `<ssr:access role="public">` or `<ssr:access role="visitor">` and run `aicoded generate`
