# E-CLI-013: The sign-in code is not valid

`aicoded login --code` signs in with a one-time code that your assistant gets from the
aicoded.cloud MCP's `cli_login`, for the challenge and the organisation that
`aicoded login --begin --org <organisation>` printed. The code works once, for one minute, only
together with the secret that `aicoded login --begin` kept on this computer, which never leaves
it, and only for that organisation. The platform refused the code, or `aicoded` sent nothing
because the code is not 26 letters and digits, or because it keeps no secret for this platform:
`aicoded login --begin` was not run, was run more than 10 minutes ago, was run for another
`AICODED_PLATFORM`, or was run by an `aicoded` older than v0.20.0, which kept no organisation.
The platform uses a code up at its first try, whether or not it signs you in, and says the same
for a code that expired, was used, is unknown, belongs to another challenge or was given for
another organisation. When the platform signs `aicoded` in to another organisation than the one
`--begin` named, `aicoded` keeps nothing, revokes that sign-in, and says that the sign-in code was
given for another organisation.

**Fix:** run `aicoded login --begin --org <organisation>` again and ask your assistant for a new code.
