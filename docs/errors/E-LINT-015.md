# E-LINT-015: app data on the error page

The app's error page, in `errorpage/`, shows to everyone the app refuses, also to people who are not
signed in, and no access rule or approval card covers it. So it cannot reach the app's data: its Go
files may not import

- a building block other than `web`, `auth` and `telemetry`, such as `sqldb`, `filestore`, `config`,
  `secrets`, `mailer`, `outbound` or `rpc`, nor `web/form` and `web/reactive`, which it has no use
  for;
- `database/sql` or `database/sql/driver`;
- a package of the app that imports one of these, itself or through other packages of the app, such
  as `deps`. The message names the import and the package it reaches.

Its `NewDP` takes nothing, also in an app whose pages get a `*deps.Deps`.

A value on the error page comes from the error, the request, the viewer, or a constant of the app.
Keep such constants, a phone number or the texts of each language, in a package that imports none of
the above, and use it on the pages too:

```go
package errorpage

import "shop/deps" // wrong: deps opens the database
```

```go
// Package texts holds the fixed texts of the app.
package texts

// Phone is the number of the office.
const Phone = "+351 210 000 000"
```

```go
package errorpage

import "shop/texts" // right: only constants
```

Lint reads the imports, not what other code hands over while the app runs. It does not see

- a variable, in `errorpage/` or in a package that it imports, that a page, `main` or `OnStart` fills
  with a setting or a record;
- a variable that holds a function or an interface value set from there, or a function such as
  `SetItems` that is called from there to hand one over. That is more than one copied value: each
  time the error page shows, it reads the app's live data.

Do none of these. What the error page gets that way shows to everyone.

A package `errorpage` of your own, in an app whose error page `aicoded generate` did not write, is no
error page, and the rule does not read it.

**Fix:** remove the import, and take the value from the error, the request, the viewer or a constant in a package of the app that imports no building block and no database/sql, as tasks/own-error-page shows
