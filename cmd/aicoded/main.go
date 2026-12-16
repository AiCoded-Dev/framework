// Command aicoded builds, runs and checks apps made with the aicoded framework.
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

	"aicoded.dev/framework/cmd/aicoded/internal/check"
	"aicoded.dev/framework/cmd/aicoded/internal/describe"
	"aicoded.dev/framework/cmd/aicoded/internal/generate"
	"aicoded.dev/framework/cmd/aicoded/internal/l7runner"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/rpcadd"
	"aicoded.dev/framework/cmd/aicoded/internal/scaffold"
	"aicoded.dev/framework/docs"
	"aicoded.dev/framework/internal/errs"
)

const usage = `usage: aicoded <command> [arguments]

commands:
  check [dir]     generate, build, vet, lint and test every app in dir or below it (--frozen, --no-tests, --json, --app <name>)
  describe [dir]  summarise what every app in dir or below it serves, calls and reaches (--json, --app <name>)
  dev [dir]       run every app in dir or below it (default: current directory) on a local runner (--manual <app>; --detach runs it in the background, with its output in dev.log in its state folder, and prints the state of the apps once they have started)
  dev status [dir]          print the state, address and problems of each app of the aicoded dev that runs for dir
  dev restart <app> [dir]   build and start the app <app> of the aicoded dev that runs for dir again
  dev stop [dir]            stop the aicoded dev that runs for dir
  explain [topic] print a page of the docs, such as guides/overview, changelog or E-DEV-001, or list them all
  files put <store> <file> <name>   upload the data file <file> into the uploads of the app in the current folder on the platform, copy it into the aicoded dev store and pin it in .aicoded/files.json as <name> in the store <store>, which a publish's preview and release copy it into (--local only copies it into the aicoded dev store and pins it; --dev <folder> names the folder aicoded dev runs for, the app's folder by default, whose dev store gets the copy; --org)
  files ls                  print the data files .aicoded/files.json pins and whether each one is uploaded (--uploads lists the app's uploads on the platform instead, --org)
  files rm <store> <name>   unpin a data file in .aicoded/files.json; the store keeps the file until the app removes it
  files drop <sha256>       delete an upload that nothing keeps from the app's uploads on the platform (--org)
  generate [dir]  generate the code of the app in dir from pages/, errorpage/, rpc/ and .aicoded/services/
  health [dir]    print the requests, latency and failures of the app in dir on the platform, by page and outside service (--env preview|production, production by default, --app, --since, --until, --json, --org)
  init <name>     create the app <name> in a new folder of that name in the current directory (--org <organisation> also writes .aicoded/platform.json, which names the app's organisation)
  login           sign in to an organisation on the platform, in the browser or with a code (--org <organisation>, the folder's by default; --device); or with a one-time code from your assistant (--begin [--org <organisation>], then --code <code>)
  logout          revoke a sign-in to the platform and forget it (--org <organisation>, the folder's by default; --all)
  logs [dir]      print the log lines of the app in dir, in the aicoded dev that runs for dir or on the platform (--env dev|preview|production, --app, --level, --trace, --limit, --json; --contains in dev; --since, --until, --org on the platform)
  mail list <app>           list the mail that the app <app> sent and received in the aicoded dev that runs for the current folder, newest first (--limit, --json)
  mail get <app> <id>       print the message <id> of the app <app> in the aicoded dev that runs for the current folder (--json)
  mail receive <app>        deliver a test message to the inbox of the app <app> in the aicoded dev that runs for the current folder (--from, --subject, --text)
  org <org> [dir] write .aicoded/platform.json in the app in dir, which names the organisation <org> whose sign-in its commands use; commit it with the app
  preview <id>    run the publish <id> as its app's preview on the platform; preview end [dir] ends the preview of the app in dir and deletes its data (--org)
  publish [dir]   send the commit of the app in dir to the platform's delivery pipeline, wait for the outcome and start its preview, where it is held until you release it (--app <name>, -m <summary>, --release to skip the preview, --no-wait, --org <organisation>)
  release <id>    ask for the release of the publish <id>, held for its preview, and wait until it goes live or waits for an approver (--no-wait, --org)
  rpc add <app>   let the app in the current directory call the functions of the app named <app>
  status <id>     print the steps, problems and outcome of a publish (--json, --org)
  traces [dir]    print the spans of the app in dir, in the aicoded dev that runs for dir or on the platform, or of one trace (--env dev|preview|production, --app, --trace, --limit, --json; --since, --until, --org on the platform)
  version         print the aicoded version
  what-broke [dir]          print the problems of the failed apps, the last error log lines and the last failed spans in the aicoded dev that runs for dir (--app, --json)
  whoami          print the organisation, email and scopes of each sign-in to the platform (--json)
`

