# E-PUB-032: the upload is still in use

`aicoded files drop <sha256>` deletes an upload from the app's uploads on the platform, and only
one that nothing keeps. This one is kept, and the message names what keeps it:

- `live`: the release that is live in production pins it;
- `release <id>`: one of the last three releases that went live pins it, so a rollback to it
  finds its data files;
- `pending release <id>`: a release that is starting pins it, and may be copying it now;
- `publish <id>`: the app's newest publish that passed and can still be released pins it;
- `preview`: the publish the app's preview runs pins it.

Nothing was deleted. `aicoded files rm` unpins a file in `.aicoded/files.json`, but an upload stays
kept until no release, publish or preview of those pins it any longer; the platform then deletes it
by itself 30 days after it was last pinned, or `aicoded files drop` deletes it at once.

```sh
aicoded files ls --uploads     # what keeps each upload
```

See [file stores](../guides/file-stores.md).

**Fix:** drop an upload that nothing keeps instead, or wait: once nothing keeps this one, the platform deletes it by itself 30 days after it was last pinned.
