# E-GEN-034: live value in `<title>`, `<textarea>` or a search tag

A `{{ }}` inside `<title>` or `<textarea>` reads a variable declared with `reactive="true"`.
The page updates a live value through an element around it, and `<title>` and `<textarea>`
hold only text, so that element would show as text. To keep a `<textarea>` in step with a
variable, give it `ssr:bind` instead.

The same holds for the search and sharing tags that take values (E-GEN-027): `content` of a
`<meta>`, and `href` and `hreflang` of a `<link rel="canonical">` or `<link rel="alternate">`.
The page writes these tags once, when it loads, and that is when search engines and sharing
previews read them, so such a tag may neither read a live variable nor sit inside an `ssr:if` or
`ssr:for` that changes with one.

**Fix:** show the value elsewhere, or drop `reactive="true"`
