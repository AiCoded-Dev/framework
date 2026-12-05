# E-LINT-014: owner check without Authenticated()

On a public page, `role="public"`, the viewer need not be signed in: `auth.Viewer(ctx)` then
returns the zero viewer, whose `Authenticated()` is false and whose `Subject` is empty. A record
that such a visitor wrote has an empty owner too. So an owner check such as
`viewer.Subject == note.Owner` lets every visitor who is not signed in see, change or delete
every record that has no owner. App code checks `Authenticated()` first, wherever the comparison
runs, since a function written for a staff page can later be called from a public one.

Lint reads, in hand-written and generated files, every comparison of the `Subject` of the
viewer, a value of the type `auth.Viewer` returns, with a value that is not a constant: with `==`
or `!=`, as the tag of a `switch`, and with `strings.EqualFold` or `strings.Compare`. It accepts
the comparison only where `Authenticated()` of the same viewer is true:

- in an `&&` chain that also holds `viewer.Authenticated()`, before or after the comparison;
- after `!viewer.Authenticated() ||` in the same `||` chain, or in a `switch` without a tag after
  a `case !viewer.Authenticated():`;
- in the body of `if viewer.Authenticated() { … }`, or in the `else` of
  `if !viewer.Authenticated() { … }`;
- after `if !viewer.Authenticated() { … }`, in the same block or one that encloses the
  comparison, when the body of that `if` ends in `return` or `panic`.

The same viewer means the same expression: a check on `v` does not cover a comparison on `p`,
even when `p := &v`. Comparing `Subject` with a constant, such as `viewer.Subject == ""`, is not
an owner check. Lint does not see a `Subject` copied into a variable or a field and compared
there, passed to SQL, looked up in a map or searched for in a list, or a viewer variable
reassigned between the check and the comparison.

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

**Fix:** check viewer.Authenticated() first: write viewer.Authenticated() && viewer.Subject == owner, or return before the comparison when !viewer.Authenticated()