// Exit codes: success, a failure the command reports, and a command line that is not valid.
const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

// frameworkDir is the framework checkout this aicoded was installed from by make install, or "".
var frameworkDir string

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return exitUsage
	}
	cmd, args := args[0], args[1:]
	switch cmd {
	case "check":
		return runCheck(args, stdout, stderr)
	case "describe":
		return runDescribe(args, stdout, stderr)
	case "dev":
		return runDev(args, stdout, stderr)
	case "explain":
		rest, code, ok := parseArgs(newFlags("explain", stderr), args, 0, 1)
		if !ok {
			return code
		}
		if len(rest) == 0 {
			topics, err := docs.Topics()
			if err != nil {
				return fail(stderr, err)
			}
			entries, err := docs.ErrorPages()
			if err != nil {
				return fail(stderr, err)
			}
			for _, t := range topics {
				fmt.Fprintf(stdout, "%s  %s\n", t.Path, t.Title)
			}
			for _, e := range entries {
				fmt.Fprintf(stdout, "%s  %s\n", e.Code, e.Title)
			}
			return exitOK
		}
		page, err := docs.Lookup(rest[0])
		if err != nil {
			return fail(stderr, err)
		}
		fmt.Fprint(stdout, page)
		return exitOK
	case "files":
		return runFiles(args, stdout, stderr)
	case "generate":
		rest, code, ok := parseArgs(newFlags("generate", stderr), args, 0, 1)
		if !ok {
			return code
		}
		res, err := generate.Run(dirArg(rest), generate.Options{})
		for _, w := range res.Warnings {
			fmt.Fprintln(stderr, "aicoded generate: warning: "+w)
		}
		if err != nil {
			return fail(stderr, err)
		}
		return exitOK
	case "init":
		return runInit(args, stdout, stderr)
	case "l7-runner":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return l7runner.Main(ctx, args, stderr)
	case "health":
		return runHealth(args, stdout, stderr)
	case "login":
		return runLogin(args, stdout, stderr)
	case "logout":
		return runLogout(args, stdout, stderr)
	case "logs":
		return runLogs(args, stdout, stderr)
	case "mail":
		return runMail(args, stdout, stderr)
	case "mcp":
		address, err := platform.Address()
		if err != nil {
			address = platform.DefaultAddress
		}
		return fail(stderr, errs.New("E-CLI-012", "the local MCP is gone; connect your assistant to "+address+"/mcp and use the aicoded CLI",
			"add the aicoded.cloud MCP to your assistant, as guides/assistant-setup shows, and run the aicoded commands in its shell"))
	case "org":
		return runOrg(args, stdout, stderr)
	case "preview":
		return runPreview(args, stdout, stderr)
	case "publish":
		return runPublish(args, stdout, stderr)
	case "release":
		return runRelease(args, stdout, stderr)
	case "rpc":
		if len(args) == 0 || args[0] != "add" {
			fmt.Fprint(stderr, usage)
			return exitUsage
		}
		rest, code, ok := parseArgs(newFlags("rpc add", stderr), args[1:], 1, 1)
		if !ok {
			return code
		}
		if err := rpcadd.Add(".", rest[0], stdout); err != nil {
			return fail(stderr, err)
		}
		return exitOK
	case "status":
		return runStatus(args, stdout, stderr)
	case "traces":
		return runTraces(args, stdout, stderr)
	case "version":
		if _, code, ok := parseArgs(newFlags("version", stderr), args, 0, 0); !ok {
			return code
		}
		fmt.Fprintln(stdout, "aicoded", platform.Version())
		return exitOK
	case "what-broke":
		return runWhatBroke(args, stdout, stderr)
	case "whoami":
		return runWhoami(args, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "aicoded: unknown command %q\n\n%s", cmd, usage)
		return exitUsage
	}
}

