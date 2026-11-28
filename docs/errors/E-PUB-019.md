# E-PUB-019: no app of that name on the platform

`aicoded logs`, `aicoded traces` and `aicoded health`, and the `logs`, `traces` and `trace` tools
of `aicoded mcp` with `env` set to `preview` or `production` and its `health` tool, read an app of your
organisation on the platform by its name, the `app:` line of its `aicoded.yaml`. Your organisation
has no app of this name: the name is mistyped, or the app was never published, since the first
publish of a name creates the app. A read of an app's health with the builder API's
`/v1/apps/<app>/health` is refused the same way.

**Fix:** check the app's name on the app: line of its aicoded.yaml: an app is on the platform once it is published.
