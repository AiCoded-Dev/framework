// Package pins reads and writes an app's pin file, .aicoded/files.json, which lists the data
// files a publish's preview or a release copies into the app's file stores.
package pins

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

// Pins is the content of an app's pin file.
type Pins struct{ manifest.Pins }

// New returns the content of a pin file that pins nothing.
func New() Pins { return Pins{manifest.Pins{Version: 1, Files: []manifest.Pin{}}} }

// Load reads the pin file of the app in dir, whose permission list declares the file stores
// stores, and checks it with manifest.ReadPins. A missing file pins nothing. A file that is not
// a regular file, a symbolic link included, is never opened; it and a file that cannot be read
// are E-FILE-004, as a file that breaks a rule is. Every error it returns has a code.
func Load(dir string, stores []string) (Pins, error) {
	return load(dir, func([]byte) []string { return stores })
}

// LoadAll reads the pin file of the app in dir as Load does, taking every store it names as
// declared, so that a pin of a store the permission list no longer declares can be removed.
func LoadAll(dir string) (Pins, error) {
	return load(dir, func(data []byte) []string {
		var named struct {
			Files []struct {
				Store string `json:"store"`
			} `json:"files"`
		}
		_ = json.Unmarshal(data, &named)
		var stores []string
		for _, f := range named.Files {
			stores = append(stores, f.Store)
		}
		return stores
	})
}

// load is Load with the declared stores that stores returns for the file's content.
func load(dir string, stores func(data []byte) []string) (Pins, error) {
	data, err := readRegular(dir, filepath.FromSlash(manifest.PinsFile), manifest.MaxPinsBytes+1)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return New(), nil
	case errors.Is(err, errNotRegular):
		return Pins{}, errs.New("E-FILE-004", "the file is not a regular file", platform.Fix("E-FILE-004"))
	case err != nil:
		return Pins{}, errs.New("E-FILE-004", "the file cannot be read: "+err.Error(), platform.Fix("E-FILE-004"))
	}
	p, err := manifest.ReadPins(data, stores(data))
	if err != nil && errs.Code(err) == "" {
		err = errs.New("E-FILE-004", "the file cannot be read: "+err.Error(), platform.Fix("E-FILE-004"))
	}
	if err != nil {
		return Pins{}, err
	}
	if p.Files == nil {
		p.Files = []manifest.Pin{}
	}
	return Pins{p}, nil
}

// Save writes p as the pin file of the app in dir: to a temporary file in .aicoded, renamed into
// place, so that a symbolic link in its place is replaced, never followed.
func Save(dir string, p manifest.Pins) error {
	data, err := manifest.MarshalPins(p)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	rel := filepath.FromSlash(manifest.PinsFile)
	if err := root.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
		return err
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	tmp := rel + "." + hex.EncodeToString(b) + ".tmp"
	w, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	if err = errors.Join(err, w.Chmod(0o644), w.Sync(), w.Close()); err == nil {
		err = root.Rename(tmp, rel)
	}
	if err != nil {
		_ = root.Remove(tmp)
	}
	return err
}

// Put pins pin: it adds an entry for its store and name, or keeps the entry that pins them to the
// same size and sha256. An entry that pins them to other content is E-FILE-005.
func (p *Pins) Put(pin manifest.Pin) error {
	i := slices.IndexFunc(p.Files, func(f manifest.Pin) bool { return f.Store == pin.Store && f.Name == pin.Name })
	switch {
	case i < 0:
		p.Files = append(p.Files, pin)
	case p.Files[i] != pin:
		return errs.New("E-FILE-005", quote(pin.Name)+" in the store "+quote(pin.Store)+" is pinned with other content in "+manifest.PinsFile,
			platform.Fix("E-FILE-005"))
	}
	return nil
}

// Remove unpins the store and name, and reports whether they were pinned.
func (p *Pins) Remove(store, name string) bool {
	n := len(p.Files)
	p.Files = slices.DeleteFunc(p.Files, func(f manifest.Pin) bool { return f.Store == store && f.Name == name })
	return len(p.Files) < n
}

// Pinned returns the entry of the store and name, and whether there is one.
func (p *Pins) Pinned(store, name string) (manifest.Pin, bool) {
	i := slices.IndexFunc(p.Files, func(f manifest.Pin) bool { return f.Store == store && f.Name == name })
	if i < 0 {
		return manifest.Pin{}, false
	}
	return p.Files[i], true
}

func quote(s string) string { return `"` + platform.Clean(s, 100) + `"` }

// errNotRegular is the error of readRegular for a file that is not a regular file.
var errNotRegular = errors.New("not a regular file")

// readRegular reads at most limit bytes of the file name inside dir, which must be a regular file
// and not a symbolic link; otherwise it returns errNotRegular without opening it.
func readRegular(dir, name string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return nil, errNotRegular
	}
	return io.ReadAll(io.LimitReader(f, limit))
}
