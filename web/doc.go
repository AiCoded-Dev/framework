// Package web serves an app's pages. Pages are templates under pages/, and aicoded generate
// turns them into code that uses this package for routing, access rules, forms, live values and
// page calls. App code uses the rest: the [Request] and [ResponseWriter] its hooks get, the
// errors that end a request, and [SafeHTML].
//
// Each page has a data provider, DP in its dataprovider.go. For a request, the hooks of the
// pages on the path run root first, in this order: the access rules of <ssr:access>, then every
// Guard, then, on a post, the check of the form's token, and then Init<Form>, Process<Form>
// (only for the posted form, and only when all its fields are valid) and Data of the layouts on
// the path and of the page itself. A live connection and a page call pass the same access rules
// and Guards first.
//
// A page whose <ssr:access> says role="public", with every rule above it public too, is open to
// anyone on the internet. It is served with no viewer, even to an employee who is signed in, and
// takes a form post or a live connection only when the runner marked it as coming from the
// app's own site; there is no form token.
//
// A page whose rule, or a rule above it, says role="visitor" is only for a visitor signed in through
// visitor login, never for an employee, and answers 401 to anyone else. A public page with
// visitor="optional" is open to anyone and learns who the visitor is when one is signed in. Both
// have no viewer, and need the runner's mark as a public page does; a signed-in visitor's form also
// carries a token bound to that visitor. Every other page is an employees' page: it answers 401 to a
// request with no viewer.
//
// A hook ends a request with [NotFound], [Forbidden], [Error] or [Redirect]. Only the message of
// an [Error] reaches the viewer. Any other error answers 500 "Something went wrong." and is
// logged, with its text under aicoded dev in environment `dev` and only its kinds and codes
// anywhere else. [Redirect] goes only to a path on this site (E-WEB-002). Init<Form>,
// Process<Form> and Data may also answer with a file that the browser saves: [Download]. The
// browser gets the framework's own page for an error, or the app's page in the folder errorpage/,
// whose Data and template get the [Failure].
//
// {{ }} in a template escapes a value for where it lands: text, an attribute or a URL. {{$ }}
// writes markup as it is and takes only a [SafeHTML], made with [HTMLConst], [EscapeHTML] or
// [JoinHTML]. Every response carries a strict Content-Security-Policy and the other security
// headers, and a form posted from another site or without its token is refused with 403.
//
// A browser or another cache may keep a public page as the ETag and Cache-Control that its hooks
// set say, unless it has visitor="optional". Every other page, and every error, redirect, answer
// to a post and answer that sets a cookie, is no-store.
//
// Read more in the guides docs/guides/web-api.md, docs/guides/request-pipeline.md,
// docs/guides/routing.md, docs/guides/access.md and docs/guides/caching.md, which aicoded explain
// and the aicoded.cloud MCP's howto print as guides/web-api, guides/request-pipeline,
// guides/routing, guides/access and guides/caching.
package web
