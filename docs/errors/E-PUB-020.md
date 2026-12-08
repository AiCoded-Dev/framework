# E-PUB-020: more rows than one answer holds

`aicoded logs` and `aicoded traces`, and the `logs`, `traces` and `trace` tools of the
aicoded.cloud MCP, read an app's logs and traces on the platform. One answer holds at most 16 MiB
of rows, and the rows this read asked for are more: an app that logs long lines can pass it before
1000 rows. The platform answered none of them. Asking again gives the same answer. A read of the
app's health with `aicoded health` or the `health` tool is refused so too: ask for a shorter time
with `--since` and `--until`.

Through the aicoded.cloud MCP an answer holds at most 4 MiB. The `traces` tool always reads the
app's newest 1000 spans, whatever its `limit`, so a smaller `limit` does not help it: ask for a
shorter time with `since` and `until`.

**Fix:** ask for fewer rows with --limit, or for a shorter time with --since and --until.
