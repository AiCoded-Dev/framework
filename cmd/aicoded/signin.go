package main

import (
	"io"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/internal/errs"
)

// orgClient returns a client of the platform that AICODED_PLATFORM names, with the sign-in a
// command for the app in dir uses: the one to flagOrg, else to the organisation of the app's
// .aicoded/platform.json, else the only one kept. It tells the person what to do to sign in on
// stdout.
func orgClient(dir, flagOrg string, stdout io.Writer) (*platform.Client, error) {
	address, err := platform.Address()
	if err != nil {
		return nil, err
	}
	return platform.SignedIn(address, dir, flagOrg, stdout)
}

// folderOrg returns the organisation that the current folder's .aicoded/platform.json names, for
// bare aicoded login and logout: E-PUB-026 when it names another platform than address, and
// E-CLI-014, with fix, when there is none.
func folderOrg(address, fix string) (string, error) {
	org, ok, err := platform.FolderOrg(address, ".")
	if err == nil && !ok {
		err = errs.New("E-CLI-014", "no organisation for this folder, which has no "+platform.AppFileName, fix)
	}
	return org, err
}
