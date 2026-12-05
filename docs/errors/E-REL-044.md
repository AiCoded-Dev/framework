# E-REL-044: public pages built with an older framework

The app's permission list has public pages, open to anyone on the internet, and the app was built with a framework older than v0.16.0, the first that serves them, or the publish records no framework version. A release, a request for the release of a held publish and a preview of such a publish are refused before anything runs, and no approval card overrides it; the version that runs now keeps running. The message names the framework version of the publish. See [app types](../guides/app-types.md).

**Fix:** update aicoded.dev/framework to v0.16.0 or newer, run aicoded generate, and publish again
