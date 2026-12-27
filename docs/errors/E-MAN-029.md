# E-MAN-029: a public audience with no public page

The permission list (`aicoded.yaml`) says `public: true` under `audience`, but no entry of the `access` section is a public page, so no page of the app is open to anyone on the internet. A page is public when its `<ssr:access>` has `role="public"`; `aicoded generate` then writes `public: true` in its entry. A visitors' page, whose entry has `visitor: required`, counts too.

The sitemap, `/sitemap.xml`, is public too, but it is not a page: it only lists the public pages
for search engines. An app whose only public entry is the sitemap gets this error.

See [access](../guides/access.md).

**Fix:** remove `public` from `audience`, or make a page public with `<ssr:access role="public">` and run `aicoded generate`
