# E-REL-054: the platform has no visitor login of its own set up

The app's permission list has `login: aicoded` under `visitors`: visitors sign in with a Google
account through aicoded.cloud. For that the platform needs a client of its own at Google, which the
platform's operator sets up once for every app, and this platform has none. Nothing in the app is
wrong, and nobody of the organisation has keys to enter. The version that runs now keeps running.

- **A *Pre-approved* publish whose release was asked for** waits, and goes live by itself soon after
  the operator has set up the client. Meanwhile `aicoded status` shows it as `waiting to go live`,
  with this code.
- **A preview, an approval and a rollback** are refused before anything runs. The approval card
  still waits. Once the client is set up, start the preview, approve the release or roll back again.

```yaml
visitors:
  login: aicoded                   # needs the platform's own client at Google
```

See [the permission list](../guides/permission-list.md).

**Fix:** ask the platform's operator to set up the platform's client for visitors, then try again what was refused, such as the preview or the approval; a release that waits goes live by itself; do not change the app
