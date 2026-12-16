# File stores

A file store keeps the app's files, such as uploaded photos or documents, and the data files
that its releases bring. `filestore.Open(ctx, "photos")` returns the store the permission list
declares as `filestore:photos`; the runner keeps the files, a store holds only this app's files,
and no name can lead out of it.

## Declaring and opening a store

```yaml
data:
  - source: filestore:photos
```

Open it once, like the database, in `OnStart`, and share it through `deps.Deps`:

```go
photos, err := filestore.Open(ctx, "photos")
if err != nil {
	return err
}
```

A store the permission list does not declare fails with E-MAN-011. A store's operations keep the
values of the context `Open` got but not its cancellation, so a store opened at start serves
every request.

## Reading

A `*filestore.Store` is an `fs.FS` with `Stat`, `ReadDir`, sorted by name, and `ReadFile`, so
`fs.WalkDir`, `fs.Glob` and `template.ParseFS` work with it.

```go
data, err := p.d.Photos.ReadFile("alice/portrait.png")
entries, err := p.d.Photos.ReadDir("alice")
```

`Open(name)` returns a file that streams from the runner in pieces of 256 KiB, so a large file
never needs to fit in the app's memory. `ReadFile` reads the whole file into memory: use it only
for small files.

A missing file is an error that `errors.Is(err, fs.ErrNotExist)` matches. The platform's
runner lists at most a bounded folder, so there `ReadDir` of a folder with too many entries, some
thousands, is refused with E-FILE-003: spread many files over folders below it, such as one for
each year.

## Writing

- `WriteFile(name, data)` writes a whole file.
- `Create(name)` returns an `io.WriteCloser`. The file appears, whole, only when `Close`
  succeeds, and then replaces a file of the same name; until then the store is unchanged. Always
  call `Close`.
- `Mkdir(name)` makes a folder and any missing parents. The folder of a file must exist before
  the file is written.
- `Remove(name)` removes a file or an empty folder.
- `Rename(old, new)` moves a file or a folder. It replaces a file at the new name, never a
  folder.

`Create` cannot abandon a write: `Close` keeps what was written so far. For data that can fail
half way, such as an upload, read it whole and check it first, then write it with `WriteFile`,
as the people example does with its photos.

## Data files

Data that the app only reads and that is prepared elsewhere, such as statistics of several
hundred MiB, reaches a store as data files. You upload each one into the app's uploads on the
platform with `aicoded files put`, which pins it in `.aicoded/files.json`; commit that file and
publish. The publish's preview, and then its release, copies each pinned file into its store
before the app starts, checking its sha256. What an upload sends is only bytes: a store of the
running app changes only through a release, which the delivery pipeline and the change record
see. [Ship data files](../tasks/ship-data-files.md) shows the steps and the code, and
[Tools](tools.md), under `aicoded files`, the commands.

```sh
aicoded files put snapshots ./rents.csv 2026-12/rents.csv
```

- **Hosted by us only, for now.** In your own cloud, the platform refuses the upload before any
  byte is sent (E-PUB-031). The app must have been published once, which makes you its owner
  (E-PUB-019).
- **Start without them.** The delivery pipeline's simulated attacks, and `aicoded dev` on another
  person's computer, run the app with none of its data files. Open the store in `OnStart`, load
  the files in the background, and serve every page until they are there, such as with "Data is
  being prepared."; never fail `OnStart` for a missing data file. In a preview or a release, the
  files are in the store when the app starts: the copy runs before, on its own time, not on the 3
  minutes the app has to report that it is ready.
- **Stream them.** A data file is at most 1 GiB. Read it with `Open`, never with `ReadFile`, and
  check its sha256 as you read it.
- **A name always holds the same content.** Pin new data under a new name, such as
  `2026-12/rents.csv` after `2026-11/rents.csv`. `aicoded files put` refuses a store and name
  that `.aicoded/files.json` pins to other content (E-FILE-005), and the platform refuses one that
  an earlier publish pinned to other content, released or not (E-PUB-033): a name pinned by
  mistake is used up.
- **Treat them as read-only, and unpin a file before the app removes or replaces it.** A release
  leaves a pinned file that the store already holds with its sha256, copies back one that is
  missing, and fails when the store holds other content under its name (E-RUN-024): the platform
  never overwrites what a store holds. `aicoded files rm` unpins a file.
