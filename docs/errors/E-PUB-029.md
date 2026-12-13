# E-PUB-029: the upload does not match

`aicoded files put` sends a data file to the app's uploads on the platform in parts of 8 MiB, in
order, each with its own sha256, and then asks the platform to finish the upload, which compares
the whole file's sha256 and size with the ones `aicoded files put` declared when it started. The
platform refused because something did not match, and the message says what:

- a part out of order, other than a repeat of the last part the platform holds;
- a part whose bytes do not have the sha256 sent with them, or that is larger than 8 MiB;
- at the finish, a whole file whose sha256 or size is not the declared one, such as a file that
  changed on your disk while it was being sent: the platform then deletes the parts it received;
- an upload of the same sha256 with another size;
- a partly sent upload whose progress the platform can no longer continue from, which then starts
  again from its first part.

Nothing reaches an app from an upload that did not finish. `.aicoded/files.json` is written only
once the upload finished. A broken connection is not this error: `aicoded files put`, run again,
continues from the first part the platform does not hold.

```sh
aicoded files put snapshots ./cells.bin 2026/cells.bin   # leave cells.bin unchanged until it ends
```

See [file stores](../guides/file-stores.md).

**Fix:** run `aicoded files put` again, and leave the file unchanged until it ends.
