# E-GEN-056: `role="public"` together with other rules

`role="public"` opens the page to anyone on the internet, signed in or not, so it stands alone:
the template's `<ssr:access>` lists `public` with other roles or with `*`, or adds `guard="true"`
or `shared="true"`. A visitor who is not signed in has no roles and no identity a `Guard` could
check, and everyone sees every record of a public page. Pages for signed-in people go in another
folder, with their own `<ssr:access>`.

```html
<!-- pages/events/index.html: anyone may open it -->
<ssr:access role="public"/>
<!-- pages/admin/index.html: only organisers -->
<ssr:access role="organisers"/>
```

The error is at the template's `<ssr:access>`. See [access](../guides/access.md).

**Fix:** write `role="public"` alone, without other roles, `guard="true"` or `shared="true"`; put
pages for signed-in people in another folder
