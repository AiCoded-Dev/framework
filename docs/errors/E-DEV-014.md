# E-DEV-014: no app with that name

A command named an app that the workspace does not have. The workspace is every folder with an `aicoded.yaml` below the folder where `aicoded dev`, `check` or `describe` runs; `aicoded dev restart`, `what-broke`, `mail`, `logs --env dev` and `traces --env dev` name an app of the running `aicoded dev`'s workspace. An app is named by the `app:` line of its `aicoded.yaml`, never by a folder or a path, so a name with a slash or a capital letter is refused the same way.

**Fix:** name an app from the app: line of an aicoded.yaml in this workspace.
