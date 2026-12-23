# Scripts, styles and images

A page's script is `index.ts` and its styles `index.css`, next to its template. `aicoded
generate` builds them with esbuild, which is built into `aicoded`, copies the page's images, and
embeds everything in the app, so there is no Node.js, npm or `node_modules` and no build step of
your own.

## The files

```text
pages/
  index.html
  index.css          styles of the layout, loaded on every page inside it
  home/
    index.html
    index.ts         the home page's script
    logo.svg         an image the template shows
  robots.txt         optional: served at /robots.txt
  favicon.ico        optional: served at /favicon.ico
errorpage/           optional: the app's error page, with an index.ts, index.css and images of its own
assets/
  team.png           an image any page shows as /assets/team.png
```

- `index.ts` is TypeScript. The build removes the types without checking them; your editor
  checks them.
- `index.css` is plain CSS. Native nesting works and is lowered for older browsers.
- A script or a style imports only files of the app, in its `pages/`, `errorpage/` and `assets/`
  folders, by a relative path such as `./label`. Packages, files in a `node_modules` folder and URLs
  are refused, since code from outside would skip the security checks (E-GEN-036). `tsconfig.json`
  is ignored.
- A page with live values or calls also gets a generated `reactive_gen.ts`, which its
  `index.ts` imports as `./reactive_gen`; see the [TypeScript API](typescript-api.md).
- The build targets Chrome 111, Firefox 115 and Safari 16.4, minifies everything and writes no
  source maps.

## Loading them

`<ssr:assets/>` writes the `<link rel="stylesheet">` and `<script defer>` tags of its own page
and of every page shown inside it, each once. Put it in the `<head>` of the top layout, usually
`pages/index.html`:

```html
<head>
<meta charset="utf-8">
<ssr:access role="*"/>
<title>People</title>
<ssr:assets/>
</head>
```

- A page whose scripts or styles no `<ssr:assets/>` would write is refused (E-GEN-050): it
  needs one in its own template or in a layout above it. A page below a gate is not shown inside
  the gate, so the gate's `<ssr:assets/>` does not count for it.
- No layout is around the app's error page, so `errorpage/index.html` needs its own
  `<ssr:assets/>`. To give it the styles of the pages, import them in `errorpage/index.css`, with
  `@import "../pages/index.css";`.
- `<ssr:assets/>` cannot be inside `ssr:if` or `ssr:for` (E-GEN-051), or inside a live part of the
  page (E-GEN-046).
- On a page with live values or calls, it also writes the framework's own script and styles for
  the live connection.
- Scripts run in the order of the tags, after the page is parsed: a layout's script before the
  script of the page inside it.

## Images

An `<img src>` that names a file next to the template, such as `src="logo.svg"`, or
`src="/assets/<file>"` in the app's `assets/` folder, is copied into the app with a hash in its
name, and the tag points at the copy.

- Only images and fonts are copied: `.gif`, `.ico`, `.jpeg`, `.jpg`, `.png`, `.svg`, `.webp`,
  `.woff` and `.woff2`, so a source file is never published by mistake.
- A file that is missing, outside `pages/`, `errorpage/` and `assets/`, or not one of these is
  refused (E-GEN-035). Its folder and file names use letters, digits, spaces and
  ``!#$%&()+,-.=@[]^_{}~``.
- Images and fonts that `index.css` names with `url()` are copied the same way.
- A source computed with `{{ }}`, one that starts with a scheme such as `https:` or with `//`,
  and any other path starting with `/` are left as they are. The page's Content-Security-Policy
  loads images only from the app and from `data:` URLs, so a browser shows no image from another
  site.

## robots.txt and favicon.ico

Two files are served at the root of the site, as they are: `pages/robots.txt` at `/robots.txt` and
`pages/favicon.ico` at `/favicon.ico`. No other name is. `aicoded generate` copies them to
`pages/assets_gen/root/`.

<!-- code: examples/event-signup/pages/robots.txt -->
```text
User-agent: *
Disallow: /admin

Sitemap: https://event-signup.acme.apps.aicoded.cloud/sitemap.xml
```

- `robots.txt` is UTF-8 text of at most 500 KiB, and `favicon.ico` an ICO file of at most 1 MiB
  (E-GEN-058).
- A `Sitemap:` line names the app's [sitemap](../tasks/sitemap.md) by its whole address. The file
  is the same on every host, so write the address search engines should use: the app's own, such
  as `https://event-signup.acme.apps.aicoded.cloud/sitemap.xml`, or the first under `domains` in
  the permission list.
- **`robots.txt` protects nothing.** It asks search engines and other crawlers to stay away from an
  address, and tells anyone who reads it that the address exists. Who may open a page is for its
  [access rule](access.md) to say.
- In an app with public pages, anyone on the internet reads the two files while the public pages are
  open, with no sign-in, except in a preview, where viewers sign in. In any other app they need the
  sign-in, as everything does.
- When the app has such a file, it wins over a page `/{name}` at the root. On the platform, a runner
  older than v0.25.0 still asks visitors to sign in for the two addresses when that page needs a
  sign-in.
- They are sent with an `ETag` and `Cache-Control: no-cache`, so a browser asks each time whether
  its copy is current. The runner on the platform makes that `no-store` for a signed-in viewer of an
  app with no public page, or of one whose public pages are switched off, and `private, no-cache` at a
  preview of an app with public pages. A runner from v0.25.0 does not count a request for them as a
  page view.

## How they are served

The build writes to `pages/assets_gen/`, for `errorpage/` too, and the generated
`pages/assets_gen.go` embeds that folder in the app binary. Both are committed, like every generated
file. The app serves them at `/_aicoded/assets/<path>`:

- with `Cache-Control: public, max-age=31536000, immutable`, since each name holds a hash of the
  content, and an `ETag`; the runner marks them `private` for a signed-in viewer and at a preview;
- gzipped for scripts, styles and SVG when the browser accepts it;
- to `GET` and `HEAD` only.

`aicoded dev` builds them again when a file changes. To build them yourself, run
`aicoded generate`.

## The Content-Security-Policy

Every page carries this policy, which the app sets and a hook cannot change:

```text
default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'
```

No inline script, inline style or code from another site runs, and no other site can frame the
page. That is why the generator refuses `<script>` bodies, `<style>`, `style` and `on…`
attributes: they would not run anyway.

## See also

- [TypeScript API](typescript-api.md): what a page's script can do with its live values and calls.
- [Template syntax](template-syntax.md): what the generator refuses in a template.
- [Make your own error page](../tasks/own-error-page.md): `errorpage/` and its styles.
- [people/pages/index.css](../../examples/people/pages/index.css): the people example's styles,
  with native nesting.
