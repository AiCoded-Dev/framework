# E-DEV-022: aicoded dev does not run for this folder

`aicoded dev status`, `aicoded dev restart` and `aicoded dev stop` talk to the `aicoded dev` that
runs for the folder, or for a folder above it, through its control socket. None runs there: it was
never started, it was stopped, or it runs for another folder.

**Fix:** run aicoded dev --detach in the app's folder
