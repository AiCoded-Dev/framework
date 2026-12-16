# Offer a CSV download

Let people save what a page lists as a file that opens in a spreadsheet. The example is
event-signup, where organisers save the sign-ups listed at `/admin` as `signups.csv`, from a page of
its own at `/admin/csv`.

## Steps

1. Make a page for the file. Its template holds only the access rule, since the page never shows:

   <!-- code: examples/event-signup/pages/admin/csv/index.html -->
   ```html
   <ssr:access role="organisers"/>
   ```

   The rules and `Guard`s on its path run before the file is made, as for any page. A
   `guard="true"` on the page of a record, such as `/invoices/42`, covers the file below it,
   `/invoices/42/csv`. A file of one record whose page stands alone declares its own.
2. In the page's `Data`, write the file in memory and return it with `web.Download`:

   <!-- code: examples/event-signup/pages/admin/csv/dataprovider.go DP.Data -->
   ```go
   // Data ends the request with every sign-up as signups.csv.
   func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, _ *RouteData) error {
   	signups, err := p.d.Signups(ctx)
   	if err != nil {
   		return err
   	}
   	rows := [][]string{{"Name", "Email address", "Session", "Signed up"}}
   	for _, s := range signups {
   		rows = append(rows, []string{typed(s.Name), typed(s.Email), s.Session.Label(), s.Created.Format("2006-01-02 15:04 UTC")})
   	}
   	file := bytes.NewBufferString(byteOrderMark)
   	if err := csv.NewWriter(file).WriteAll(rows); err != nil {
   		return err
   	}
   	return web.Download("signups.csv", file.Bytes())
   }
   ```

   - Opening the address always saves the file and never shows it. Its type comes from the extension
     of the name: `.csv`, `.xlsx`, `.pdf` and some others have their own, and `.html`, `.svg` and
     `.js` go out as plain bytes; see [the web API](../guides/web-api.md).
   - Any other error ends the request as on a page, such as `web.NotFound()`.
   - The file starts with the byte-order mark, `"\ufeff"`, which `byteOrderMark` holds. Without
     it Excel reads the file in the computer's old encoding, and shows `João` as `JoÃ£o`.
   - The name is a file name of at most 255 bytes, with no `/` (E-WEB-008), and the file at most
     32 MiB (E-WEB-009).
3. In text that people typed, put a `'` before a `=`, `+`, `-` or `@` that can start a cell. A
   spreadsheet runs such a cell as a formula, on the computer of the person who opens the file. In
   many countries a spreadsheet splits the file at `;` and not at the comma, and quotes do not stop
   it. So the name `Ann;=1+1` starts a cell too, and the example looks after each `;`, tab and line
   end as well as at the start. That covers a spreadsheet that splits the file at a comma, a `;` or a
   tab, and no other sign:

   <!-- code: examples/event-signup/pages/admin/csv/dataprovider.go formula -->
   ```go
   // formula matches what makes a spreadsheet run a cell, its first sign, wherever a cell can start in a
   // text: at the start, and after a ";", a tab or a line end, where a spreadsheet may split the file.
   var formula = regexp.MustCompile(`((?:^|[;\t\r\n])[\s"]*)([=+\-@])`)
   ```

   <!-- code: examples/event-signup/pages/admin/csv/dataprovider.go typed -->
   ```go
   // typed returns the text s, which a visitor typed, with a "'" before each sign that a spreadsheet
   // would run.
   func typed(s string) string { return formula.ReplaceAllString(s, "$1'$2") }
   ```

4. Link to the page, as to any other: `<a href="/admin/csv">Save as a file</a>`.
5. Run `aicoded generate`. It adds the page to the `access` section of the permission list. A new
   download on a public page is a new public page, so its release needs an approval card.

## Variations

- **An address that ends in the file's name**, such as `/prices/prices.csv`: make the folder
  `pages/prices/s_file/`, and in its `Data` return `web.NotFound()` unless `r.URLParam("file")` is
  `prices.csv`. Behind a sign-in, the page's `<ssr:access>` then needs `shared="true"` or
  `guard="true"`, as `s_file` is a parameter (E-GEN-054).
- **A file that depends on what people choose**: return `web.Download` from the `Process<Form>` of a
  form. It never comes from a `Guard`, a `DefaultRoute` or a page call (E-WEB-010).
- **A public file that rarely changes**: set an `ETag`, and browsers download it again only when it
  changed; see [caching](../guides/caching.md).
- **A stored file**: read it from the file store in `Data`; see [file
  stores](../guides/file-stores.md).

## Check it

- `aicoded check` generates, builds, vets, lints and tests the app.
- In `aicoded dev`, sign up at `/signup` with the name `=1+1`. Choose a persona with the role
  `organisers` at `/_aicoded/persona`, open `/admin` and follow the link: the browser saves
  `signups.csv`, which holds `'=1+1`.
- A persona without the role gets 403 at `/admin/csv`, and no file.

On the platform, a runner from v0.25.0 does not count a download as a page view.

## See also

- [Routing](../guides/routing.md): what a hook may return to end a request.
- [List rows from the database](list-from-database.md): the page that the file belongs to.
- [E-WEB-008](../errors/E-WEB-008.md), [E-WEB-009](../errors/E-WEB-009.md) and
  [E-WEB-010](../errors/E-WEB-010.md): a bad name, a file too large and the wrong place.
- [event-signup](../../examples/event-signup): the whole app.
