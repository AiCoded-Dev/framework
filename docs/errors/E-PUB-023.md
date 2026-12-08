# E-PUB-023: Not signed in to the app's organisation

The commands that work with an app on the platform use the sign-in to one organisation: the one
`--org` names, else the one the app's `.aicoded/platform.json` names, else the only organisation
you are signed in to. You have no sign-in to that organisation at the platform at the address
`AICODED_PLATFORM` names, `https://api.aicoded.cloud` by default: you never signed in to it, you
signed out of it, or the platform ended the sign-in. Your sign-ins to other organisations do not
count, and nothing was sent to the platform.

**Fix:** sign in to the organisation the message names: ask your assistant for a code, or run `aicoded login --org <org>`.
