# E-PUB-019: no app of that name on the platform

`aicoded logs`, `aicoded traces`, `aicoded health` and `aicoded files` reach an app of your
organisation on the platform by its name, the `app:` line of its `aicoded.yaml`. Your organisation
has no app of this name: the name is mistyped, or the app was never published, since the first
publish of a name creates the app. Publish an app once before you upload its first data file. A read of an app's health with the builder API's `/v1/apps/<app>/health` is
refused the same way. The tools of the aicoded.cloud MCP answer E-MCP-008 instead, as they do for
an app of another builder.

**Fix:** check the app's name on the app: line of its aicoded.yaml: an app is on the platform once it is published.
