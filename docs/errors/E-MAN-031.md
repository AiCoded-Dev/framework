# E-MAN-031: public pages with an outside source

The permission list (`aicoded.yaml`) says `public: true` under `audience` and lists a `connector:` source in `data`. An app with public pages may not read an outside source, such as a company system, so that nothing from it can reach a page open to anyone on the internet. The problem is at the source.

See [access](../guides/access.md).

**Fix:** remove the `connector:` source from `data`, or move the public pages to an app of their own
