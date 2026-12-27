# E-REL-052: visitor login without its keys

The app's permission list has `login: [google]` under `visitors`: visitors sign in through the
company's own client at Google. The client's id and secret, its keys, are entered in the console, on
the app's *Sign-in* page, by the app's owner or a security admin. Preview and production have keys
of their own, and those of one do not serve the other. `login: aicoded` needs no keys.

An AI assistant must never ask for the secret in the chat, or take it when the person offers it:
it tells the person where to enter it. The keys go nowhere else either: not in `secrets`, in
`dev.yaml` or in code. Whoever reads the secret can run a login under the site's name elsewhere.

The code shows in three places:

- **A note of `aicoded check`**, at `login`, which never stops the check. It cannot see the console,
  so it shows whether the keys are set or not. `aicoded dev` needs no keys.
- **A note on a publish that passed**, in `aicoded publish`, `aicoded status` and the aicoded.cloud
  MCP's `release_status`: one for each of preview and production that has no keys yet, and none
  once both have them.
- **A refusal.** Without the preview's keys the preview does not start, and without production's a
  release or a rollback is refused. The message names the provider and which of the two lacks keys,
  and the fix has the address of the *Sign-in* page. Nothing was started, and the version that runs
  now keeps running. A *Pre-approved* publish whose release was asked for waits, and goes live by
  itself soon after the keys are set.

```yaml
visitors:
  login: [google]                  # needs keys for preview and for production in the console
```

The *Sign-in* page also shows the addresses to register in the client at Google. Entering or
changing keys needs no new publish. See [the permission list](../guides/permission-list.md).

**Fix:** ask the app's owner or a security admin to enter the client's id and secret on the app's Sign-in page in the console, for preview and for production, and never ask for the secret in the chat; or write login: aicoded, which needs no keys, and publish again
