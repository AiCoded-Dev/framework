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

Lint reads the imports, not what is stored at run time: it does not see a variable, in `errorpage/`
or in such a package, that a page or `OnStart` fills. Do not read one on the error page: what it
holds would show to everyone.

A package `errorpage` of your own, in an app whose error page `aicoded generate` did not write, is no
error page, and the rule does not read it.

**Fix:** remove the import, and take the value from the error, the request, the viewer or a constant in a package of the app that imports no building block and no database/sql, as tasks/own-error-page shows
