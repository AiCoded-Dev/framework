# E-RUN-026: the upload of a data file is gone

Before a release, or a preview, starts the app, the server's runner copies the publish's data files
from the app's uploads into the app's file store. The upload of the file named in the message, or a
part of it, was not there when the runner read it. The platform checks every data file before it
starts a release or a preview (E-REL-050), and keeps the uploads that a starting release or a
running preview pins, so the upload was lost from where the platform stores them. The runner places
a file only once all of it has been read, so the store has nothing of it. The release failed and the
version that runs now keeps running, or the preview did not start and stops trying until it changes.
The message is in `aicoded status <id>`, the `release_status` tool and the console.

Uploading the same file again under the same name brings it back: the publish names the file by
its sha256, so its release can then be asked for again. A preview that stopped starts again once
it is ended and started.

```sh
aicoded files put snapshots ./cells.bin 2026/cells.bin   # the same file, under the same name
aicoded preview end
aicoded preview <id>
```

See [file stores](../guides/file-stores.md).

**Fix:** run `aicoded files put` again for the file the message names, then ask for the release again, or end the preview and start it again.
