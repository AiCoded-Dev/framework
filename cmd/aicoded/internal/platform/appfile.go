package platform

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"aicoded.dev/framework/internal/errs"
)

// AppFileName is the app's organisation file, relative to the app's folder.
const AppFileName = ".aicoded/platform.json"

// maxAppFile is the largest organisation file read.
const maxAppFile = 4 << 10

// AppFile is the app's organisation file: the platform and the organisation the app is built
// for. It is committed with the app and holds no secret. Its platform never chooses where aicoded
// connects; a file that names another platform than aicoded's is refused.
type AppFile struct {
	Platform string `json:"platform"`
	Org      string `json:"org"`
}

// ReadAppFile reads the organisation file of the app in dir. It reports false, with no error,
// when there is none, as in a folder that does not exist. It refuses a file that is not a regular file, such as a symbolic link, that
// is larger than 4 KiB, or that does not name a platform and a valid organisation.
func ReadAppFile(dir string) (AppFile, bool, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return AppFile{}, false, nil
	}
	if err != nil {
		return AppFile{}, false, err
	}
	defer root.Close()
	rel := filepath.FromSlash(AppFileName)
	path := filepath.Join(dir, rel)
	info, err := root.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return AppFile{}, false, nil
	}
	if err != nil {
		return AppFile{}, false, err
	}
	if !info.Mode().IsRegular() {
		return AppFile{}, false, badAppFile(path, "it is not a regular file")
	}
	f, err := root.Open(rel)
	if err != nil {
		return AppFile{}, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxAppFile+1))
	if err != nil {
		return AppFile{}, false, err
	}
	if len(data) > maxAppFile {
		return AppFile{}, false, badAppFile(path, "it is larger than 4 KiB")
	}
	var af AppFile
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&af); err != nil || dec.More() {
		return AppFile{}, false, badAppFile(path, "it is not one JSON object")
	}
	if err := af.valid(); err != nil {
		return AppFile{}, false, badAppFile(path, err.Error())
	}
	return af, true, nil
}

// WriteAppFile writes f as the organisation file of the app in dir, with mode 0644. It replaces
// what is at the file's path, a symbolic link included, and never writes outside dir.
func WriteAppFile(dir string, f AppFile) error {
	if err := f.valid(); err != nil {
		return err
	}
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	rel := filepath.FromSlash(AppFileName)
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
	_, err = w.Write(append(data, '\n'))
	if err = errors.Join(err, w.Chmod(0o644), w.Close()); err == nil {
		err = root.Rename(tmp, rel)
	}
	if err != nil {
		_ = root.Remove(tmp)
	}
	return err
}

func (f AppFile) valid() error {
	switch {
	case f.Platform == "":
		return errors.New("it names no platform")
	case !ValidOrg(f.Org):
		return errors.New("its org is not an organisation's name: 2 to 39 lowercase letters, digits and dashes")
	}
	return nil
}

// on refuses, with E-PUB-026, a file that names another platform than the one at address.
func (f AppFile) on(address string) error {
	if f.Platform == address {
		return nil
	}
	return errs.New("E-PUB-026",
		fmt.Sprintf("the app's %s names the platform %q, but aicoded works with the platform at %s", AppFileName, clean(f.Platform, 100), address),
		"check where the app came from; to use it on this platform, run aicoded org <slug> and commit the file")
}

// badAppFile is E-PUB-027 for the organisation file at path, which why says is not valid.
func badAppFile(path, why string) error {
	return errs.New("E-PUB-027", path+" is not valid: "+why, "rewrite it with aicoded org <organisation>")
}

// Choose returns the organisation whose sign-in a command for an app uses, at the platform at
// address: the organisation flagOrg names, else the one of the app's organisation file f, which
// hasFile says exists, else the only one of stored, the organisations signed in to at address.
// A file that names another platform is E-PUB-026, a flagOrg other than the file's E-PUB-025, no
// file and no flagOrg with several sign-ins E-PUB-024, an organisation not signed in to E-PUB-023,
// and no sign-in and no organisation E-CLI-004. A flagOrg that is not an organisation's name is
// an error too.
func Choose(address string, f AppFile, hasFile bool, flagOrg string, stored []string) (string, error) {
	if hasFile {
		if err := f.on(address); err != nil {
			return "", err
		}
	}
	if flagOrg != "" && !ValidOrg(flagOrg) {
		return "", fmt.Errorf("%q is not an organisation's name: 2 to 39 lowercase letters, digits and dashes", clean(flagOrg, 64))
	}
	if flagOrg != "" && hasFile && flagOrg != f.Org {
		return "", errs.New("E-PUB-025",
			fmt.Sprintf("--org %s differs from the organisation %s that the app's %s names", flagOrg, clean(f.Org, 64), AppFileName),
			"drop --org, or run aicoded org <slug> and commit the file")
	}
	org := flagOrg
	switch {
	case org != "":
	case hasFile:
		org = f.Org
	case len(stored) == 1:
		org = stored[0]
	case len(stored) > 1:
		return "", errs.New("E-PUB-024",
			fmt.Sprintf("signed in to several organisations at the platform at %s, and the app has no %s", address, AppFileName),
			"pass --org <slug>, or run aicoded org <slug>, which writes .aicoded/platform.json, and commit it")
	default:
		return "", signedOut("not signed in to the platform at " + address)
	}
	if !slices.Contains(stored, org) {
		org = clean(org, 64)
		return "", errs.New("E-PUB-023", "not signed in to "+org+" at the platform at "+address,
			"sign in to "+org+": ask your assistant for a code, or run aicoded login --org "+org)
	}
	return org, nil
}
