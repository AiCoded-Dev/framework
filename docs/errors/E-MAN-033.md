# E-MAN-033: a page for signed-in people with no internal audience

The permission list (`aicoded.yaml`) says `public: true` under `audience`, lists no one under `internal`, and has an entry of the `access` section that is not public. Anyone on the internet may open the public pages, but every other page is only for the company's own people, who sign in; with no one under `internal`, no one could open it. The problem is at the entry's path.

```yaml
audience:
  public: true                     # the public pages
  internal: [group:<name>]         # who signs in to the other pages; or [everyone]
```

See [access](../guides/access.md).

**Fix:** list who signs in under `audience`, such as `internal: [everyone]` or `[group:<name>]`, or make the page public with `<ssr:access role="public">` and run `aicoded generate`
