# E-PUB-028: the app's uploads are over 10 GiB

`aicoded files put` uploads a data file into the app's uploads on the platform, from which a
publish's preview or a release copies it into the app's file store. The uploads of one app hold
at most 10 GiB, counting an upload that has not finished at its full size. This file would take
them over that limit, so the platform refused it before any byte was sent; `.aicoded/files.json`
and the `aicoded dev` store are unchanged.

An upload stays while the live release, one of the last three releases that went live, a release
that is starting, the newest publish that can still be released, or the running preview pins it.
Any other upload is deleted 30 days after it was last pinned or finished, an unfinished one 24
hours after its last part, or at once with `aicoded files drop`.

```sh
aicoded files ls --uploads     # each upload's sha256, size, state and what keeps it
aicoded files drop <sha256>    # an upload that nothing keeps
```

See [file stores](../guides/file-stores.md).

**Fix:** drop uploads nothing keeps: `aicoded files ls --uploads`, then `aicoded files drop`.
