# E-PUB-031: uploads are not available here

Data files are uploaded into the app's uploads on the platform, and copied from there into the
app's file store, only where the organisation's apps are Hosted by us. The platform refused before
any byte of the file reached it, or refused a publish whose `.aicoded/files.json` pins files, and
the message says why:

- The organisation's apps run In your own cloud, where data files are not available yet: there,
  the app's data stays in your own cloud account, and the platform refuses them rather than keep
  your data itself.
- The organisation is not placed on a server yet, so the platform does not know where its apps
  run. The platform's operator places it on one, as for E-REL-002.

`.aicoded/files.json` and the `aicoded dev` store are unchanged by a refused `aicoded files put`.
`aicoded files put --local` still copies a file into the `aicoded dev` store, for trying the app
on your computer.

```sh
aicoded files put --local snapshots ./cells.bin 2026/cells.bin   # only the aicoded dev store
```

See [file stores](../guides/file-stores.md).

**Fix:** when the organisation is not placed on a server, ask the platform's operator to place the organisation on a server, then run `aicoded files put` again; In your own cloud, the app cannot have data files yet.
