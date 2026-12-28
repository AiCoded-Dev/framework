package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"aicoded.dev/framework/cmd/aicoded/internal/dev"
	"aicoded.dev/framework/cmd/aicoded/internal/generate"
	"aicoded.dev/framework/cmd/aicoded/internal/pins"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

// progressEvery is how often aicoded files put reports the parts it sent.
var progressEvery = 2 * time.Second

// resumeWait is the wait before the first time aicoded files put starts an upload again after a
// broken connection; it doubles each time.
var resumeWait = time.Second

var sha256Arg = regexp.MustCompile(`^[0-9a-f]{64}$`)

// runFiles runs aicoded files put, ls, rm or drop with the arguments after files, for the app in
// the current folder.
func runFiles(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "put":
			return runFilesPut(args[1:], stdout, stderr)
		case "ls":
			return runFilesLs(args[1:], stdout, stderr)
		case "rm":
			return runFilesRm(args[1:], stdout, stderr)
		case "drop":
			return runFilesDrop(args[1:], stdout, stderr)
		}
	}
	fmt.Fprint(stderr, usage)
	return exitUsage
}

// runFilesPut runs aicoded files put: it checks the file and the name, hashes the file, starts
// its upload, copies it into the aicoded dev store, sends the parts the platform does not hold,
// and pins it in .aicoded/files.json, in that order, so that a refusal changes nothing. --local
// neither starts the upload nor sends parts. --dev names the folder aicoded dev runs for, whose
// dev store gets the copy: the app's folder by default, or a folder above it.
func runFilesPut(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("files put", stderr)
	org := fl.String("org", "", orgUsage)
	local := fl.Bool("local", false, "only copy the file into the aicoded dev store and pin it; upload nothing and do not sign in")
	devDir := fl.String("dev", ".", "the `folder` aicoded dev runs for, the app's folder or a folder above it, whose aicoded dev store gets the copy")
	rest, code, ok := parseArgs(fl, args, 3, 3)
	if !ok {
		return code
	}
	store, file, name := rest[0], rest[1], rest[2]
	devRoot, err := devFolder(*devDir)
	if err != nil {
		return usageError(fl, stderr, err.Error())
	}
	m, err := generate.LoadManifest(".")
	if err != nil {
		return fail(stderr, err)
	}
	stores := m.Stores()
	if !slices.Contains(stores, store) {
		return fail(stderr, errs.New("E-MAN-011", "the store "+quoted(store)+" is not declared in aicoded.yaml",
			"add `- source: filestore:"+platform.Clean(store, 100)+"` to `data` in `aicoded.yaml`"))
	}
	if err := manifest.CheckFileName(name); err != nil {
		return fail(stderr, err)
	}
	p, err := pins.Load(".", stores)
	if err != nil {
		return fail(stderr, err)
	}
	f, size, err := openData(file)
	if err != nil {
		return fail(stderr, err)
	}
	defer f.Close()
	if old, ok := p.Pinned(store, name); ok && old.Size != size {
		return fail(stderr, p.Put(manifest.Pin{Store: store, Name: name, Size: size}))
	}
	var c *platform.Client
	if !*local {
		if c, err = orgClient(".", *org, stdout); err != nil {
			return fail(stderr, err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sha, err := hashData(f, size)
	if err != nil {
		return fail(stderr, err)
	}
	pin := manifest.Pin{Store: store, Name: name, Size: size, SHA256: sha}
	if err := p.Put(pin); err != nil {
		return fail(stderr, err)
	}
	if err := checkPins(p.Pins, stores); err != nil {
		return fail(stderr, err)
	}
	var up platform.FileUpload
	if !*local {
		if up, err = c.StartUpload(ctx, m.App, sha, size, store, name); err != nil {
			return fail(stderr, err)
		}
	}
	if err := copyToDev(f, pin, m.App, devRoot); err != nil {
		return fail(stderr, err)
	}
	if !*local {
		if err := upload(ctx, c, m.App, f, pin, up, stderr); err != nil {
			code := fail(stderr, err)
			if errors.As(err, new(*brokenError)) {
				fmt.Fprintln(stderr, "run aicoded files put again: it continues from the first part the platform does not hold")
			}
			return code
		}
	}
	if err := savePin(pin, stores); err != nil {
		return fail(stderr, err)
	}
	about := fmt.Sprintf("Data file %s (%s, sha256 %s)", platform.Clean(name, 1024), sizeText(size), sha)
	if *local {
		fmt.Fprintln(stdout, about+" is only in the aicoded dev store: it is not uploaded.")
		fmt.Fprintln(stdout, "Pinned it in "+manifest.PinsFile+". Run aicoded files put without --local before you publish.")
		return exitOK
	}
	fmt.Fprintf(stdout, "%s is in the uploads of %s.\n", about, m.App)
	fmt.Fprintf(stdout, "Copied it into the aicoded dev store and pinned it in %s. Commit the file and publish: "+
		"the preview, then the release, copies it into the store %s.\n", manifest.PinsFile, store)
	return exitOK
}

// openData opens the local file of a data file, which must be a regular file of 1 byte to 1 GiB,
// and returns it and its size.
func openData(file string) (*os.File, int64, error) {
	f, err := os.Open(filepath.Clean(file))
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	switch {
	case err != nil:
	case !info.Mode().IsRegular():
		err = errors.New(file + " is not a regular file")
	case info.Size() > manifest.MaxPinSize:
		err = errs.New("E-FILE-002", fmt.Sprintf("%s is %d bytes, over 1 GiB, the most a data file holds", file, info.Size()), platform.Fix("E-FILE-002"))
	case info.Size() == 0:
		err = errs.New("E-FILE-004", file+" is empty, and a data file holds at least 1 byte", platform.Fix("E-FILE-004"))
	}
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	return f, info.Size(), nil
}

// hashData returns the hex sha256 of the size bytes of f.
func hashData(f *os.File, size int64) (string, error) {
	h := sha256.New()
	n, err := io.Copy(h, io.NewSectionReader(f, 0, size))
	if err == nil && n != size {
		err = changed(f)
	}
	return hex.EncodeToString(h.Sum(nil)), err
}

// checkPins returns the E-FILE-004 error of the pin file p would make, as aicoded check finds it.
func checkPins(p manifest.Pins, stores []string) error {
	data, err := manifest.MarshalPins(p)
	if err == nil {
		_, err = manifest.ReadPins(data, stores)
	}
	return err
}

// devFolder returns the absolute path of dir, the folder aicoded dev runs for, which must be the
// current folder or a folder above it.
func devFolder(dir string) (string, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	here, err := filepath.Abs(".")
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(root, here); err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("--dev %.200q is neither the app's folder nor a folder above it", dir)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", fmt.Errorf("--dev %.200q is not a folder", dir)
	}
	return root, nil
}

// copyToDev copies the data file f, which pin pins, into the store of the app in the aicoded dev
// that runs for the folder root: to a temporary file in the store's folder, renamed into place
// once its sha256 is the pin's. The store's folder is opened as an os.Root, so that no symbolic
// link takes the copy outside it.
func copyToDev(f *os.File, pin manifest.Pin, app, root string) error {
	state, err := dev.StateDir(root)
	if err != nil {
		return err
	}
	stateRoot, err := os.OpenRoot(state)
	if err != nil {
		return err
	}
	defer stateRoot.Close()
	storeDir := filepath.Join("files", app, pin.Store)
	if err := stateRoot.MkdirAll(storeDir, 0o700); err != nil {
		return err
	}
	r, err := stateRoot.OpenRoot(storeDir)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll(path.Dir(pin.Name), 0o700); err != nil {
		return err
	}
	tmp := path.Join(path.Dir(pin.Name), dev.TempPrefix+rand.Text())
	w, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), io.NewSectionReader(f, 0, pin.Size))
	switch {
	case err != nil:
	case n != pin.Size || hex.EncodeToString(h.Sum(nil)) != pin.SHA256:
		err = changed(f)
	default:
		err = w.Sync()
	}
	if err = errors.Join(err, w.Close()); err == nil {
		err = r.Rename(tmp, pin.Name)
	}
	if err != nil {
		_ = r.Remove(tmp)
	}
	return err
}

