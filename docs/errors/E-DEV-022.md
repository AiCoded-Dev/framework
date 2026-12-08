# E-DEV-022: aicoded dev does not run for this folder

These commands talk to the `aicoded dev` that runs for the folder, or for a folder above it,
through its control socket: `aicoded dev status`, `aicoded dev restart` and `aicoded dev stop`,
`aicoded what-broke`, `aicoded mail list`, `get` and `receive`, and `aicoded logs` and
`aicoded traces` with `--env dev`. None runs there: it was never started, it was stopped, or it
runs for another folder.

**Fix:** run aicoded dev --detach in the app's folder
