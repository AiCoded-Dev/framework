# E-MAN-030: public pages with an outside audience

The permission list (`aicoded.yaml`) says `public: true` under `audience` and also lists `external`. An app with public pages lets anyone on the internet open them without signing in, and its other pages are for the company's own people only, so it lists no outside people.

See [access](../guides/access.md).

**Fix:** remove `external` from `audience`, or move the pages for outside people to an app without public pages
