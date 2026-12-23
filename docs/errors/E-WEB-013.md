# E-WEB-013: sitemap entry that search engines must not get

The `Sitemap` method of the root page's data provider listed an entry that is not a public page.
Every `Path`, alternate `Path` and image path must start with a single `/` and be the path of a
public page, one that anyone on the internet may open; an image may also be a file of the app's
assets, under `/_aicoded/assets/`. A path is refused when it

- names a page behind sign-in, a folder with no page, or a value that a number folder (`n_id`) does
  not take, such as `/items/abc`;
- has a `#`, a `\`, a control character such as a line break, an empty segment (`//`), a `.` or
  `..` segment, an escaped `/`, `\` or `.` (`%2F`, `%5C`, `%2E`), or a last segment `__ws`, the
  page's live connection;
- has a query with a space, a control character, a byte that is not ASCII, or one of `#"<>\` and
  `` ` ``.

A trailing slash is allowed, as the page answers it too.

A language tag must be `x-default`, or letters and digits in groups of 1 to 8 joined by `-`, the
first of 2 or 3 letters, such as `pt` or `en-GB`. A page may list at most 1,000 images.

The framework answers `/sitemap.xml` with 500, so no page that is not public reaches search
engines, and logs the entry's number and field, such as `entry 3 image 0`, never the path.

See [A sitemap of public pages](../tasks/sitemap.md).

**Fix:** list only paths of public pages, as the mux serves them, such as `/en/parishes/alvalade`;
escape a query's values with `url.QueryEscape`; drop a page's images past the first 1,000.
