# E-RPC-015: call from a public page

The app called a function of another app while serving a public page, which anyone on the internet may open. A visitor to a public page has no company login, so the runner refuses to pass the visit on to another app, whether or not the function has `apps=true`. An app with public pages may not call other apps at all (E-MAN-032).

**Fix:** call other apps only from pages that need a company login, never from a public page or its layouts.
