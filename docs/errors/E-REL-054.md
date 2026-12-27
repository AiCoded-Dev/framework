# E-REL-054: the platform has no visitor login of its own set up

The app's permission list has `login: aicoded` under `visitors`: visitors sign in with a Google
account through aicoded.cloud. For that the platform needs a client of its own at Google, which the
platform's operator sets up once for every app, and this platform has none. A release and a preview
are refused before anything runs, and the version that runs now keeps running. Nothing in the app
is wrong, and nobody of the organisation has keys to enter.

```yaml
visitors:
  login: aicoded                   # needs the platform's own client at Google
```

See [the permission list](../guides/permission-list.md).

**Fix:** ask the platform's operator to set up the platform's client for visitors, then start the preview or ask for the release again; do not change the app
