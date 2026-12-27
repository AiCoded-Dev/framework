// Package auth tells who is viewing: the person the company login verified, whom the runner
// forwards with every request. An app has no login code and never sees a password.
//
// [Viewer] returns the viewer in every hook of a page, and in a function of the app's rpc/
// package, where it is the viewer on whose behalf the other app calls. It returns the zero
// [Identity], which has no roles, outside a request, such as in OnStart, in a call another
// app makes as itself, and on a public page, which anyone on the internet opens without signing
// in, even when the visitor is an employee who has.
//
// <ssr:access role="..."/> in the templates sets which pages a viewer may open, and the
// //ssr:access lines in rpc/ which functions they may call. Which records they may see is up to
// the app:
//
//   - Store the viewer's Subject, a stable id of at most 512 bytes, as a record's owner, in a
//     column that holds it whole and compares it exactly, such as VARCHAR(512) COLLATE
//     utf8mb4_0900_bin. Name is for showing only.
//   - Check Authenticated() before using Subject: the zero Identity's Subject is empty, and
//     matches every record that has no owner, such as one a visitor to a public page wrote.
//     Return when !viewer.Authenticated() before Subject goes into SQL, a call or a variable;
//     a comparison alone may allow with viewer.Authenticated() && viewer.Subject == owner, or
//     refuse with !viewer.Authenticated() || viewer.Subject != owner. aicoded check refuses a
//     use of Subject without it (E-LINT-014).
//   - Check ownership in the page's Guard, declared with guard="true": return web.Forbidden()
//     for a record the viewer may not see, or web.NotFound() only when even its existence must
//     stay hidden.
//   - A function of rpc/ that returns records checks the same rule again.
//
// [Visitor] returns the visitor who signed in to a site through visitor login. A visitor is anyone
// on the internet, never an employee: where Visitor returns one, Viewer returns the zero Identity,
// and where Viewer returns a viewer, Visitor returns the zero [SiteVisitor].
//
//   - Store the visitor's ID as a record's owner, and check Authenticated() before using it: the
//     zero SiteVisitor's ID is empty (E-LINT-014).
//   - Name and Email are for showing, and either may be empty. Check EmailVerified before using
//     Email for anything else: without it, the address may be someone else's (E-LINT-016).
//   - HasRole asks for a visitor role, which is never a role of an employee.
//   - [SetVisitorRoles] gives a visitor their roles, from an employees' page only. A visitor role
//     must never open data beyond the app's own.
//
// Read more in the guide docs/guides/access.md and the task docs/tasks/ownership-check.md, which
// aicoded explain and the aicoded.cloud MCP's howto print as guides/access and
// tasks/ownership-check.
package auth
