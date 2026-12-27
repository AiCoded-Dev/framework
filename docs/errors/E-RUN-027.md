# E-RUN-027: visitor's roles changed without an employee's request

An app gives a visitor their roles with `auth.SetVisitorRoles`, and only while it serves an
employee who signed in through the company login. The call carries the token of the request being
served, and the runner checks it: the runner must have issued it to this app, for an employee, at
most 10 minutes ago, which is the longest a live page connection lasts. The message says what is
wrong: the call came from a public page or a visitors' page, from `OnStart` or other work with no
viewer, from a call of another app, or with a context kept from an earlier request. No role
changed.

**Fix:** call `auth.SetVisitorRoles` in a hook of an employees' page, with the `ctx` of that hook
