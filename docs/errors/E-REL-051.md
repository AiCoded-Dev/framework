# E-REL-051: visitor login is not offered where the app runs

The app's permission list has `visitors`, so visitors sign in to the site. Visitor login works on
Hosted by us, not yet In your own cloud, and the apps of this organisation run In your own cloud. A
publish whose list has `visitors` fails there when the platform decides on its release, at the end
of the delivery pipeline; a release, a request for the release of a held publish and a preview are
refused the same way, and no approval card overrides it. The version that runs now keeps running.

```yaml
visitors:                          # refused In your own cloud
  login: aicoded
```

Pages open to anyone on the internet, without visitor login, work In your own cloud too. See
[the permission list](../guides/permission-list.md) and [access](../guides/access.md).

**Fix:** remove visitors from aicoded.yaml and make the visitors' pages public or for employees, run aicoded generate, and publish again; or ask the platform's operator whether the organisation's apps can run on Hosted by us
