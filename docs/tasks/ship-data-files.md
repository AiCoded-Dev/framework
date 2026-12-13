# Ship data files

Give an app data that is prepared elsewhere and that it only reads, such as statistics of several
hundred MiB, as data files: you upload each file with `aicoded files put`, the commit pins it, and
the publish's preview, then its release, copies it into one of the app's file stores. The example
loads a table of rents, `2026-12/rents.csv` in the store `snapshots`, in the background, and its
pages say that the data is being prepared until it is loaded. Data files are only for apps Hosted
by us for now: In your own cloud, the upload is refused (E-PUB-031).

## Steps

1. Declare the store in the permission list, under `data`: `- source: filestore:snapshots`. The
   app must have been published once, which makes you its owner, before its first data file
   (E-PUB-019).
2. Upload the file and pin it, in the app's folder:

   ```sh
   aicoded files put snapshots ./rents.csv 2026-12/rents.csv
   ```

   It uploads the file into the app's uploads on the platform, copies it into the store of the
   `aicoded dev` that runs for the app's folder, or for the folder `--dev <folder>` names, such as
   a workspace above the app, and pins it in `.aicoded/files.json`, with its size and sha256, and
   prints the sha256.
   A broken upload continues where it stopped when you run the command again. Pin new data under
   a new name, such as `2026-12/rents.csv` after `2026-11/rents.csv`: a name always holds the same
   content (E-FILE-005, E-PUB-033).
3. Write the name and the sha256 into the app's code, so that it reads only the data it pins:

   <!-- code: filestore/example_test.go rentsName -->
   ```go
   // rentsName and rentsSHA256 are the name and sha256 of the data file that .aicoded/files.json
   // pins in the store snapshots, as aicoded files put printed them.
   const rentsName, rentsSHA256 = "2026-12/rents.csv", "3a7bd3e2360a3d29eea436fcfb7e44c735d117c42d1c1835420b6b9942dd4f1b"
   ```

4. Keep the store and the loaded data in `Deps`. The data is behind an `atomic.Pointer`, since
   the pages read it while it loads:

   <!-- code: filestore/example_test.go Deps -->
   ```go
   // Deps is what an app's pages share, as deps.Deps is in an app: the store of the data file, and
   // the rents once they are loaded.
   type Deps struct {
   	snapshots *filestore.Store
   	rents     atomic.Pointer[Rents]
   }
   ```

5. Open the store in `Start`, and load the file in the background, so that the app starts, and
   its pages serve, without it. The delivery pipeline's simulated attacks and `aicoded dev` on
   another person's computer run the app with no data files; in a preview or a release, the file
   is in the store when the app starts. Never fail `Start` for a missing data file.

   <!-- code: filestore/example_test.go Deps.Start -->
   ```go
   // Start opens the store and loads the data file in the background, so that the app starts, and
   // its pages serve, before the data file is in the store.
   func (d *Deps) Start(ctx context.Context) error {
   	snapshots, err := filestore.Open(ctx, "snapshots")
   	if err != nil {
   		return err
   	}
   	d.snapshots = snapshots
   	go d.watch(ctx)
   	return nil
   }
   ```

   <!-- code: filestore/example_test.go loadEvery -->
   ```go
   // loadEvery is how often the app looks for its data file until it has loaded it.
   const loadEvery = 5 * time.Minute
   ```

   <!-- code: filestore/example_test.go errNotPinned -->
   ```go
   // errNotPinned is the error of a data file whose sha256 is not the one the app pins.
   var errNotPinned = errors.New("the data file is not the one the app pins")
   ```

   <!-- code: filestore/example_test.go Deps.watch -->
   ```go
   // watch loads the data file at once and then every loadEvery, until it is done.
   func (d *Deps) watch(ctx context.Context) {
   	t := time.NewTicker(loadEvery)
   	defer t.Stop()
   	for !d.load(ctx) {
   		select {
   		case <-ctx.Done():
   			return
   		case <-t.C:
   		}
   	}
   }
   ```

