# Make your own error page

Show the app's own page, with a way back into the app, in place of the framework's short error page.
The example is event-signup, whose error page says what went wrong and links to the sign-up form.

## Steps

1. Make the folder `errorpage/` next to `pages/`, and in it `index.html`. No layout is around it, so
   it writes the whole document, with an `<ssr:assets/>` of its own when it has styles or a script:

   <!-- code: examples/event-signup/errorpage/index.html -->
   ```html
   <!doctype html>
   <html lang="en">
   <head>
   <meta charset="utf-8">
   <meta name="viewport" content="width=device-width, initial-scale=1">
   <title>{{ failure.Title }}</title>
   <ssr:assets/>
   </head>
   <body>
   <main>
   <h1>{{ failure.Title }}</h1>
   <p>{{ failure.Message }}</p>
   <p><a href="/signup">Sign up for the open day</a></p>
   </main>
   </body>
   </html>
   ```

   `failure` is the error that the page shows:

   | Field | What it is |
   |---|---|
   | `failure.Status` | the status, such as 404 |
   | `failure.Title` | the status in words, such as `Not Found` |
   | `failure.Message` | what `web.Error` said, or the framework's own words, such as "This page does not exist." |
   | `failure.Path` | the path that was asked for |

   An error that is not meant for people shows as "Something went wrong."; what it was is in the log.
2. Give it styles in `errorpage/index.css`. The example takes those of its pages:

   <!-- code: examples/event-signup/errorpage/index.css -->
   ```css
   @import "../pages/index.css";
   ```

3. Run `aicoded generate`. It writes `errorpage/dataprovider.go`, whose `Data` returns nil. That is
   enough: the template reads `failure` itself. The example's says so:

   <!-- code: examples/event-signup/errorpage/dataprovider.go DP -->
   ```go
   // DP provides the app's error page. Anyone on the internet may get it, so it shows nothing from
   // the database or the viewer.
   type DP struct{ d *deps.Deps }
   ```

4. Keep everything on it fit for everyone, as on a public layout: anyone may get an error. Show no
   names, records or counts. On a public page, and on an address that matches no page, there is no
   viewer; after a 403 on a page behind sign-in, `auth.Viewer(ctx)` is the person who was refused.

## Variations

- **Other words for one status**: use `ssr:if`.

  ```html
  <h1 ssr:if="failure.Status == 404">We cannot find this page</h1>
  <h1 ssr:else>{{ failure.Title }}</h1>
  ```

- **A value of your own**, such as a phone number from the settings: declare it with `<ssr:var>`,
  and fill it in `Data`. `Data` and the template have 2 seconds together, and everything `Data`
  waits for must get its `ctx`. When a value is missing, log a fixed text, leave the value empty and
  return nil: after an error, a panic or more time, the framework's error page shows, and E-WEB-011
  is in the log.
- **No forms, calls, live values or access rule**: the error page has no address, so
  `aicoded generate` refuses them there (E-GEN-059).
- **The framework's page again**: delete the whole folder `errorpage/`, its `dataprovider.go`
  included, and run `aicoded generate`.

It shows for every error of a page: an address that matches no page, a viewer who may not open it, a
form that was refused, and an error of a hook. It does not show for scripts, styles and images, for
live connections and page calls, nor for the pages of the runner itself, such as the one for too
many requests.

## Check it

- `aicoded check` generates, builds, vets, lints and tests the app.
- In `aicoded dev`, open `/nowhere`: your page shows, and the status is 404.
- Choose a persona without the role `organisers` at `/_aicoded/persona`, and open `/admin`: your
  page shows "You do not have access to this page."

## See also

- [Routing](../guides/routing.md): the errors that a hook returns.
- [The request pipeline](../guides/request-pipeline.md): when the error page runs, and what it gets.
- [Assets](../guides/assets.md): styles, scripts and images.
- [E-GEN-059](../errors/E-GEN-059.md) and [E-WEB-011](../errors/E-WEB-011.md): what the error page
  cannot have, and an error page that failed.
- [event-signup](../../examples/event-signup): the whole app.
