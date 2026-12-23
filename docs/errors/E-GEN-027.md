# E-GEN-027: value in an attribute that loads code

A `{{ }}` is in an attribute of `<script>`, `<base>`, `<meta>`, `<link>`, `<object>`, `<embed>`,
`<applet>` or an SVG animation element (`<animate>`, `<set>`, `<animateMotion>`,
`<animateTransform>`), or in `srcdoc`, `srcset`, `imagesrcset` or `http-equiv` on any element.
These attributes load code, change how the page is read or set other attributes, so their values
are fixed in the template.

Search engines and sharing previews read a few tags that may take values:

- `content` of a `<meta>` whose only other attribute is `name="description"` or `name="robots"`,
  or `property=` one of `og:title`, `og:description`, `og:type`, `og:locale`,
  `og:locale:alternate`, `og:site_name`, `og:image:alt`, `og:image:width`, `og:image:height`,
  `twitter:card`, `twitter:title`, `twitter:description`, `twitter:image:alt`, and, as a URL,
  `og:url`, `og:image` and `twitter:image`;
- `href`, as a URL, and `hreflang` of a `<link rel="canonical">` or `<link rel="alternate">` with
  no other attribute.

The name, property and `rel` are fixed and in lower case; `ssr:if` and `ssr:for` do not count as
attributes, so a list such as `og:locale:alternate` can be written with a loop. Twitter reads its
`twitter:` tags under `property` as well as `name`; only `property` takes them here. A URL value
that is not http, https, mailto or a path becomes `about:invalid#aicoded-unsafe-url`; search
engines and sharing previews need a whole address, such as `https://events.example/spring`, which
`web.AbsURL(r, "/spring")` makes in a hook on the host the request came to. A live value in these
tags is E-GEN-034. See [Add search and sharing tags](../tasks/search-and-sharing-tags.md).

```html
<meta property="og:title" content="{{ event.Title }}">
<link rel="canonical" href="{{ canonical }}">
```

**Fix:** use a fixed value for this attribute; on a `<meta>` or `<link>`, put the value in
`content` of `<meta property="og:title">` or `href` of `<link rel="canonical">`, or write the
attribute without `{{ }}`
