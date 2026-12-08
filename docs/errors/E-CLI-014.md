# E-CLI-014: No organisation for this folder

`aicoded login` and `aicoded logout` without `--org` use the organisation that the current
folder's `.aicoded/platform.json` names: the file that `aicoded init --org` and `aicoded org`
write in an app's folder, and that is committed with the app. This folder has no such file, so
`aicoded` does not know which organisation you mean, and sent nothing. `aicoded logout --all`
signs out of every organisation, in any folder.

**Fix:** run `aicoded login --org <your organisation>`, or run it in an app folder whose `.aicoded/platform.json` names it.
