# E-RUN-031: visitor role missing

A visitors' page may ask for a visitor role, with `visitor-role` in its `<ssr:access>` rule. The
visitor who opened this one is signed in, but has none of the roles the rule names, so they get this
page, with status 403, and the request does not reach the app. Signing in again changes nothing: a
visitor has only the roles the app gave them.

An employee gives a role on an employees' page of the app, which calls `auth.SetVisitorRoles`. When
a role is taken away, the visitor's live pages close, and a page that needs the role answers with
this one.

`aicoded dev` shows this page too. There, `/_aicoded/visitor/login` has a test visitor for each role
in `visitors.roles`.

**Fix:** give the visitor the role on an employees' page of the app, which calls auth.SetVisitorRoles; in aicoded dev, you can also sign in as the test visitor with that role at /_aicoded/visitor/login
