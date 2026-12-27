# E-RUN-029: no such visitor

The app called `auth.SetVisitorRoles` with an id that is not a visitor's, or with the id of a
visitor who has no account in this app where it runs. Accounts belong to one app, and a preview
has its own, apart from production. A visitor's id starts with `vis_`; an email address or a name
is not one. The error is `auth.ErrNoVisitor` for `errors.Is`, so that a page can say that the
visitor's account no longer exists, such as after it was deleted.

**Fix:** pass the `ID` that `auth.Visitor` returned while the visitor was signed in, as the app stored it
