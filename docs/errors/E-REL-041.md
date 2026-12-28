# E-REL-041: the release needs a newer runner

The release has something that only a newer runner serves, and the runner of the server the app
runs on is older, or has not said its version. Each of these needs a runner of at least the
version given:

| The release has | Runner |
|---|---|
| visitor login, `visitors` | v0.27.0 |
| data files, pinned in `.aicoded/files.json` | v0.23.0 |
| addresses in `domains` | v0.19.0 |
| public pages | v0.18.0 |
| a data source without `classes` | v0.16.0 |

An older runner does not serve such a release, so the platform does not start it, or a preview,
there; the version that runs now keeps running. The message says "the release needs a newer
runner", names what the release has, the server, and its runner's version when the runner
reported a released one. A request for the release of a held publish with visitor login, data
files, public pages or addresses is refused the same way, and the publish stays held: ask for its
release again once the runner is updated. A *Pre-approved* publish whose release was asked for
waits, and goes live by itself once the runner is updated; meanwhile `aicoded status` shows it as
`waiting to go live: E-REL-041: the platform is not ready to release it yet; it goes live by itself once the platform's operator fixes it`,
the words it shows for any of the platform's setup that stops a release, as E-REL-002 or
E-REL-012; a setting with no value (E-REL-022), missing keys of `login: [google]`
([E-REL-052](E-REL-052.md)) and a building block the target does not offer (E-REL-011) show their
own text. A release without visitor login, data files, public pages or addresses that needs approval
waits at its approval card whatever the runner, and one that is not allowed is refused; the runner
is checked when the release goes live.

`classes` decide nothing, so keeping them changes no decision: `aicoded check` notes each
(E-MAN-026), and the note does not stop a publish.

```yaml
data:
  - source: sqldb
    classes: [internal]            # keep until the server's runner is v0.16.0 or newer
```

**Fix:** the platform's operator updates the runner of the server; until then the app cannot have what the message names (visitor login, data files, public pages, addresses in domains), and keeps classes in data.
