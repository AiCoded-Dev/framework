# E-RPC-015: call to or from an app with public pages

An app with public pages, which anyone on the internet may open, neither calls other apps nor is called by them, so the runner refused the call. Either the calling app or the called app has `public: true` under `audience` in its permission list (`aicoded.yaml`). So a request for a public page never becomes a call to another app, and neither does the request of a visitor who signed in to the site: `auth.Visitor` is known to this app alone. `aicoded check` reports the same app with E-MAN-032; the runner refuses the call even when the permission list names it.

**Fix:** keep calls between apps that have no public pages, and put public pages in an app that makes and takes no calls.