- **The platform only adds files.** Unpinning a file never removes it from a store. Remove an old
  data file in the app's code, with `filestore.Remove`, in a commit that no longer pins it.
- **Limits.** `.aicoded/files.json` pins at most 1000 files and 10 GiB in all (E-FILE-004), and
  the app's uploads hold at most 10 GiB (E-PUB-028). An upload stays while the live release, one
  of the last three releases that went live, a release that is starting, the newest publish that
  can still be released or the running preview pins it; any other upload is deleted 30 days after
  it was last pinned or finished, or at once with `aicoded files drop`.
- Data files do not change whether a release is Pre-approved or Needs approval. The change
  record and any approval card list the files pinned and unpinned, with their store, name, size
  and sha256.

`aicoded files put` also copies the file into the store of the `aicoded dev` that runs for the
app's folder, and `--local` does only that, without signing in or uploading. When you run
`aicoded dev` for a folder above the app, such as a workspace of several apps, name that folder
with `--dev <folder>`. A running `aicoded dev` sees the file at once.

## Names

Names are paths inside the store, such as `invoices/2026/42.pdf`: separated by `/`, with no
leading `/`, no empty, `.` or `..` parts, and no part starting with `.aicoded-tmp-`, which the
runner uses for files being written. A name is at most 1024 bytes, each part at most 255 bytes,
with no control characters. The store itself, `.`, cannot be written, removed or renamed
(E-FILE-001). A file is at most 1 GiB (E-FILE-002); a write over it stops and leaves the store
unchanged.

A name a viewer chose is input like any other: check it before you use it, as the people example
does with `^[A-Za-z0-9][A-Za-z0-9 ._-]{0,99}$`. An error of a store carries the file's name, in its
path and often in the runner's message too, and a name may hold personal data. Return the error
as it is: outside `aicoded dev`, the framework logs and traces a store's error without either, by
its operation and kind, such as `fs.PathError write: fs.ErrNotExist`. Never log it yourself:
`aicoded check` refuses a store's error, a file's name and its contents in a log line, a print or
a span (E-LINT-008).

## Showing a stored file

A page can offer a stored file as a download: read the file in the page's `Data` and return it with
`web.Download`. The folder `pages/invoices/n_id/pdf/` is the page `/invoices/42/pdf`:

```go
// Data answers with the invoice. The page's Guard has checked whose it is.
func (p *DP) Data(_ context.Context, r *web.Request, _ web.ResponseWriter, _ *RouteData) error {
	number := strconv.FormatInt(r.URLParamInt("id"), 10)
	data, err := p.d.Invoices.ReadFile(number + ".pdf")
	if errors.Is(err, fs.ErrNotExist) {
		return web.NotFound()
	}
	if err != nil {
		return err
	}
	return web.Download("invoice-"+number+".pdf", data)
}
```

- Opening the address saves the file and never shows it. Its type comes from the extension of the
  name; see [the web API](web-api.md).
- The whole file is in memory, and a download is at most 32 MiB (E-WEB-009).
- The page's access rules and `Guard`s decide who gets the file, as for any page.

Showing a stored file inside a page, such as a photo, comes later: a `{{ }}` URL takes only `http`,
`https` and `mailto`, so a `data:` URL made from a file is replaced. Until then, show a file's name
and size, as the user card of the people example does, with a link to its download.

## Traces

Every operation is a span named `filestore.<operation>`, such as `filestore.write`, with the
attribute `store`. Outside `aicoded dev`, a failed operation records only its status and error
code, such as `not_found` or `invalid_argument E-FILE-001`, since its message names files. See
[telemetry](telemetry.md).

## In aicoded dev

File stores live in the workspace's private state folder, readable by you only:
`~/.local/state/aicoded/<hash>/files/<app>/<store>`, where `<hash>` comes from the folder that
`aicoded dev` runs in. `aicoded dev` refuses to start when others
can read that folder (E-DEV-009).

## See also

- [Forms](forms.md): file inputs and what to check in an upload.
- [The permission list](permission-list.md): the `data` section.
- [people/deps/users.go](../../examples/people/deps/users.go): photos stored with a new user, and
  listed with their sizes.
- [Take a file upload](../tasks/upload-a-file.md): file fields, their checks and a file store.
- [Offer a CSV download](../tasks/offer-a-csv-download.md): a page that answers with a file.
- [Ship data files](../tasks/ship-data-files.md): data files uploaded with `aicoded files put`,
  loaded in the background.
