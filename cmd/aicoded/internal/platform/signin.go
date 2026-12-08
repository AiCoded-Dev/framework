package platform

import "io"

// SignedIn returns a client of the platform at address that uses the sign-in a command for the
// app in dir uses, as Choose picks it from flagOrg, the app's organisation file and the sign-ins
// kept for the platform. A file that names another platform is E-PUB-026, before the credentials
// file is read. The client tells the person what to do to sign in on out.
func SignedIn(address, dir, flagOrg string, out io.Writer) (*Client, error) {
	f, hasFile, err := ReadAppFile(dir)
	if err != nil {
		return nil, err
	}
	if hasFile {
		if err := f.on(address); err != nil {
			return nil, err
		}
	}
	all, err := LoadAll(address)
	if err != nil {
		return nil, err
	}
	stored := make([]string, 0, len(all))
	for _, cr := range all {
		stored = append(stored, cr.Org)
	}
	org, err := Choose(address, f, hasFile, flagOrg, stored)
	if err != nil {
		return nil, err
	}
	return New(address, out).WithOrg(org), nil
}

// FolderOrg returns the organisation that the organisation file of the app in dir names, and
// false when there is none. A file that names another platform than address is E-PUB-026.
func FolderOrg(address, dir string) (string, bool, error) {
	f, ok, err := ReadAppFile(dir)
	if err == nil && ok {
		err = f.on(address)
	}
	if err != nil || !ok {
		return "", false, err
	}
	return f.Org, true, nil
}
