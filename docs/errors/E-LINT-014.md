# E-LINT-014: owner check without Authenticated()

On a public page, `role="public"`, the viewer need not be signed in: `auth.Viewer(ctx)` then
returns the zero viewer, whose `Authenticated()` is false and whose `Subject` is empty. A record
that such a visitor wrote has an empty owner too. So an owner check such as
`viewer.Subject == note.Owner` lets every visitor who is not signed in see, change or delete
every record that has no owner. App code checks `Authenticated()` first, wherever the comparison
runs, since a function written for a staff page can later be called from a public one.

Lint reads, in hand-written and generated files, every comparison of the `Subject` of the
viewer, a value of the type `auth.Viewer` returns, with a value that is not a constant: with `==`
or `!=`, in a `switch`, as its tag or as one of its cases, and with `strings.EqualFold` or
`strings.Compare`, also when `Subject` is converted, as in `UserID(viewer.Subject)`, or passed
through `strings.ToLower`, `strings.ToUpper` or `strings.TrimSpace`. It accepts the comparison
only where `Authenticated()` of the same viewer is true, and with the result that keeps a visitor
who is not signed in out:

- To allow the owner, write `viewer.Authenticated() && viewer.Subject == owner`, in either order
  of the `&&` chain, or compare with `==` in the body of `if viewer.Authenticated() { … }`, where
  the `==` does not sit inside a call, a closure or a composite literal, such as
  `allow(viewer.Subject == owner)`, `func() bool { return viewer.Subject == owner }` or
  `Check{OK: viewer.Subject == owner}`. The chain is false for a visitor who is not signed in.
- To refuse anyone else, write `!viewer.Authenticated() || viewer.Subject != owner`. The chain is
  true for a visitor who is not signed in.
- After `if !viewer.Authenticated() { … }` whose body ends in `return` or `panic`, in the same
  block or one that encloses the comparison, in its `else`, or in a `switch` without a tag after
  a `case !viewer.Authenticated():`, any comparison is accepted.

The other way round is refused: `viewer.Authenticated() && viewer.Subject != owner` is false for
a visitor who is not signed in, so a check such as
`if viewer.Authenticated() && note.Owner != viewer.Subject { return web.Forbidden() }` lets them
through, and `!viewer.Authenticated() || viewer.Subject == owner` is true for them. A `!` between
the comparison and the chain counts: `!(viewer.Subject == owner)` is a test for anyone else.
`strings.EqualFold` counts as `==`, `strings.Compare(a, b) == 0` as `a == b` and
`strings.Compare(a, b) != 0` as `a != b`. Anything else between the comparison and the chain,
such as `(viewer.Subject == owner) == false` or a call of a function of the app, and any other
use of `strings.Compare`, is accepted only after a check that returns or panics, in an `else` or
after a `case`, as above.

The same viewer means the same expression: a check on `v` does not cover a comparison on `p`,
even when `p := &v`. Comparing `Subject` with a constant, such as `viewer.Subject == ""`, is not
an owner check. Lint does not see a `Subject` copied into a variable or a field and compared
there, passed through a function other than a conversion and the three above, passed to SQL,
looked up in a map or searched for in a list, a viewer variable reassigned between the check
and the comparison, or a test turned around by statements in the body of
`if viewer.Authenticated() { … }`, such as
`if viewer.Subject == owner { } else { return web.Forbidden() }`, or
`ok := viewer.Subject == owner` followed by `if !ok { return web.Forbidden() }`.

```go
viewer := auth.Viewer(ctx)
if note.Owner != viewer.Subject { // wrong: a visitor who is not signed in owns every note with no owner
	return web.Forbidden()
}
```

```go
viewer := auth.Viewer(ctx)
if !viewer.Authenticated() || note.Owner != viewer.Subject {
	return web.Forbidden()
}
```

**Fix:** check viewer.Authenticated() first: allow with viewer.Authenticated() && viewer.Subject == owner, refuse with !viewer.Authenticated() || viewer.Subject != owner, or return before the comparison when !viewer.Authenticated()
