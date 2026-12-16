# E-GEN-059: not possible on the error page

`errorpage/index.html` is the app's error page. It shows to everyone who gets an error, in place of
the page that failed, and it has no address of its own, so it takes no forms, calls or live values.
`aicoded generate` refuses these there: `<ssr:access>`, `<ssr:content/>`, `<ssr:form>`, `<ssr:call>`,
an `<ssr:var>` with `reactive` or `client-writable`, `ssr:bind`, and a method `Guard` in a Go file of
`errorpage/`, which nothing would call.

The error page has `<ssr:var>`, `ssr:if`, `ssr:for` and `<ssr:assets/>` as a page has, and reads the
error as `failure`:

```html
<h1 ssr:if="failure.Status == 404">No such page</h1>
<h1 ssr:else>{{ failure.Title }}</h1>
<p>{{ failure.Message }}</p>
```

`failure` has the fields `Status`, `Title`, `Message` and `Path`. A variable of the error page cannot
have that name: E-GEN-042. Its Go files cannot import what reaches the app's data: E-LINT-015.

`errorpage` itself must be a folder of the app. A symbolic link with that name is refused too, since
the generator neither follows it nor writes through it.

**Fix:** keep `<ssr:var>`, `ssr:if`, `ssr:for` and `<ssr:assets/>` in `errorpage/index.html`, and move
the rest to a page under `pages/`; remove a `Guard` method; make a linked `errorpage` a folder of the
app
