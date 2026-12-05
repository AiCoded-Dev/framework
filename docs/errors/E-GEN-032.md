# E-GEN-032: Guard is never called

The route's folder has a method named `Guard`, but the route's template has no `<ssr:access>`
with `guard="true"`. The framework calls a route's Guard only when its template declares it, so
this check would never run and the page would open without it. With `guard="true"`, `Guard`
becomes part of the route's data provider interface, so a missing or misspelt Guard does not
compile. Files ending in `_gen.go` or `_test.go` are not checked.

A public page, whose template says `role="public"`, cannot have a `Guard`: anyone on the internet
opens it without signing in, so there is no viewer to check, and `role="public"` stands alone
(E-GEN-056). The error then says the page is public: remove the `Guard`, or move the record check
to a page behind sign-in that declares `guard="true"`.

**Fix:** add `guard="true"` to this route's `<ssr:access>`, or remove the Guard method; on a public
page, remove the Guard method or move the record check to a page behind sign-in
