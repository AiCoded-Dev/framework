# E-RUN-019: public pages closed

The page is one of the app's public pages, which anyone on the internet may open, but the runner
has them closed now, so it shows this page, with status 403, and passes nothing to the app. A
runner opens an app's public pages only while the platform says they are open: the organisation
allows public pages, the app's type allows them, and the app's permission list has them. It closes
them when a security admin turns public pages off for the organisation or takes them out of the app
type, and when the server has not reached the platform for 5 minutes; a live connection that a
visitor holds on a public page closes then too. Pages that are not public are not affected: people
of the company still sign in and use them, with the app's scripts and styles. A visitor sees only
that the page is not available right now, with this code.

A path that matches no page of the app is treated as a public page, so while the public pages are
closed it gets this page too. A copy of a page that a visitor's browser or another cache kept lasts as
long as the app allowed: an app that sets `max-age` on a public page accepts that. See
[caching](../guides/caching.md).

See [the request pipeline](../guides/request-pipeline.md) and [publishing](../guides/publishing.md).

**Fix:** ask your security admin to turn on public pages for the organisation and to allow them in the app's type; after the server lost the platform for a while, the pages open again once it is back
