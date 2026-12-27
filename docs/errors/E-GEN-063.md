# E-GEN-063: `visitor="optional"` on a layout

`visitor="optional"` lets a public page learn who the visitor is when one is signed in. It is
declared on the page itself, and then holds for the whole request, the layouts above included. A
layout, a template with `<ssr:content/>` and pages below it, only redirects to one of those pages,
so there it would seem to cover them and would not.

```html
<!-- pages/index.html: the layout -->
<ssr:access role="public"/>
<!-- pages/prices/index.html: a page that may greet a signed-in visitor -->
<ssr:access role="public" visitor="optional"/>
```

A template without `<ssr:content/>` may have it, also with pages below, and so may one with
`<ssr:content/>` and no pages below: each is a page. Write it only where the page shows something
about the visitor, since it keeps the page out of every cache.

The error is at the layout's `<ssr:access>`. See [access](../guides/access.md).

**Fix:** write `visitor="optional"` on each public page that needs it, and `role="public"` alone on
the layout