// newFlags returns the flag set of the command name, which reports its errors and its usage to
// stderr.
func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("aicoded "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		n := 0
		fs.VisitAll(func(*flag.Flag) { n++ })
		if n > 0 {
			fmt.Fprintf(stderr, "\nflags of %s:\n", fs.Name())
			fs.PrintDefaults()
		}
	}
	return fs
}

// parseArgs parses args with fs and returns the arguments after the flags, of which there must
// be between minArgs and maxArgs. When the command must not run, ok is false and code is the exit
// code: exitOK after -h, and exitUsage for a flag or a number of arguments that is not valid.
func parseArgs(fs *flag.FlagSet, args []string, minArgs, maxArgs int) (rest []string, code int, ok bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, exitOK, false
		}
		return nil, exitUsage, false
	}
	switch {
	case fs.NArg() < minArgs:
		fmt.Fprintf(fs.Output(), "%s: missing argument\n\n", fs.Name())
	case fs.NArg() > maxArgs:
		fmt.Fprintf(fs.Output(), "%s: too many arguments\n\n", fs.Name())
	default:
		return fs.Args(), exitOK, true
	}
	fs.Usage()
	return nil, exitUsage, false
}

// names is a flag that may be given more than once.
type names []string

func (n *names) String() string { return strings.Join(*n, ",") }

func (n *names) Set(v string) error {
	*n = append(*n, v)
	return nil
}

// dirArg returns the folder a command works on: its one argument, or the current folder.
func dirArg(rest []string) string {
	if len(rest) > 0 {
		return rest[0]
	}
	return "."
}

// fail prints err and returns exitFail.
func fail(stderr io.Writer, err error) int {
	fmt.Fprintln(stderr, err)
	return exitFail
}

// runInit runs aicoded init with the arguments after the command.
func runInit(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("init", stderr)
	org := fs.String("org", "", "the `organisation` the app is built for, written to its .aicoded/platform.json")
	rest, code, ok := parseArgs(fs, args, 1, 1)
	if !ok {
		return code
	}
	if *org != "" && !platform.ValidOrg(*org) {
		return usageError(fs, stderr, "--org must name an organisation: "+orgRule)
	}
	fw, err := scaffold.Detect(frameworkDir)
	if err != nil {
		return fail(stderr, err)
	}
	var file platform.AppFile
	if *org != "" {
		address, err := platform.Address()
		if err != nil {
			return fail(stderr, err)
		}
		file = platform.AppFile{Platform: address, Org: *org}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if _, err := scaffold.Create(ctx, ".", rest[0], fw, stdout, file); err != nil {
		return fail(stderr, err)
	}
	return exitOK
}

// runCheck runs aicoded check with the arguments after the command.
func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("check", stderr)
	frozen := fs.Bool("frozen", false, "write nothing, and fail on generated files that are out of date")
	noTests := fs.Bool("no-tests", false, "skip the tests: generate, build, vet and lint only")
	asJSON := fs.Bool("json", false, "print the report as JSON")
	app := fs.String("app", "", "check only the app with this name")
	rest, code, ok := parseArgs(fs, args, 0, 1)
	if !ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fw, _ := scaffold.Detect(frameworkDir)
	opts, err := check.WithDatabase(dirArg(rest), check.Options{Frozen: *frozen, NoTests: *noTests, App: *app, FrameworkDir: fw.Dir})
	if err != nil {
		return fail(stderr, err)
	}
	report, err := check.Run(ctx, dirArg(rest), opts)
	if err != nil {
		return fail(stderr, err)
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(report)
	} else {
		err = report.WriteText(stdout)
	}
	if err != nil {
		return fail(stderr, err)
	}
	if !report.OK() {
		return exitFail
	}
	return exitOK
}

// runDescribe runs aicoded describe with the arguments after the command.
func runDescribe(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("describe", stderr)
	asJSON := fs.Bool("json", false, "print the summary as JSON")
	app := fs.String("app", "", "describe only the app with this name")
	rest, code, ok := parseArgs(fs, args, 0, 1)
	if !ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	summary, err := describe.Describe(ctx, dirArg(rest), *app)
	if err != nil {
		return fail(stderr, err)
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(summary)
	} else {
		err = summary.WriteText(stdout)
	}
	if err != nil {
		return fail(stderr, err)
	}
	return exitOK
}
