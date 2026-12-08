package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/manifest"
)

// runOrg runs aicoded org with the arguments after the command.
func runOrg(args []string, stdout, stderr io.Writer) int {
	fl := newFlags("org", stderr)
	rest, code, ok := parseArgs(fl, args, 1, 2)
	if !ok {
		return code
	}
	org, dir := rest[0], dirArg(rest[1:])
	if !platform.ValidOrg(org) {
		return usageError(fl, stderr, fmt.Sprintf("%q is not an organisation's name: %s", org, orgRule))
	}
	info, err := os.Stat(filepath.Join(dir, manifest.FileName))
	switch {
	case errors.Is(err, fs.ErrNotExist), err == nil && !info.Mode().IsRegular():
		return usageError(fl, stderr, dir+" is not an app folder: it has no "+manifest.FileName)
	case err != nil:
		return fail(stderr, err)
	}
	address, err := platform.Address()
	if err != nil {
		return fail(stderr, err)
	}
	if err := platform.WriteAppFile(dir, platform.AppFile{Platform: address, Org: org}); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "aicoded org: %s names %s at %s; commit it with the app\n",
		filepath.Join(dir, filepath.FromSlash(platform.AppFileName)), org, address)
	return exitOK
}

// orgRule is what an organisation's name is made of.
const orgRule = "2 to 39 lowercase letters, digits and dashes"

// usageError prints msg and the usage of the command fl parses, and returns exitUsage.
func usageError(fl *flag.FlagSet, stderr io.Writer, msg string) int {
	fmt.Fprintf(stderr, "%s: %s\n\n", fl.Name(), msg)
	fl.Usage()
	return exitUsage
}
