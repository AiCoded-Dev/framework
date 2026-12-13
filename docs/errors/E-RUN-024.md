# E-RUN-024: the store holds other content under a pinned name

Before a release, or a preview, starts the app, the server's runner copies the publish's data
files from the app's uploads into the app's file store. A file already in the store under a data
file's name, with the pinned sha256, is left as it is. Here the store holds something else under
that name, named in the message as `<store>/<name>`: a file with other content, or a file where
the name needs a folder, such as a file `2026` for the name `2026/cells.bin`. The app's code wrote,
replaced or changed it. The platform never overwrites what is in a store, so the runner stopped: the
release failed and the version that runs now keeps running, or the preview did not start and stops
trying until it changes. The message is in `aicoded status <id>`, the `release_status` tool and the
console.

A data file's name always holds the same content. Have the app treat its data files as read-only,
and unpin a file before the app removes or replaces it: a file still pinned is copied back by the
next release when it is missing, and fails it when it was changed.

```text
E-RUN-024: snapshots/2026/cells.bin holds other content; the app changed a pinned file — pin the data under a new name (in a preview: reset it)
```

A preview's store is emptied when the preview ends; `aicoded preview end`, then
`aicoded preview <id>`, starts it again with empty data. See
[file stores](../guides/file-stores.md).

**Fix:** pin the data under a new name; in a preview, reset it.
