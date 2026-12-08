package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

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

// The fixes of E-CLI-014 for aicoded login, aicoded login --begin and aicoded logout without --org.
const (
	loginFix  = "run aicoded login --org <your organisation>, or run it in an app folder whose .aicoded/platform.json names it"
	beginFix  = "run aicoded login --begin --org <your organisation>, or run it in an app folder whose .aicoded/platform.json names it"
	logoutFix = "run aicoded logout --org <your organisation> or aicoded logout --all, or run it in an app folder whose .aicoded/platform.json names it"
)

// runLogin runs aicoded login with the arguments after the command.
func runLogin(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("login", stderr)
	org := fs.String("org", "", "the `organisation` to sign in to")
	device := fs.Bool("device", false, "sign in with a code entered in a browser on any device, instead of a browser on this computer")
	begin := fs.Bool("begin", false, "start a sign-in with a one-time code from your assistant: print the challenge to give its cli_login tool, with the organisation")
	oneTime := fs.String("code", "", "finish a sign-in started with --begin, with the one-time `code` that cli_login gave")
	if _, code, ok := parseArgs(fs, args, 0, 0); !ok {
		return code
	}
	withCode, withOrg := false, false
	fs.Visit(func(f *flag.Flag) {
		withCode = withCode || f.Name == "code"
		withOrg = withOrg || f.Name == "org"
	})
	switch {
	case withCode && (*begin || withOrg || *device), *begin && *device:
		fmt.Fprint(stderr, "aicoded login: --code excludes --begin, --org and --device, and --begin excludes --device\n\n")
		fs.Usage()
		return exitUsage
	case withOrg && !platform.ValidOrg(*org):
		fmt.Fprint(stderr, "aicoded login: --org must name an organisation: 2 to 39 lowercase letters, digits and dashes\n\n")
		fs.Usage()
		return exitUsage
	case withCode:
		return loginCode(*oneTime, stdout, stderr)
	}
	address, err := platform.Address()
	if err != nil {
		return fail(stderr, err)
	}
	name := *org
	if name == "" {
		fix := loginFix
		if *begin {
			fix = beginFix
		}
		if name, err = folderOrg(address, fix); err != nil {
			return fail(stderr, err)
		}
	}
	if *begin {
		return loginBegin(address, name, stdout, stderr)
	}
	c := platform.New(address, stdout)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cr, err := c.Login(ctx, name, *device)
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

// loginBegin runs aicoded login --begin for the organisation org at the platform at address.
func loginBegin(address, org string, stdout, stderr io.Writer) int {
	challenge, err := platform.Begin(address, org, time.Now())
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "challenge: %s\n\nNext: call cli_login of the aicoded.cloud MCP with organisation %s and this challenge, "+
		"then run aicoded login --code <code> with the code it gives, within a minute.\n", challenge, org)
	return exitOK
}

// loginCode runs aicoded login --code with the one-time code.
func loginCode(code string, stdout, stderr io.Writer) int {
	c, err := platformClient(stdout)
	if err != nil {
		return fail(stderr, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cr, err := c.LoginCode(ctx, code)
	if err != nil {
		return fail(stderr, err)
	}
	who, err := c.WithOrg(cr.Org).Whoami(ctx)
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Signed in to %s as %s.\n", who.Org, who.Email)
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
	var what string
	switch {
	case *all:
		what = "every organisation at " + address
		err = c.LogoutAll(ctx)
	default:
		name := *org
		if name == "" {
			if name, err = folderOrg(address, logoutFix); err != nil {
				return fail(stderr, err)
			}
		}
		what = name + " at " + address
		err = c.Logout(ctx, name)
	}
	switch {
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
	var failed error
	works := false
	rows := make([]any, 0, len(all))
	for _, who := range all {
		if who.Err == nil {
			works = true
			rows = append(rows, who)
			continue
		}
		if failed == nil {
			failed = who.Err
		}
		row := map[string]string{"org": who.Org, "error": oneLine(who.Err)}
		if fix := fixOf(who.Err); fix != "" {
			row["fix"] = fix
		}
		rows = append(rows, row)
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(rows)
	} else {
		for _, who := range all {
			line := who.Email + "  " + strings.Join(who.Scopes, " ")
			if who.Err != nil {
				line = oneLine(who.Err)
				if fix := fixOf(who.Err); fix != "" {
					line += "; fix: " + fix
				}
			}
			if _, err = fmt.Fprintf(stdout, "%s  %s\n", who.Org, line); err != nil {
				break
			}
		}
	}
	if err != nil {
		return fail(stderr, err)
	}
	if !works {
		return fail(stderr, failed)
	}
	return exitOK
}

// oneLine is err on one line: the code and message of a coded error, else its text.
func oneLine(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code + ": " + e.Msg
	}
	return strings.Join(strings.Fields(err.Error()), " ")
}

// fixOf is the fix of a coded error, else "".
func fixOf(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Fix
	}
	return ""
}