6. Look for the file with `Stat`. A missing file is no error: try again later. A file with
   another sha256 does not change while the app runs, so stop reading it: only new code that pins
   another file, in its next release, changes what the app should read. An error of the store
   names the file, so record it on a span and never log it (E-LINT-008):

   <!-- code: filestore/example_test.go Deps.load -->
   ```go
   // load loads the data file when the store holds it, and reports whether watch is done: the rents
   // are loaded, or the store holds other content under the name, which a pinned name keeps, so
   // reading it again would find the same. A missing file is no error: the app runs before its
   // preview or release copied it, and in aicoded dev and the simulated attacks it may never come.
   func (d *Deps) load(ctx context.Context) bool {
   	_, span := telemetry.Start(ctx, "rents.load")
   	defer span.End()
   	if _, err := d.snapshots.Stat(rentsName); errors.Is(err, fs.ErrNotExist) {
   		return false
   	} else if err != nil {
   		span.RecordError(err)
   		return false
   	}
   	rents, err := readRents(d.snapshots)
   	if err != nil {
   		span.RecordError(err)
   		return errors.Is(err, errNotPinned)
   	}
   	d.rents.Store(&rents)
   	return true
   }
   ```

7. Read the file with `Open`, which streams it from the runner in pieces of 256 KiB, never with
   `ReadFile`, which takes the whole file into the app's memory. Hash it as it streams, read it
   to its end so that the hash covers all of it, and keep the data only when the sha256 is the
   one the app pins:

   <!-- code: filestore/example_test.go readRents -->
   ```go
   // readRents reads the data file as it streams from the store, hashing it on the way, and returns
   // the rents once the file's sha256 is the pinned one.
   func readRents(snapshots *filestore.Store) (Rents, error) {
   	f, err := snapshots.Open(rentsName)
   	if err != nil {
   		return nil, err
   	}
   	defer f.Close()
   	h := sha256.New()
   	in := io.TeeReader(f, h)
   	r := csv.NewReader(in)
   	r.FieldsPerRecord = 2
   	rents := Rents{}
   	for {
   		rec, err := r.Read()
   		if errors.Is(err, io.EOF) {
   			break
   		}
   		if err != nil {
   			return nil, err
   		}
   		rent, err := strconv.Atoi(rec[1])
   		if err != nil {
   			return nil, err
   		}
   		rents[rec[0]] = rent
   	}
   	if _, err := io.Copy(io.Discard, in); err != nil {
   		return nil, err
   	}
   	if hex.EncodeToString(h.Sum(nil)) != rentsSHA256 {
   		return nil, errNotPinned
   	}
   	return rents, nil
   }
   ```

8. Serve the pages without the data until it is loaded:

   <!-- code: filestore/example_test.go Deps.Rents -->
   ```go
   // Rents returns the rents, and false until they are loaded.
   func (d *Deps) Rents() (Rents, bool) {
   	r := d.rents.Load()
   	if r == nil {
   		return nil, false
   	}
   	return *r, true
   }
   ```

   A page's `Data` sets a flag when the data is not there yet, and returns no error:

   ```go
   rents, ok := p.d.Rents()
   if !ok {
   	data.Preparing = true
   	return nil
   }
   data.Rents = rents
   ```

   and its template says so, with `<ssr:var name="preparing" type="bool"/>`:

   ```html
   <p ssr:if="preparing">Data is being prepared. Try again in a few minutes.</p>
   ```

9. Commit `.aicoded/files.json` with the code, and publish. The preview copies the file into the
   preview's store before the app starts, and the release into the production store. A publish
   that pins a file the app's uploads do not hold, such as one pinned with `--local`, fails
   (E-PUB-030).

## Check it

- `aicoded check` checks `.aicoded/files.json` (E-FILE-004) with the rest of the app.
- `aicoded files ls` shows each pinned file and whether it is uploaded.
- With `aicoded dev` running, the page shows the data within `loadEvery` once
  `aicoded files put` has copied the file; pass `--dev <folder>` when `aicoded dev` runs for a
  folder above the app.
- `aicoded status <id>` shows `Preview trouble:` with a coded reason when the preview could not
  copy a data file, such as E-RUN-024 when the store holds other content under its name.

## See also

- [File stores](../guides/file-stores.md): the rules for data files.
- [Tools](../guides/tools.md): `aicoded files put`, `ls`, `rm` and `drop`.
