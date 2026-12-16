# E-WEB-010: download from the wrong place

A `Guard`, a `DefaultRoute` or a page call returned `web.Download`. A `Guard` and a `DefaultRoute` run
before the page is settled, and a call answers a script on the page, so none of them can send a file.
The framework logs this error and answers with 500, and no part of the file leaves the app.

**Fix:** return `web.Download` from the `Data`, `Init<Form>` or `Process<Form>` of a page. From
index.ts, send the browser to that page with `location.assign("/path")`.