// maxTries is how many times aicoded files put sends the parts of a file in one run when the
// connection breaks.
const maxTries = 5

// brokenError is the error of sending a part or finishing an upload that the platform did not
// answer with a coded refusal, such as a broken connection.
type brokenError struct{ err error }

func (e *brokenError) Error() string { return e.err.Error() }
func (e *brokenError) Unwrap() error { return e.err }

// upload sends the parts of the data file f, which pin pins, that the upload up does not hold yet,
// and finishes it. When the connection breaks, it starts the upload again after resumeWait,
// doubled each time, and continues from the first part the platform does not hold, in at most
// maxTries tries.
func upload(ctx context.Context, c *platform.Client, app string, f *os.File, pin manifest.Pin, up platform.FileUpload, stderr io.Writer) error {
	wait := resumeWait
	for try := 1; ; try++ {
		err := sendParts(ctx, c, app, f, pin, up, stderr)
		if err == nil || !errors.As(err, new(*brokenError)) || try == maxTries || ctx.Err() != nil {
			return err
		}
		fmt.Fprintf(stderr, "aicoded files put: %s; trying again in %s\n", err, wait)
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return err
		case <-t.C:
		}
		wait *= 2
		if up, err = c.StartUpload(ctx, app, pin.SHA256, pin.Size, pin.Store, pin.Name); err != nil {
			return err
		}
	}
}

