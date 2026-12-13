# E-REL-050: a file this publish pins is no longer uploaded

The publish pins data files in its `.aicoded/files.json`, and a release, a rollback or a preview
copies each from the app's uploads on the platform into the app's file store. One of them, named
in the message, is no longer in the app's uploads: nothing kept it, and it was dropped with
`aicoded files drop` or deleted 30 days after it was last pinned. The platform checks every file
before it starts a release, a rollback, a preview or a new version of a running preview, so
nothing was started, and the version that runs now keeps running. A rollback to one of the last
three releases that went live always finds its files, since the platform keeps their uploads.

Uploading the same file again under the same name brings the upload back: the publish's pin names
the file by its sha256. A preview of the publish can then be started again. For a release, publish
again: the upload leaves `.aicoded/files.json` as it was, so make a new commit first, then ask for
its release. Files already in the store are not copied again. The platform's operator asks for a
refused rollback again once the owner uploaded the file.

```sh
aicoded files put snapshots ./cells.bin 2026/cells.bin   # the same file, under the same name
aicoded preview <id>                                     # for a preview
git commit --allow-empty -m "Publish with the uploaded data"
aicoded publish --release                                # for a release
```

See [file stores](../guides/file-stores.md).

**Fix:** the app's owner runs `aicoded files put` for the file the message names, then starts the preview again, or publishes again with a new commit (`git commit --allow-empty`) and asks for its release; the platform's operator asks the owner to upload it again, then asks for the rollback again.
