# E-REL-042: public pages that the organisation does not allow

The app's permission list has public pages, open to anyone on the internet, and the organisation does not allow public pages: its switch *Public pages allowed* is off, as it is until a security admin turns it on in the console. A publish whose list has public pages fails when the platform decides on its release, at the end of the delivery pipeline; a release, a request for the release of a held publish and a preview are refused the same way, and no approval card overrides it. The version that runs now keeps running. See [app types](../guides/app-types.md).

```yaml
audience:
  public: true                     # refused while the organisation does not allow public pages
```

**Fix:** ask your security admin to turn on Public pages allowed in the console, or make the pages not public, run aicoded generate, and publish again
