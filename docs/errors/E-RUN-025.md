# E-RUN-025: the uploads returned other bytes

Before a release, or a preview, starts the app, the server's runner copies the publish's data
files from the app's uploads into the app's file store, and checks each
file's sha256 on the way. The bytes the uploads returned for the file named in the message do not
have the sha256 the publish pins, which the platform signed. The runner places a file only once
all of it has been read and checked, so the store is unchanged: nothing of the file was placed.
The release failed and the version that runs now keeps running, or the preview did not start and
stops trying until it changes. The message is in `aicoded status <id>`, the `release_status`
tool and the console.

This is not a fault of the app or of the file you uploaded, whose sha256 the platform checked when
the upload finished: the uploads did not give back what they took.

```text
E-RUN-025: the uploads returned other bytes for snapshots/2026/cells.bin
```

**Fix:** commit (`git commit --allow-empty`) and publish again, then release, or end the preview and start it again; files already in the store are not copied again; if it fails the same way, ask the platform's operator.
