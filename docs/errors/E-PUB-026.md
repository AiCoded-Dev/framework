# E-PUB-026: The app names another platform

The app's `.aicoded/platform.json` names the platform and the organisation the app was made for.
The file never chooses where `aicoded` connects: that is the address `AICODED_PLATFORM` names, or
`https://api.aicoded.cloud` when it is not set. This file names another platform than that one, as
it does in an app copied from elsewhere, so `aicoded` stopped before it read or sent any sign-in,
and nothing was sent to either platform.

**Fix:** check where the app came from; to use it on this platform, run `aicoded org <slug>` and commit the file.
