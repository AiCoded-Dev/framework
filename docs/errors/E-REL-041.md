# E-REL-041: a runner too old for the permission list

The app's permission list has addresses in `domains`, and the runner of the server the app runs on is older than v0.19.0, the first that serves them; or it has public pages, and the runner is older than v0.18.0, the first that serves those; or it has a data source without `classes`, and the runner is older than v0.16.0, the first that takes such a list; or the runner has not said its version. An older runner does not serve such a list, so the platform does not start the release, or a preview, there; the version that runs now keeps running. The message names what the list has, the server, and its runner's version when the runner reported a released one. A request for the release of a held publish with public pages or addresses is refused the same way, and the publish stays held: ask for its release again once the runner is updated. A *Pre-approved* publish whose release was asked for waits, and goes live by itself once the runner is updated; meanwhile `aicoded status` shows it as `waiting to go live: E-REL-041: the platform is not ready to release it yet; it goes live by itself once the platform's operator fixes it`, the words it shows for any of the platform's setup that stops a release, as E-REL-002 or E-REL-012; a setting with no value (E-REL-022) and a building block the target does not offer (E-REL-011) show their own text. A release without public pages or addresses that needs approval waits at its approval card whatever the runner, and one that is not allowed is refused; the runner is checked when the release goes live. `classes` decide nothing, so keeping them changes no decision: `aicoded check` notes each (E-MAN-026), and the note does not stop a publish.

```yaml
data:
  - source: sqldb
    classes: [internal]            # keep until the server's runner is v0.16.0 or newer
```

**Fix:** the platform's operator updates the runner of the server; until then keep classes in data, and the app cannot have public pages or addresses in domains
