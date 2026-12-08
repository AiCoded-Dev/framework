package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/internal/errs"
)

// platformClient returns a client of the platform that AICODED_PLATFORM names, which tells the
// person what to do to sign in on stdout.
func platformClient(stdout io.Writer) (*platform.Client, error) {
	address, err := platform.Address()
	if err != nil {
		return nil, err
	}
	return platform.New(address, stdout), nil
}

// runLogin runs aicoded login with the arguments after the command.
func runLogin(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("login", stderr)
	org := fs.String("org", "", "the `organisation` to sign in to")
	device := fs.Bool("device", false, "sign in with a code entered in a browser on any device, instead of a browser on this computer")
	if _, code, ok := parseArgs(fs, args, 0, 0); !ok {
		return code
	}
	if *org != "" && !platform.ValidOrg(*org) {
		fmt.Fprint(stderr, "aicoded login: --org must name an organisation: 2 to 39 lowercase letters, digits and dashes\n\n")
		fs.Usage()
		return exitUsage
	}
	c, err := platformClient(stdout)
	if err != nil {
		return fail(stderr, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cr, err := c.Login(ctx, *org, *device)
	if errors.Is(err, platform.ErrNoOrg) {
		fmt.Fprint(stderr, "aicoded login: name the organisation with --org <organisation>\n\n")
		fs.Usage()
		return exitUsage
	}
	if err != nil {
		return fail(stderr, err)
	}
	who, err := c.WithOrg(cr.Org).Whoami(ctx)
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "\nSigned in to %s as %s.\n", who.Org, who.Email)
	return exitOK
}

// runLogout runs aicoded logout with the arguments after the command.
func runLogout(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("logout", stderr)
	org := fs.String("org", "", "the `organisation` to sign out of")
	all := fs.Bool("all", false, "sign out of every organisation")
	if _, code, ok := parseArgs(fs, args, 0, 0); !ok {
		return code
	}
	switch {
	case *org != "" && *all:
		fmt.Fprint(stderr, "aicoded logout: --org and --all exclude each other\n\n")
		fs.Usage()
		return exitUsage
	case *org != "" && !platform.ValidOrg(*org):
		fmt.Fprint(stderr, "aicoded logout: --org must name an organisation: 2 to 39 lowercase letters, digits and dashes\n\n")
		fs.Usage()
		return exitUsage
	}
	address, err := platform.Address()
	if err != nil {
		return fail(stderr, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c := platform.New(address, stdout)
	what := address
	switch {
	case *all:
		what = "every organisation at " + address
		err = c.LogoutAll(ctx)
	case *org != "":
		what = *org + " at " + address
		err = c.Logout(ctx, *org)
	default:
		err = c.Logout(ctx, "")
	}
	switch {
	case errors.Is(err, platform.ErrSeveralSignIns):
		fmt.Fprint(stderr, "aicoded logout: signed in to several organisations: name one with --org <organisation>, "+
			"or sign out of all with --all\n\n")
		fs.Usage()
		return exitUsage
	case errs.Code(err) == "E-CLI-004":
		fmt.Fprintf(stdout, "Not signed in to %s.\n", what)
	case errors.Is(err, platform.ErrNotRevoked):
		fmt.Fprintf(stdout, "Signed out of %s on this computer, but %s: it stays valid there until it expires, within 30 days.\n",
			what, err)
	case err != nil:
		return fail(stderr, err)
	default:
		fmt.Fprintf(stdout, "Signed out of %s.\n", what)
	}
	return exitOK
}

// runWhoami runs aicoded whoami with the arguments after the command.
func runWhoami(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("whoami", stderr)
	asJSON := fs.Bool("json", false, "print the sign-ins as JSON")
	if _, code, ok := parseArgs(fs, args, 0, 0); !ok {
		return code
	}
	c, err := platformClient(stdout)
	if err != nil {
		return fail(stderr, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	all, err := c.WhoamiAll(ctx)
	if err != nil {
		return fail(stderr, err)
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(all)
	} else {
		for _, who := range all {
			if _, err = fmt.Fprintf(stdout, "%s  %s  %s\n", who.Org, who.Email, strings.Join(who.Scopes, " ")); err != nil {
				break
			}
		}
	}
	if err != nil {
		return fail(stderr, err)
	}
	return exitOK
}