// savePin pins pin in the pin file of the app in the current folder, read again just before it is
// written, so that a pin another aicoded wrote meanwhile is kept, and one that pins the store and
// name to other content now is E-FILE-005.
func savePin(pin manifest.Pin, stores []string) error {
	p, err := pins.Load(".", stores)
	if err == nil {
		err = p.Put(pin)
	}
	if err == nil {
		err = checkPins(p.Pins, stores)
	}
	if err == nil {
		err = pins.Save(".", p.Pins)
	}
	return err
}

// sendParts sends the parts of the data file f, which pin pins, that the upload up does not hold
// yet, then finishes the upload, unless it finished already. It reads each part at its offset in
// f and hashes it before it is sent, and reports on stderr how many parts it sent every
// progressEvery.
func sendParts(ctx context.Context, c *platform.Client, app string, f *os.File, pin manifest.Pin, up platform.FileUpload, stderr io.Writer) error {
	if up.State == "finished" {
		return nil
	}
	var sent atomic.Int64
	sent.Store(int64(up.Received))
	done := make(chan struct{})
	var wg sync.WaitGroup
	defer func() {
		close(done)
		wg.Wait()
	}()
	wg.Go(func() {
		t := time.NewTicker(progressEvery)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				fmt.Fprintf(stderr, "aicoded files put: sent %d of %d parts of %s\n", sent.Load(), up.Parts, sizeText(pin.Size))
			}
		}
	})
	part := make([]byte, min(up.PartSize, pin.Size))
	for n := up.Received; n < up.Parts; n++ {
		off := int64(n) * up.PartSize
		b := part[:min(up.PartSize, pin.Size-off)]
		if _, err := f.ReadAt(b, off); errors.Is(err, io.EOF) {
			return changed(f)
		} else if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		if err := c.PutPart(ctx, app, up.ID, n, hex.EncodeToString(sum[:]), bytes.NewReader(b), int64(len(b))); err != nil {
			return asBroken(err)
		}
		sent.Add(1)
	}
	got, err := c.FinishUpload(ctx, app, up.ID)
	if err != nil {
		return asBroken(err)
	}
	if got != pin.SHA256 {
		return errors.New("the platform stored sha256 " + got + ", not the file's " + pin.SHA256)
	}
	return nil
}

// asBroken returns err as a brokenError unless it has a code.
func asBroken(err error) error {
	if errs.Code(err) != "" {
		return err
	}
	return &brokenError{err}
}

// changed is the error of reading the data file f when it changed since it was hashed.
func changed(f *os.File) error { return errors.New(f.Name() + " changed while it was read") }

