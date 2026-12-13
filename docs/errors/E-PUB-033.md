# E-PUB-033: the name held other data in an earlier publish

An earlier publish of the app that passed its checks pinned this store and name, named in the
message, to a data file with another sha256, whether or not that publish was ever released. A
data file's name always holds the same content: a release that finds the name in the store with
other content fails (E-RUN-024), and a rollback to an earlier release must find the files it
pinned unchanged. So the platform refuses new data under a name that held other data, when
`aicoded files put` starts the upload, before any byte is sent, and when a publish that pins it
finishes. A name pinned by mistake is therefore used up.

The app's file store keeps the files earlier releases placed. To stop using an old file, have the
app read the new name, and remove the old file with `filestore.Remove` in the app's code.

```sh
aicoded files put snapshots ./cells.bin 2026/cells.bin      # refused: an earlier publish pinned other data there
aicoded files put snapshots ./cells.bin 2026-12/cells.bin   # the new data under a new name
```

See [file stores](../guides/file-stores.md).

**Fix:** pin the new data under a new name.
