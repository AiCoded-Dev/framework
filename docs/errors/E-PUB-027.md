# E-PUB-027: the app's organisation file is not valid

The app's `.aicoded/platform.json` names the platform and the organisation the app is built for.
`aicoded init --org` and `aicoded org` write it as one small JSON object:
`{"platform": "<address>", "org": "<organisation>"}`. The file at this path is not one `aicoded`
reads: it is a symbolic link or not a regular file, it is larger than 4 KiB, it is not one JSON
object, it names no platform, or its organisation is not an organisation's name (2 to 39
lowercase letters, digits and dashes). The message says which. Nothing was sent to the platform.

**Fix:** rewrite it with `aicoded org <organisation>`.
