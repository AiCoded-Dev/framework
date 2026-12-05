# E-GATE-051: a page open to anyone on the internet

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and `aicoded publish` lists it under `Needs approval:`. A page of the app is public, `<ssr:access role="public">`, and is not public in the version that runs now: the page is new, it had an access rule, or the app was never live. Anyone on the internet can open such a page without signing in, so the first release that makes it public always needs an approver, whatever the app type allows. The approval card lists the pages, such as "Open to anyone on the internet: /signup, /prices". A page that stays public in later releases, stops being public or is removed gives no note. See [app types](../guides/app-types.md).

```html
<!-- pages/signup/index.html: a new page anyone on the internet can open -->
<ssr:access role="public"/>
```

**Fix:** an approver sees each page that anyone on the internet can now open on the approval card; once a release with the page has gone live, later releases that keep it public stay Pre-approved
