# E-RUN-020: cross-site request to a public or visitors' page

Public pages and visitors' pages take a form post, any other request that is not a GET or HEAD, and
a live connection only from the app's own site, so that another site cannot make a visitor's browser
send a form or hold a live connection in the visitor's name. The browser says where a request comes
from: the runner takes it when it has exactly one `Sec-Fetch-Site` header that is `same-origin`, or,
with no `Sec-Fetch-Site`, exactly one `Origin` header that is the app's own address,
`https://<the app's host>`. Anything else, and a request with neither header, gets this page, with
status 403, and does not reach the app. `aicoded dev` checks the same, with
`http://<app>.localhost:<port>` as the app's own address.

In an app with public pages, a path that matches no page is treated as a public page: a post to it
from the app's own site gets 404, and any other gets this page.

A browser sends these headers by itself on a form or a script of the app's own page. A tool that
posts to one of these pages, such as a test, must send one of them.

See [the request pipeline](../guides/request-pipeline.md) and [a public form](../tasks/public-form.md).

**Fix:** send the form or open the live connection from a page of the app itself; a tool must send Sec-Fetch-Site: same-origin, or an Origin of the app's own address
