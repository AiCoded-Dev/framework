# E-PUB-018: logs, traces and health cannot be read right now

The platform keeps apps' logs, traces and health in a store of its own, which `aicoded logs`,
`aicoded traces` and `aicoded health`, and the `logs`, `traces` and `trace` tools of `aicoded mcp`
with `env` set to `preview` or `production` and its `health` tool, read through it. The platform cannot
reach that store right now: it is starting, or the store is down for a while. Nothing is lost: the
apps' runners keep sending their logs, traces and requests, and the platform reads them again once
the store is back.

Reads of an app's health and usage, in the console and with the builder API's
`/v1/apps/<app>/health`, come from that store too, and are refused with this code while it cannot
be reached.

**Fix:** try again in a few minutes: the platform cannot read logs, traces and health right now.
