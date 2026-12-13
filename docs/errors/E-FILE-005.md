# E-FILE-005: the name is pinned with other content

`aicoded files put <store> <local file> <name>` pins a data file: it uploads the file and writes
its store, name, size and sha256 into `.aicoded/files.json`. That file already pins this store and
name, to a file with another sha256. A data file's name always holds the same content, so that a
release, or a rollback to an earlier one, never meets a changed file in the store. Nothing was
uploaded, copied or written.

```sh
aicoded files put snapshots ./cells.bin 2026/cells.bin    # refused: 2026/cells.bin holds other data
aicoded files put snapshots ./cells.bin 2026-12/cells.bin # a new name for the new data
```

When the pin is a mistake that no passed publish of the app holds yet, `aicoded files rm` removes it
and the name can be pinned again. Once a publish of the app that pins the name has passed its
checks, the platform keeps the name for that content (E-PUB-033). See
[file stores](../guides/file-stores.md).

**Fix:** pin it under a new name, or `aicoded files rm` it first.
