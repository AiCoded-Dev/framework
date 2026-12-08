# E-PUB-024: Several sign-ins and no organisation for the app

You are signed in to several organisations at the platform, and nothing says which of them the
app belongs to: the command has no `--org`, and the app has no `.aicoded/platform.json`.
`aicoded init --org <slug>` and `aicoded org <slug>` write that file, which names the platform and
the organisation; it holds no secret and is committed with the app, so that everyone who works on
the app uses the same organisation. No other command writes it. Nothing was sent to the platform.

**Fix:** pass `--org <slug>`, or run `aicoded org <slug>`, which writes `.aicoded/platform.json`, and commit it.
