package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"aicoded.dev/framework/internal/errs"
)

// Credentials are a builder's sign-in at one platform. Without tokens they are signed out, and
// Org is the organisation to sign in to again.
type Credentials struct {
	Org          string    `json:"org"`
	AccessToken  string    `json:"access_token,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	Expires      time.Time `json:"expires,omitzero"`
}

// file is the credentials file: the sign-ins at each platform, by its address and then by the
// organisation, and the last sign-in saved at each platform, which older versions of aicoded read
// and write.
type file struct {
	Platforms map[string]Credentials            `json:"platforms"`
	SignIns   map[string]map[string]Credentials `json:"sign_ins,omitempty"`
}

// credentialsPath returns the credentials file, in the user's configuration folder.
func credentialsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the configuration folder: %w", err)
	}
	return filepath.Join(dir, "aicoded", "credentials.json"), nil
}

// Load returns the sign-in to the organisation org kept for the platform at address, empty when
// there is none. A file that others can read is E-CLI-007.
func Load(address, org string) (Credentials, error) {
	f, _, err := read()
	return f.SignIns[address][org], err
}

// LoadAll returns the sign-ins kept for the platform at address, by organisation, without those
// that have no refresh token. A file that others can read is E-CLI-007.
func LoadAll(address string) ([]Credentials, error) {
	f, _, err := read()
	if err != nil {
		return nil, err
	}
	var all []Credentials
	for _, cr := range f.SignIns[address] {
		if cr.RefreshToken != "" {
			all = append(all, cr)
		}
	}
	slices.SortFunc(all, func(a, b Credentials) int { return strings.Compare(a.Org, b.Org) })
	return all, nil
}

// Save keeps cr as the sign-in to its organisation at the platform at address, and as the last
// sign-in saved there, in a file only the user can read, in a folder only the user can open,
// while it holds the lock on the file. A folder that others can open is E-CLI-007.
func Save(address string, cr Credentials) error {
	_, err := swap(address, cr)
	return err
}

// Delete deletes the sign-in to the organisation org at the platform at address, and the last
// sign-in saved there when it is that one, and the file when it keeps no others, while it holds
// the lock on the file.
func Delete(address, org string) error {
	unlock, err := lock(context.Background())
	if err != nil {
		return err
	}
	defer unlock()
	return remove(address, org)
}

// swap keeps cr as Save does, and returns the sign-in to its organisation that it replaced.
func swap(address string, cr Credentials) (Credentials, error) {
	unlock, err := lock(context.Background())
	if err != nil {
		return Credentials{}, err
	}
	defer unlock()
	old, err := Load(address, cr.Org)
	if err != nil {
		return Credentials{}, err
	}
	return old, save(address, cr)
}

// save is Save for a caller that holds the lock.
func save(address string, cr Credentials) error {
	f, p, err := read()
	if err != nil {
		return err
	}
	if f.Platforms == nil {
		f.Platforms = map[string]Credentials{}
	}
	if f.SignIns == nil {
		f.SignIns = map[string]map[string]Credentials{}
	}
	if f.SignIns[address] == nil {
		f.SignIns[address] = map[string]Credentials{}
	}
	f.Platforms[address] = cr
	f.SignIns[address][cr.Org] = cr
	return write(p, f)
}

// remove is Delete for a caller that holds the lock.
func remove(address, org string) error {
	f, p, err := read()
	if err != nil {
		return err
	}
	_, kept := f.SignIns[address][org]
	saved, ok := f.Platforms[address]
	last := ok && saved.Org == org
	if !kept && !last {
		return nil
	}
	delete(f.SignIns[address], org)
	if len(f.SignIns[address]) == 0 {
		delete(f.SignIns, address)
	}
	if last {
		delete(f.Platforms, address)
	}
	return rewrite(p, f)
}

// removeAll deletes every sign-in kept for the platform at address, for a caller that holds the
// lock, and the file when it keeps no others.
func removeAll(address string) error {
	f, p, err := read()
	if err != nil {
		return err
	}
	_, kept := f.SignIns[address]
	_, last := f.Platforms[address]
	if !kept && !last {
		return nil
	}
	delete(f.SignIns, address)
	delete(f.Platforms, address)
	return rewrite(p, f)
}

// rewrite writes f to p, or deletes p when f keeps no sign-in.
func rewrite(p string, f file) error {
	if len(f.Platforms) == 0 && len(f.SignIns) == 0 {
		return os.Remove(p)
	}
	return write(p, f)
}

// lockWait is how long lock waits for another aicoded to release the lock.
var lockWait = 30 * time.Second

// lock takes the lock that aicoded holds while it changes the credentials file, or reads it to
// decide on a change: credentials.lock, next to it, of mode 0600. It waits at most lockWait for
// another aicoded to release it, and returns the function that releases it. A folder that others
// can open is E-CLI-007.
func lock(ctx context.Context) (unlock func(), err error) {
	p, err := credentialsPath()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(p)
	if err := folder(dir); err != nil {
		return nil, err
	}
	return lockFile(ctx, filepath.Join(dir, "credentials.lock"), lockWait)
}

// read reads the credentials file and returns it with its path. A missing file is empty. The last
// sign-in saved at a platform is also its organisation's sign-in when the two differ in their
// refresh token, since an older aicoded wrote it last, or when the file has none for that
// organisation, as a file that an older aicoded wrote has none.
func read() (file, string, error) {
	p, err := credentialsPath()
	if err != nil {
		return file{}, "", err
	}
	fh, err := os.Open(filepath.Clean(p))
	if errors.Is(err, fs.ErrNotExist) {
		return file{}, p, nil
	}
	if err != nil {
		return file{}, "", err
	}
	defer func() { _ = fh.Close() }()
	fi, err := fh.Stat()
	if err != nil {
		return file{}, "", err
	}
	if !fi.Mode().IsRegular() {
		return file{}, "", fmt.Errorf("%s is not a file: %s", p, signInAgain)
	}
	if perm := fi.Mode().Perm(); perm&0o077 != 0 {
		return file{}, "", errs.New("E-CLI-007", fmt.Sprintf("%s keeps your sign-ins to the platform, but others can read it (mode %04o)", p, perm),
			fmt.Sprintf("run chmod 600 %s, then aicoded logout --all and aicoded login --org <organisation> for each organisation, "+
				"since others may have read the sign-ins", p))
	}
	var f file
	if err := json.NewDecoder(io.LimitReader(fh, 1<<20)).Decode(&f); err != nil {
		return file{}, "", fmt.Errorf("%s is damaged: %s", p, signInAgain)
	}
	for address, orgs := range f.SignIns {
		for org, cr := range orgs {
			cr.Org = org
			orgs[org] = cr
		}
		if len(orgs) == 0 {
			delete(f.SignIns, address)
		}
	}
	for address, last := range f.Platforms {
		if cur, ok := f.SignIns[address][last.Org]; last.Org == "" || ok && cur.RefreshToken == last.RefreshToken {
			continue
		}
		if f.SignIns == nil {
			f.SignIns = map[string]map[string]Credentials{}
		}
		if f.SignIns[address] == nil {
			f.SignIns[address] = map[string]Credentials{}
		}
		f.SignIns[address][last.Org] = last
	}
	return f, p, nil
}

// folder makes dir, the folder of the credentials file, when it is missing, and refuses it with
// E-CLI-007 when others can open it.
func folder(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if perm := fi.Mode().Perm(); perm&0o077 != 0 {
		return errs.New("E-CLI-007", fmt.Sprintf("%s keeps your sign-in to the platform, but others can open it (mode %04o)", dir, perm),
			"run chmod 700 "+dir)
	}
	return nil
}

// write writes v as JSON to p through a new file that replaces it, readable by the user only.
func write(p string, v any) error {
	dir := filepath.Dir(p)
	if err := folder(dir); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, strings.TrimSuffix(filepath.Base(p), ".json")+"-*.json")
	if err != nil {
		return err
	}
	_, err = tmp.Write(append(b, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("keep the sign-in: %w", err)
	}
	return nil
}

// signInAgain is the fix of a credentials file that cannot be read.
const signInAgain = "delete it, then sign in to each organisation again with aicoded login --org <organisation>, or with a code from your assistant"
