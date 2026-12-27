# E-GEN-061: a rule for visitors that does not say who may open the page

`role="visitor"` opens a page only to visitors who signed in through visitor login, and
`visitor="optional"` lets a public page learn who the visitor is when one is signed in. A visitor
is never an employee, so the two kinds of rules do not mix. The template's `<ssr:access>` is
refused when:

- `role` lists `visitor` with another role, `*` or `public`, or lists it twice;
- `visitor-role` stands without `role="visitor"`, is empty, or lists `*`, `public`, `visitor` or
  something that is not a lower-case name;
- `visitor` has a value other than `optional`, or stands without `role="public"`.

```html
<!-- any signed-in visitor -->
<ssr:access role="visitor"/>
<!-- a signed-in visitor with one of these visitor roles -->
<ssr:access role="visitor" visitor-role="premium,partner"/>
<!-- anyone; the page may greet a signed-in visitor -->
<ssr:access role="public" visitor="optional"/>
```

`visitor` is a reserved name. An app that has an employee role called `visitor` gives that role
another name, in its `<ssr:access>` and in the company login.

The error is at the template's `<ssr:access>`. See [access](../guides/access.md).

**Fix:** write `role="visitor"` alone, with `visitor-role="a,b"` when only some visitor roles may
open the page, or `role="public" visitor="optional"`; rename an employee role called `visitor`
