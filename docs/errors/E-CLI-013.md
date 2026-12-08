# E-CLI-013: The sign-in code is not valid

`aicoded login --code` signs in with a one-time code that your assistant gets from the
aicoded.cloud MCP's `cli_login`, for the challenge that `aicoded login --begin` printed. The code
works once, for one minute, and only together with the secret that `aicoded login --begin` kept
on this computer, which never leaves it. The platform refused the code, or `aicoded` sent nothing
because the code is not 26 letters and digits, or because it keeps no secret for this platform:
`aicoded login --begin` was not run, was run more than 10 minutes ago, or was run for another
`AICODED_PLATFORM`. The platform uses a code up at its first try, whether or not it signs you in,
and says the same for a code that expired, was used, is unknown or belongs to another challenge.

**Fix:** run `aicoded login --begin` again and ask your assistant for a new code.
