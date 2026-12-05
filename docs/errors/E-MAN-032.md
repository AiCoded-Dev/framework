# E-MAN-032: public pages with calls between apps

The permission list (`aicoded.yaml`) says `public: true` under `audience` and its `services` section lists functions the app calls in other apps, or serves to them. An app with public pages may neither call other apps nor serve calls from them.

See [access](../guides/access.md).

**Fix:** remove the calls to other apps and the app's `rpc` package, or move the public pages to an app of their own, then run `aicoded generate`
