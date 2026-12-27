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

- a comparison with a value that is not a constant: with `==` or `!=`, in a `switch`, and with
  `strings.EqualFold` or `strings.Compare`;
- an argument of a call, such as a query of `sqldb` or a function of the app.

It accepts them only where `EmailVerified` of the same visitor is checked, in the forms that
E-LINT-014 lists for `Authenticated()`:

- a comparison in `visitor.EmailVerified && visitor.Email == invited`, or in the body of
  `if visitor.EmailVerified { … }`, to allow; and in
  `!visitor.EmailVerified || visitor.Email != invited`, to refuse;
- a comparison or a call after `if !visitor.EmailVerified { … }` whose body ends in `return` or
  `panic`, in its `else`, or after a `case !visitor.EmailVerified:`. In the body of
  `if visitor.EmailVerified { … }`, a call is refused: return early instead.

A call that also gets `visitor.EmailVerified` of the same visitor as an argument passes, so the app
can store the address together with whether it is proved.

Showing the address needs no check: an assignment, a composite literal, a `return`, `len`, a call of
`web.EscapeHTML` or of `fmt.Sprintf` and the other functions that E-LINT-014 lists for `Name`. Lint
does not see an `Email` that is copied to a variable first and then compared or passed to a query,
nor one compared with a constant, such as `visitor.Email == "owner@example.com"`: check
`EmailVerified` there too.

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
