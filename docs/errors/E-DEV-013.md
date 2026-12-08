# E-DEV-013: aicoded dev of another version

`aicoded dev status`, `restart` and `stop`, `aicoded what-broke`, `aicoded mail`, `aicoded logs --env dev`, `aicoded traces --env dev` and a second `aicoded dev` talk to a running `aicoded dev` through its control socket, and both sides must speak the same version of that protocol. The running `aicoded dev` was started by an `aicoded` of another version, often one installed before an update. `aicoded dev stop` also gets this code from an `aicoded dev` too old to be stopped that way.

**Fix:** stop the running `aicoded dev` (Ctrl+C in its terminal) and start it again with this `aicoded`, such as with `aicoded dev --detach`.
