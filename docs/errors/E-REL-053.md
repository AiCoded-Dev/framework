# E-REL-053: visitor login built with an older framework

The app's permission list has `visitors`, so visitors sign in to the site, and the app was built with a framework older than v0.26.0, the first that knows visitors, or with a pre-release of any version, such as v0.27.0-rc.1 or the version Go gives a commit without a tag, or the publish records no framework version. A release and a preview of such a publish are refused before anything runs, and no approval card overrides it; the version that runs now keeps running. The message names the framework version of the publish. See [the permission list](../guides/permission-list.md).

**Fix:** update aicoded.dev/framework to v0.26.0 or newer, run aicoded generate, and publish again
