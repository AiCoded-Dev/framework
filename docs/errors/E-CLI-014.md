# E-CLI-014: No organisation for this folder

`aicoded login`, `aicoded login --begin` and `aicoded logout` without `--org` use the
organisation that the current folder's `.aicoded/platform.json` names: the file that
`aicoded init --org` and `aicoded org` write in an app's folder, and that is committed with the
app. This folder has no such file, so `aicoded` does not know which organisation you mean, and
sent nothing. `aicoded logout --all` signs out of every organisation, in any folder. For a
sign-in with a one-time code from your assistant, run
`aicoded login --begin --org <your organisation>` instead. `aicoded login --begin` gives this
code too for an organisation name that is not 2 to 39 lowercase letters, digits and dashes.

**Fix:** run `aicoded login --org <your organisation>`, or run it in an app folder whose `.aicoded/platform.json` names it.
