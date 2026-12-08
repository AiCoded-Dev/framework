# E-MCP-008: You have no app of that name

A tool of the aicoded.cloud MCP that works on one app, such as `release`, `preview_end`, `logs`
or `health`, acts only on the apps you own in the organisation it names, and on their publishes.
The app it names, or the app of the publish it names, does not exist there or someone else owns
it. The message is the same in both cases.

**Fix:** call `apps` to see the apps you own in that organisation.
