package filestore_test

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"sync/atomic"
	"time"

	"aicoded.dev/framework/filestore"
	"aicoded.dev/framework/telemetry"
	"aicoded.dev/framework/web/form"
)

var invoices *filestore.Store // the store Open returned in OnStart

// Open a store once, in OnStart, and keep it in the app's deps for every page. A store is an
// fs.FS.
func ExampleOpen() {
	onStart := func(ctx context.Context) error {
		var err error
		invoices, err = filestore.Open(ctx, "invoices") // filestore:invoices in the permission list
		if err != nil {
			return err
		}
		files := 0
		err = fs.WalkDir(invoices, ".", func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files++
			}
			return err
		})
		if err != nil {
			return err
		}
		fmt.Println(files, "invoices")
		return nil
	}
	_ = onStart
}

// WriteFile stores an uploaded file, here in a form's Process hook, under a name the app chooses.
// The file appears, whole, only when the write succeeds, and replaces a file of that name. Check
// the upload's name, size and content first, as the guide guides/forms says.
func ExampleStore_WriteFile() {
	process := func(upload *form.FileHeader) error {
		f, err := upload.Open()
		if err != nil {
			return err
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			return err
		}
		if err := invoices.Mkdir("2026"); err != nil {
			return err
		}
		return invoices.WriteFile("2026/42.pdf", data)
	}
	_ = process
}

// rentsName and rentsSHA256 are the name and sha256 of the data file that .aicoded/files.json
// pins in the store snapshots, as aicoded files put printed them.
const rentsName, rentsSHA256 = "2026-12/rents.csv", "3a7bd3e2360a3d29eea436fcfb7e44c735d117c42d1c1835420b6b9942dd4f1b"

// loadEvery is how often the app looks for its data file until it has loaded it.
const loadEvery = 5 * time.Minute

// Rents is the median monthly rent of each region, read from the data file.
type Rents map[string]int

// Deps is what an app's pages share, as deps.Deps is in an app: the store of the data file, and
// the rents once they are loaded.
type Deps struct {
	snapshots *filestore.Store
	rents     atomic.Pointer[Rents]
}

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

// Rents returns the rents, and false until they are loaded.
func (d *Deps) Rents() (Rents, bool) {
	r := d.rents.Load()
	if r == nil {
		return nil, false
	}
	return *r, true
}

// errNotPinned is the error of a data file whose sha256 is not the one the app pins.
var errNotPinned = errors.New("the data file is not the one the app pins")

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
	rents, err := parseRents(in)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(io.Discard, in); err != nil {
		return nil, err
	}
	if hex.EncodeToString(h.Sum(nil)) != rentsSHA256 {
		return nil, errNotPinned
	}
	return rents, nil
}

// parseRents reads the rents from CSV rows of a place and its rent.
func parseRents(in io.Reader) (Rents, error) {
	r := csv.NewReader(in)
	r.FieldsPerRecord = 2
	rents := Rents{}
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return rents, nil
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
}

// rentsGzName and rentsGzSHA256 are the name and sha256 of a data file uploaded compressed with
// gzip, as aicoded files put printed them: the sha256 is the compressed file's.
const rentsGzName, rentsGzSHA256 = "2026-12/rents.csv.gz", "9c56cc51b374c3ba189210d5b6d4bf57790d351c96c47c02190ecf1e430635ab"

// maxRents is the most that the compressed data file may unpack to: above the size of the table,
// and chosen so that the rents it holds fit in the app's memory limit.
const maxRents = 256 << 20

// errTooLarge is the error of a compressed data file that unpacks to more than maxRents.
var errTooLarge = errors.New("the data file unpacks to more than the app reads")

// readRentsGz reads a data file uploaded compressed: it hashes the compressed bytes as they
// stream from the store, unpacks them on the way, reads at most maxRents bytes of what they unpack
// to, and returns the rents once the file's sha256 is the pinned one.
func readRentsGz(snapshots *filestore.Store) (Rents, error) {
	f, err := snapshots.Open(rentsGzName)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	in := io.TeeReader(f, h)
	zr, err := gzip.NewReader(in)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	unpacked := &io.LimitedReader{R: zr, N: maxRents + 1}
	rents, err := parseRents(unpacked)
	if unpacked.N == 0 {
		return nil, errTooLarge
	}
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(io.Discard, in); err != nil {
		return nil, err
	}
	if hex.EncodeToString(h.Sum(nil)) != rentsGzSHA256 {
		return nil, errNotPinned
	}
	return rents, nil
}

// Open streams a file from the store, so that a large data file is read piece by piece. Load a
// data file that .aicoded/files.json pins in the background, and serve pages without it until it
// is there, as the task tasks/ship-data-files shows. The example only compiles: it needs the
// runner of a running app.
func ExampleStore_Open() {
	var d Deps
	_ = d.Start
	_ = d.Rents
	_ = readRentsGz
}