// runFilesLs runs aicoded files ls: it prints the data files the pin file pins and, signed in,
// whether each one is in the app's uploads; --uploads lists the app's uploads instead.
func runFilesLs(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("files ls", stderr)
	org := fl.String("org", "", orgUsage)
	uploads := fl.Bool("uploads", false, "list the app's uploads on the platform: each one's sha256, size, state and what keeps it")
	if _, code, ok := parseArgs(fl, args, 0, 0); !ok {
		return code
	}
	m, err := generate.LoadManifest(".")
	if err != nil {
		return fail(stderr, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *uploads {
		return listUploads(ctx, m.App, *org, stdout, stderr)
	}
	p, err := pins.Load(".", m.Stores())
	if err != nil {
		return fail(stderr, err)
	}
	if len(p.Files) == 0 {
		fmt.Fprintln(stdout, "No data files are pinned in "+manifest.PinsFile+".")
		return exitOK
	}
	var list []platform.UploadInfo
	c, err := orgClient(".", *org, stdout)
	if err == nil {
		list, err = c.Uploads(ctx, m.App, "")
	}
	signedOut := slices.Contains([]string{"E-CLI-004", "E-PUB-023"}, errs.Code(err))
	if err != nil && !signedOut {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, "Data files in "+manifest.PinsFile+":")
	for _, pin := range p.Files {
		line := fmt.Sprintf("  %s  %s  %s  %s", platform.Clean(pin.Store, 100), platform.Clean(pin.Name, 1024), sizeText(pin.Size), pin.SHA256)
		if !signedOut {
			line += "  " + pinState(pin, list)
		}
		fmt.Fprintln(stdout, line)
	}
	if signedOut {
		fmt.Fprintln(stdout, "Sign in to see whether each one is uploaded: aicoded login.")
	}
	return exitOK
}

// pinState returns the state of the upload of pin among the uploads list: uploaded, uploading,
// with how many of its parts the platform holds, or missing.
func pinState(pin manifest.Pin, list []platform.UploadInfo) string {
	for _, u := range list {
		if u.SHA256 != pin.SHA256 || u.Size != pin.Size {
			continue
		}
		switch u.State {
		case "finished":
			return "uploaded"
		case "receiving":
			return fmt.Sprintf("uploading (%d of %d parts)", u.Received, u.Parts)
		}
	}
	return "missing"
}

// listUploads prints the uploads of the app: each one's sha256, size, state and what keeps it.
func listUploads(ctx context.Context, app, org string, stdout, stderr io.Writer) int {
	c, err := orgClient(".", org, stdout)
	if err != nil {
		return fail(stderr, err)
	}
	list, err := c.Uploads(ctx, app, "")
	if err != nil {
		return fail(stderr, err)
	}
	if len(list) == 0 {
		fmt.Fprintf(stdout, "The uploads of %s hold nothing.\n", app)
		return exitOK
	}
	fmt.Fprintf(stdout, "Uploads of %s:\n", app)
	for _, u := range list {
		state := u.State
		switch u.State {
		case "finished":
			state = "uploaded"
		case "receiving":
			state = fmt.Sprintf("uploading (%d of %d parts)", u.Received, u.Parts)
		case "deleting":
			state = "being deleted"
		}
		kept := "nothing"
		if len(u.KeptBy) > 0 {
			kept = strings.Join(u.KeptBy, ", ")
		}
		fmt.Fprintf(stdout, "  %s  %s  %s  kept by %s\n", u.SHA256, sizeText(u.Size), state, kept)
	}
	return exitOK
}

// runFilesRm runs aicoded files rm: it unpins a data file in the pin file, and leaves the stores
// as they are.
func runFilesRm(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("files rm", stderr)
	rest, code, ok := parseArgs(fl, args, 2, 2)
	if !ok {
		return code
	}
	store, name := rest[0], rest[1]
	if _, err := generate.LoadManifest("."); err != nil {
		return fail(stderr, err)
	}
	p, err := pins.LoadAll(".")
	if err != nil {
		return fail(stderr, err)
	}
	what := platform.Clean(name, 1024) + " in the store " + platform.Clean(store, 100)
	if !p.Remove(store, name) {
		fmt.Fprintf(stderr, "aicoded files rm: %s is not pinned in %s\n", what, manifest.PinsFile)
		return exitFail
	}
	if err := pins.Save(".", p.Pins); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Unpinned %s in %s; commit the file and publish. The store keeps the data file until the app removes it with filestore.Remove.\n",
		what, manifest.PinsFile)
	return exitOK
}

// runFilesDrop runs aicoded files drop: it deletes an upload that nothing keeps from the app's
// uploads.
func runFilesDrop(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("files drop", stderr)
	org := fl.String("org", "", orgUsage)
	rest, code, ok := parseArgs(fl, args, 1, 1)
	if !ok {
		return code
	}
	sha := rest[0]
	if !sha256Arg.MatchString(sha) {
		return usageError(fl, stderr, fmt.Sprintf("%.80q is not a sha256, which is 64 of 0-9 and a-f", sha))
	}
	m, err := manifest.Load(manifest.FileName)
	if err != nil {
		return fail(stderr, err)
	}
	c, err := orgClient(".", *org, stdout)
	if err != nil {
		return fail(stderr, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := c.DropUpload(ctx, m.App, sha); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Dropped the upload %s from the uploads of %s.\n", sha, m.App)
	return exitOK
}

// quoted returns s quoted and fit to print.
func quoted(s string) string { return `"` + platform.Clean(s, 100) + `"` }

// sizeText returns n bytes as people read them, such as 1000 B or 20.0 MiB.
func sizeText(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
}
