# E-MAN-028: a public page in an app that is not open to anyone

An entry of the `access` section of the permission list (`aicoded.yaml`) has `public: true`, a page open to anyone on the internet, but `audience` does not say `public: true`. An app has public pages only when its audience says so. The problem is at the entry's path.

`public` is a reserved role name: `<ssr:access role="public"/>` opens a page to anyone on the internet. An app written before public pages existed that named a role of its own `public` now gets this error. Keep such a page private: give it another role name, in its `<ssr:access>` and in the company login, and run `aicoded generate`. Add `public: true` under `audience` only when the page is meant for anyone on the internet:

```yaml
audience:
  public: true                     # anyone on the internet may open the public pages
```

The sitemap, `/sitemap.xml`, is open to anyone on the internet too: `aicoded generate` writes it as
public when the root page's data provider has a `Sitemap` method. On that entry the error says
that the sitemap is open to anyone on the internet. Add `public: true` under `audience` when the
app is meant to have public pages, or remove the `Sitemap` method from `pages/dataprovider.go` and
run `aicoded generate`.

`aicoded generate` writes the sitemap's entry as `"/sitemap.xml": {public: true}` and nothing else.
Any other shape of that entry, such as `require`, `guard`, `shared`, `calls` or `public: false`, is
this error too, saying that the entry is written by `aicoded generate`: run it again and do not
edit the entry.

See [access](../guides/access.md).

**Fix:** if the page must stay private, give it a role other than `public` in its `<ssr:access>` and run `aicoded generate`; only if it is meant for anyone on the internet, add `public: true` under `audience`; for the sitemap, set `public: true` under `audience`, or remove the `Sitemap` method from `pages/dataprovider.go`; for an edited `/sitemap.xml` entry, run `aicoded generate` and do not edit it
