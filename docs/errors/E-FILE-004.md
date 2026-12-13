# E-FILE-004: the pin file `.aicoded/files.json` is not valid

`.aicoded/files.json` lists the app's data files: files you upload with `aicoded files put`, which
a publish's preview or a release copies into one of the app's file stores. For each file it holds
the store, the file's name in the store, its size and its sha256. `aicoded files put` and
`aicoded files rm` write it; `aicoded check`, `aicoded publish` and the delivery pipeline check it,
and the platform checks it again when a publish finishes. This file breaks one of its rules or
limits, and the message names which:

- version 1, and no keys other than `version` and `files`, nor in an entry other than `store`,
  `name`, `size` and `sha256`;
- entries sorted by store, then by name, and each store and name once;
- each store declared as `filestore:<store>` in `data` of `aicoded.yaml`;
- each name a valid file name in a store, as E-FILE-001 says;
- each size from 1 byte to 1 GiB, and each sha256 64 lower-case hex digits;
- at most 1000 files and 10 GiB in all, and the file itself at most 256 KiB.

A publish with such a file stops before anything is sent, or fails its checks on the platform;
nothing is copied into a store.

```json
{
  "version": 1,
  "files": [
    {"store": "snapshots", "name": "2026/cells.bin", "size": 537182208,
     "sha256": "9f2c5e0b7a1d4c3e8f6a2b9d0c7e5f1a3b8d6c4e2f0a9b7c5d3e1f8a6b4c2d0e"}
  ]
}
```

See [file stores](../guides/file-stores.md).

**Fix:** pin files with `aicoded files put` and remove them with `aicoded files rm`.
