# E-PUB-030: a data file is not uploaded

The commit's `.aicoded/files.json` pins a data file, named in the message, whose sha256 the app's
uploads on the platform do not hold as a finished upload. A publish's preview or a release copies
each data file from the app's uploads, so the platform refused the publish when it finished: it
would have nothing to copy. An upload of the same file to another app does not count. The file
was pinned by hand, or with `aicoded files put --local`, which copies it only into the
`aicoded dev` store, or its upload was dropped or deleted since.

A commit the app has published cannot be published again (E-PUB-007), so commit again after the
upload, even with nothing to change.

```sh
aicoded files put snapshots ./cells.bin 2026/cells.bin
git commit --allow-empty -m "Publish with the uploaded data"
aicoded publish
```

See [file stores](../guides/file-stores.md).

**Fix:** run `aicoded files put` for the file the message names, commit, and publish again.
