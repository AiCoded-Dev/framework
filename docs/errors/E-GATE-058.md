# E-GATE-058: a public page that recognises visitors

This is a note: it does not stop the publish. It is a reason its release *Needs approval*, and
`aicoded publish` lists it under `Needs approval:` as
`public page <path> learns which visitor is signed in`. The page is public and has
`visitor="optional"` in its `<ssr:access>`, and in the version that runs now it does not: the page
is new, it did not recognise visitors, or the app was never live. The page opens to anyone as
before, but it now gets the name and email of a visitor who is signed in, so whatever the app type
allows, an approver sees it once. A page that is newly public has the note
[E-GATE-051](E-GATE-051.md) too. A public page that stops recognising visitors gives no note. See
[access](../guides/access.md) and [app types](../guides/app-types.md).

```html
<!-- pages/index.html: the home page now greets a signed-in visitor -->
<ssr:access role="public" visitor="optional"/>
```

**Fix:** an approver sees each such page on the approval card; to stay Pre-approved, remove visitor="optional" where the page shows nothing about the visitor
