# E-PUB-017: a read of logs, traces or health that is not valid

`aicoded logs`, `aicoded traces` and `aicoded health`, and the `logs`, `traces` and `trace` tools
of `aicoded mcp` with `env` set to `preview` or `production` and its `health` tool, read an app's
logs, traces and health on the platform. The read has a value that `aicoded` or the platform does
not take, and the message names it:

- the environment is `preview` or `production`, and must be given to `aicoded logs`,
  `aicoded traces` and their tools; `aicoded health` and its tool read `production` without one;
- `--since` and `--until`, `since` and `until` in the tools, are each a time in RFC 3339, such as
  `2026-10-24T09:00:00Z`, or a while ago, such as `30m`, `6h` or `2d`; `--since` must be before
  `--until`;
- a level is `DEBUG`, `INFO`, `WARN` or `ERROR`, the lowest shown;
- a trace id is 32 of `0-9` and `a-f`, as `aicoded traces` and the logs print it;
- a limit is a whole number from 1 to 1000;
- the app is named by the `app:` line of its `aicoded.yaml`.

A read of an app's health or usage, in the console or with the builder API's
`/v1/apps/<app>/health`, takes the environment and the times `from` and `to` the same way.

The platform reads nothing for such a request, and no value of it reaches a query.

**Fix:** give the environment preview or production, times in RFC 3339, a level of DEBUG, INFO, WARN or ERROR, and a trace id of 32 of 0-9 and a-f.
