# E-LINT-014: Subject, ID or Name used without Authenticated()

On a public page, `role="public"`, the viewer need not be signed in: `auth.Viewer(ctx)` then
returns the zero viewer, whose `Authenticated()` is false and whose `Subject` and `Name` are
empty. A record that such a visitor wrote has an empty owner too. So an owner check such as
`viewer.Subject == note.Owner`, or a query such as
`UPDATE notes SET body = ? WHERE id = ? AND author = ?` with `viewer.Subject` as the author, lets
every visitor who is not signed in see, change or delete every record that has no owner. App
code checks `Authenticated()` first, wherever it uses `Subject`, since a function written for a
staff page can later be called from a public one.

The same holds for an app that keys records on the viewer's `Name`, as in
`WHERE id = ? AND author_name = ?` with `viewer.Name`. Lint reads every comparison of `Name` as it
reads those of `Subject` below, and of its other uses only one: as an argument of a call, such as a
query of `sqldb` or a function of the app, also when converted or passed through
`strings.ToLower`, `strings.ToUpper` or `strings.TrimSpace`. A call of `fmt.Sprint`, `Sprintf`,
`Sprintln`, `Fprint`, `Fprintf`, `Fprintln`, `Print`, `Printf` or `Println`, of
`strings.ToUpper`, `ToLower`, `TrimSpace` or `Title`, of `web.EscapeHTML`, or of `len` takes it
with no check, and so do an assignment, a composite literal and a `return`: showing the viewer's
name, as `data.Viewer = viewer.Name` in a layout above public pages, needs no check. A `Name`
copied to a variable first and then passed to a query is not seen.

On the pages of a site with visitor login, all of this holds for the visitor that
`auth.Visitor(ctx)` returns, the zero visitor when none is signed in: lint reads `visitor.ID` as it
reads `viewer.Subject`, and `visitor.Name` as `viewer.Name`, and accepts them where
`visitor.Authenticated()` is checked as below. `auth.Viewer(ctx).Authenticated()` says nothing of
the visitor. For `visitor.Email`, see [E-LINT-016](E-LINT-016.md).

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

Every other use of `Subject` is read too: as an argument of a call, such as a query of `sqldb`
or a function of the app, on the right of `=` or `:=`, in a composite literal, in a `return`, in
a send, with `+`, `<` or `&`, and so on. Only comparing it with a constant, such as
`viewer.Subject == ""`, passing it to `len`, and assigning to it are not uses. Such a use is
accepted only where the viewer is known to be signed in by a check that leaves:

- after `if !viewer.Authenticated() { … }` whose body ends in `return` or `panic`, in the same
  block or one that encloses the use, in the same function or one that holds it;
- in the `else` of `if !viewer.Authenticated() { … }`, whatever its body, or in a `switch`
  without a tag after a `case !viewer.Authenticated():`, as for a comparison.

The allow and refuse forms of a comparison do not cover any other use: in
`viewer.Authenticated() && canEdit(viewer.Subject, note)`, lint cannot tell whether `canEdit`
returns true for the owner or for anyone else, and in the body of `if viewer.Authenticated() { … }`
a value can leave the body, as in `if viewer.Authenticated() { me = viewer.Subject }` followed by
a query with `me`, which a visitor who is not signed in runs with an empty author. For the same
reason, in an `else` or a `case`, `Subject` must not be assigned to a variable declared outside
them, or to a field or element of one or what it points to; after a check that returns or panics,
it must not be assigned to a variable declared outside the function that holds the check, or to a
part of one, such as from a function literal that returns early; and it is never sent on a
channel. A field of the function's own parameter, as `data.Owner = viewer.Subject` in a page's
`Data` after the check, is accepted.

The same viewer means the same expression: a check on `v` does not cover a comparison on `p`,
even when `p := &v`. Lint does not see a viewer variable reassigned between the check and the
use, a `Subject` that a function returns, which its caller uses as it is (a function that returns
`""` for a visitor who is not signed in hands them the empty owner again: return an error
instead), a value stored by a function the use calls, or a test turned around by statements in
the body of `if viewer.Authenticated() { … }`, such as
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

```go
viewer := auth.Viewer(ctx)
// wrong: a visitor who is not signed in changes every note with no author
_, err := db.ExecContext(ctx, "UPDATE notes SET body = ? WHERE id = ? AND author = ?", body, id, viewer.Subject)
```

```go
viewer := auth.Viewer(ctx)
if !viewer.Authenticated() {
	return web.Forbidden()
}
_, err := db.ExecContext(ctx, "UPDATE notes SET body = ? WHERE id = ? AND author = ?", body, id, viewer.Subject)
```

```go
visitor := auth.Visitor(ctx)
if !visitor.Authenticated() || request.Owner != visitor.ID {
	return web.Forbidden()
}
```

**Fix:** check viewer.Authenticated() first: allow with viewer.Authenticated() && viewer.Subject == owner, refuse with !viewer.Authenticated() || viewer.Subject != owner, or return before the comparison when !viewer.Authenticated(); the same for viewer.Name, visitor.ID and visitor.Name

For any other use of `Subject`, `ID` or `Name`: return before using viewer.Subject or viewer.Name when the viewer is not signed in: if !viewer.Authenticated() { return an error (web.Forbidden()) } earlier in the same function; the same for visitor.ID and visitor.Name
