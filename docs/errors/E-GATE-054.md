# E-GATE-054: visitor login added or changed

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and
`aicoded publish` lists it under `Needs approval:`. The way visitors sign in, `login` under
`visitors` in the permission list, is not the one of the version that runs now: the app had no
visitor login, or was never live, or `login` changed between `aicoded` and a list of providers, or
to another list. Whatever the app type allows, such a change always needs an approver, since the
site begins to receive the name and email of people outside the company, or receives them in
another way. The reason says how they sign in:

```text
visitors can sign in with Google, through aicoded.cloud; the site receives each visitor's name and email
visitors can sign in with Google, with the app owner's own Google client; the site receives each visitor's name and email
```

After a change of `login`, everybody signs in again. Removing `visitors` gives no note, nor does
entering or changing keys in the console. See [the permission list](../guides/permission-list.md)
and [app types](../guides/app-types.md).

**Fix:** an approver sees how visitors sign in on the approval card; once a release with this login has gone live, later releases that keep it stay Pre-approved
