# E-CLI-011: This aicoded is older than the platform accepts

`aicoded` tells the platform its version with every request, in the header
`Aicoded-CLI-Version`. The platform names one version of `aicoded` as the current one, the
version it is built with, and accepts every version from a minimum up, which its operator raises
when an older `aicoded` would no longer work with it. This `aicoded` is older than that minimum,
or it was built from a checkout and has no version, so the platform refused the request. The
message names the current version and the command that installs it.

Nothing else changed: your sign-in is kept, and works again once you have installed the newer
`aicoded`.

The `app_create` and `howto` tools of the aicoded.cloud MCP answer E-CLI-011 with "the platform
cannot tell which aicoded version it builds with" when the platform itself is not set up with a
version. No install helps then: try again later, and tell your administrator if it persists.

**Fix:** install the version the message names: `go install aicoded.dev/framework/cmd/aicoded@<version>`.
