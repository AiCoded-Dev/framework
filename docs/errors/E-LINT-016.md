# E-LINT-016: visitor's Email used without EmailVerified

`auth.Visitor(ctx).Email` is the address that the visitor's login provider gives. Unless
`EmailVerified` is true, nobody vouches that it is the visitor's: anyone can sign in with an address
that is not proved to be theirs. `Authenticated()` does not help, since such a visitor is signed in.
So `strings.EqualFold(visitor.Email, invite.Email)`, or a query such as
`SELECT id FROM requests WHERE email = ?` with `visitor.Email`, can give one person the records of
another.

Match a visitor's records by `visitor.ID`, which belongs to one account and never changes, after
`visitor.Authenticated()` ([E-LINT-014](E-LINT-014.md)). Match by address only where nothing else is
known, such as for an invitation sent to it, and only when `EmailVerified` is true.

Lint reads, in hand-written and generated files, these uses of `Email`, also when it is converted or
passed through `strings.ToLower`, `strings.ToUpper` or `strings.TrimSpace`:

- a comparison with anything but the constant `""`, another constant such as
  `"owner@example.com"` included: with `==` or `!=`, in a `switch`, as its tag or as one of its
  cases, and with `strings.EqualFold` or `strings.Compare`;
- an argument of a call, such as a query of `sqldb` or a function of the app;
- the index of a map, read or written, such as `admins[visitor.Email]`.

It accepts them only where `EmailVerified` of the same visitor is checked, in the forms that
E-LINT-014 lists for `Authenticated()`:

- a comparison in `visitor.EmailVerified && visitor.Email == invited`, or in the body of
  `if visitor.EmailVerified { … }`, to allow; and in
  `!visitor.EmailVerified || visitor.Email != invited`, to refuse;
- a comparison, a call or a map index after `if !visitor.EmailVerified { … }` whose body ends in
  `return` or `panic`, in its `else`, or after a `case !visitor.EmailVerified:`. In the body of
  `if visitor.EmailVerified { … }` and after `visitor.EmailVerified &&`, a call and a map index are
  refused: return early instead.

A call that also gets `visitor.EmailVerified` of the same visitor as an argument passes when it
hands both on:

- a function of the app, which then has to check the flag itself;
- a method of `database/sql` whose SQL is a constant that stores the address: an `INSERT` with no
  `SELECT`, or an `UPDATE` with no `SELECT` whose `?` for the address stands after `SET` and before
  `WHERE`, `ORDER BY` or `LIMIT`. Any other SQL chooses records by the address, so it is refused, as
  are `REPLACE` and a prepared `*sql.Stmt`, whose SQL the call does not show.

Showing the address needs no check: `visitor.Email == ""`, an assignment, a composite literal, a
`return`, `len`, a call of `web.EscapeHTML` or of `fmt.Sprintf` and the other functions that
E-LINT-014 lists for `Name`.

Lint does not see an address that is copied first, to a variable, a field or a slice, that a
function of the app returns, or that is joined to other text, such as `"mail:" + visitor.Email`. It
does not see either that an `INSERT … ON DUPLICATE KEY UPDATE` changes the record that already has
the address, or that an `UPDATE` compares the address in the value that it sets. Check
`EmailVerified` before all of these.

```go
visitor := auth.Visitor(ctx)
if !strings.EqualFold(visitor.Email, invite.Email) { // wrong: the address may be someone else's
	return web.Forbidden()
}
```

```go
visitor := auth.Visitor(ctx)
if !visitor.EmailVerified || !strings.EqualFold(visitor.Email, invite.Email) {
	return web.Forbidden()
}
```

```go
visitor := auth.Visitor(ctx)
if !visitor.Authenticated() {
	return web.Forbidden()
}
_, err := db.ExecContext(ctx, "INSERT INTO requests (visitor, email, email_verified) VALUES (?, ?, ?)",
	visitor.ID, visitor.Email, visitor.EmailVerified)
```

**Fix:** check visitor.EmailVerified first: anyone can sign in with an address that is not proved to be theirs; match records by visitor.ID

For a call or a map index: return before it is used when !visitor.EmailVerified; to store it, pass visitor.EmailVerified in the same INSERT or UPDATE, or to a function of the app
