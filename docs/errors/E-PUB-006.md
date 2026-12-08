# E-PUB-006: the app is archived

An administrator archived the app of this name in your organisation, so it takes no publish, and its name stays taken. A sign-in made or refreshed after the archive no longer carries the app, so the platform says so when `aicoded publish` asks for the app and when `aicoded status` asks for one of its publishes. Its logs, traces and health are no longer yours to read with `aicoded logs`, `aicoded traces`, `aicoded health`, the `logs`, `traces`, `trace` and `health` tools of the aicoded.cloud MCP or the builder API's `/v1/apps/<app>/health` either, even with a sign-in from before the archive. The message quotes the platform.

**Fix:** publish under a new name: change `app:` in `aicoded.yaml`, or ask your administrator about the archived app.
