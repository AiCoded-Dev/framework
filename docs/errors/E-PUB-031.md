# E-PUB-031: uploads are not available here

Data files are uploaded into the app's uploads on the platform, and copied from there into the
app's file store, only where the organisation's apps are Hosted by us. The platform refused before
any byte of the file reached it, or refused a publish whose `.aicoded/files.json` pins files, and
the message says why:

- The organisation's apps run In your own cloud, where data files are not available yet: there,
  the app's data stays in your own cloud account, and the platform refuses them rather than keep
  your data itself.
- The platform does not know yet where the organisation's apps run, and the message says to
  publish the app first.

`.aicoded/files.json` and the `aicoded dev` store are unchanged by a refused `aicoded files put`.
`aicoded files put --local` still copies a file into the `aicoded dev` store, for trying the app
on your computer.

```sh
aicoded publish                                            # when the message says so
aicoded files put snapshots ./cells.bin 2026/cells.bin
```

See [file stores](../guides/file-stores.md).

**Fix:** when the message says to publish the app first, publish it, then run `aicoded files put` again; In your own cloud, the app cannot have data files yet.
