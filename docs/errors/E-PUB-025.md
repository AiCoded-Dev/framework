# E-PUB-025: --org differs from the app's organisation

The app's `.aicoded/platform.json` names the organisation the app belongs to, and the command's
`--org` names another one. A command never uses a sign-in to another organisation than the app's,
so it stopped, and nothing was sent to the platform. To move the app to another organisation,
write the file again with `aicoded org <slug>` and commit it.

**Fix:** drop `--org`, or run `aicoded org <slug>` and commit the file.
