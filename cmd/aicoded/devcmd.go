package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"aicoded.dev/framework/cmd/aicoded/internal/control"
	"aicoded.dev/framework/cmd/aicoded/internal/dev"
	"aicoded.dev/framework/cmd/aicoded/internal/devapi"
	"aicoded.dev/framework/internal/errs"
)

const (
	// detachWait bounds how long aicoded dev --detach waits for the apps to start, and detachPoll
	// is how often it asks.
	detachWait = 10 * time.Minute
	detachPoll = 500 * time.Millisecond
	// askTimeout bounds one question to the control socket while aicoded dev starts.
	askTimeout = 2 * time.Second
	// stopWait bounds how long aicoded dev stop waits for aicoded dev to stop.
	stopWait = time.Minute
	// logTail is how many lines of dev.log aicoded dev --detach prints when aicoded dev exits.
	logTail = 40
	// tailBytes bounds the end of dev.log that aicoded dev --detach reads.
	tailBytes = 64 << 10
)

// runDev runs aicoded dev, or its command status, restart or stop, with the arguments after dev.
func runDev(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "status":
			return runDevStatus(args[1:], stdout, stderr)
		case "restart":
			return runDevRestart(args[1:], stdout, stderr)
		case "stop":
			return runDevStop(args[1:], stderr)
		}
	}
	fs := newFlags("dev", stderr)
	var manual names
	fs.Var(&manual, "manual", "run the `app` by hand, as under a debugger: aicoded dev keeps its runner up and prints the command; repeat it for more apps")
	detach := fs.Bool("detach", false, "run aicoded dev in the background, wait until its apps have started and print their state")
	rest, code, ok := parseArgs(fs, args, 0, 1)
	if !ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *detach {
		code, err := detachDev(ctx, dirArg(rest), manual, stdout, stderr)
		if errors.Is(err, dev.ErrNoDetach) {
			return usageError(fs, stderr, err.Error())
		}
		return code
	}
	if err := dev.Run(ctx, dirArg(rest), stdout, dev.Options{Manual: manual, Login: true}); err != nil {
		code := fail(stderr, err)
		if errs.Code(err) == "E-DEV-012" {
			if link, ok := dev.RunningLogin(ctx, dirArg(rest)); ok {
				fmt.Fprintf(stderr, "aicoded dev: log in to the running one at %s\n", link)
			}
		}
		return code
	}
	return exitOK
}

// detachDev starts aicoded dev for dir in the background, with the apps manual run by hand, waits
// until no app is starting and prints their state, as awaitDev does. When an aicoded dev already
// runs for dir, also one that is still starting, it waits for that one instead and starts none.
// It returns dev.ErrNoDetach where aicoded dev cannot run in the background.
func detachDev(ctx context.Context, dir string, manual []string, stdout, stderr io.Writer) (int, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return fail(stderr, err), nil
	}
	if _, sock, ok := dev.FindRunning(ctx, root); ok {
		return awaitDev(ctx, control.Dial(sock), nil, root, stdout, stderr), nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fail(stderr, err), nil
	}
	args := []string{"dev"}
	for _, m := range manual {
		args = append(args, "--manual", m)
	}
	proc, err := dev.Detach(ctx, exe, append(args, root), root)
	if errors.Is(err, dev.ErrNoDetach) {
		return exitUsage, err
	}
	if err != nil {
		return fail(stderr, err), nil
	}
	state, err := dev.StatePath(root)
	if err != nil {
		return fail(stderr, err), nil
	}
	return awaitDev(ctx, control.Dial(control.SocketPath(state)), proc, root, stdout, stderr), nil
}

// awaitDev waits, for at most 10 minutes, until no app of the aicoded dev that c reaches is
// starting, then prints the state of the apps. It fails when an app failed in proc, the aicoded
// dev it started for root, and succeeds for one that ran already, with proc nil. An aicoded dev of
// another control protocol fails it at once, with E-DEV-013. When proc exits first, it waits for
// another aicoded dev that runs for root, or prints the end of proc's output and fails. When it
// stops waiting early, it says that aicoded dev still runs and how to stop it.
func awaitDev(ctx context.Context, c *control.Client, proc *os.Process, root string, stdout, stderr io.Writer) int {
	var exited chan struct{}
	if proc != nil {
		exited = make(chan struct{})
		go func() {
			_, _ = proc.Wait()
			close(exited)
		}()
	}
	deadline := time.After(detachWait)
	tick := time.NewTicker(detachPoll)
	defer tick.Stop()
	for {
		actx, cancel := context.WithTimeout(ctx, askTimeout)
		st, err := c.Status(actx)
		cancel()
		if errs.Code(err) == "E-DEV-013" {
			return fail(stderr, err)
		}
		if err == nil && !slices.ContainsFunc(st.Apps, func(a devapi.App) bool { return a.State == devapi.Starting }) {
			printStatus(stdout, st)
			if proc != nil && slices.ContainsFunc(st.Apps, func(a devapi.App) bool { return a.State == devapi.Failed }) {
				return exitFail
			}
			return exitOK
		}
		select {
		case <-exited:
			if _, sock, ok := dev.FindRunning(ctx, root); ok {
				c, proc, exited = control.Dial(sock), nil, nil
				continue
			}
			fmt.Fprintf(stderr, "aicoded dev stopped; the end of its output:\n%s", logEnd(root))
			return exitFail
		case <-deadline:
			fmt.Fprintf(stderr, "aicoded dev: the apps did not start within %s; %s\n", detachWait, stillRuns(proc))
			return exitFail
		case <-ctx.Done():
			fmt.Fprintf(stderr, "aicoded dev: stopped waiting; %s\n", stillRuns(proc))
			return exitFail
		case <-tick.C:
		}
	}
}

// stillRuns tells that the aicoded dev proc, or one that ran already when proc is nil, goes on
// starting in the background, and how to reach it.
func stillRuns(proc *os.Process) string {
	who := "aicoded dev"
	if proc != nil {
		who = fmt.Sprintf("aicoded dev (process %d)", proc.Pid)
	}
	return who + " goes on starting in the background: aicoded dev status shows its apps, and aicoded dev stop stops it"
}

// logEnd returns the last lines of the dev.log of root.
func logEnd(root string) string {
	path, err := dev.LogPath(root)
	if err != nil {
		return err.Error() + "\n"
	}
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return err.Error() + "\n"
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > tailBytes {
		if _, err := f.Seek(-tailBytes, io.SeekEnd); err != nil {
			return err.Error() + "\n"
		}
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return err.Error() + "\n"
	}
	lines := bytes.SplitAfter(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	end := bytes.Join(lines[max(0, len(lines)-logTail):], nil)
	return string(end) + "\n"
}

// runDevStatus runs aicoded dev status with the arguments after it.
func runDevStatus(args []string, stdout, stderr io.Writer) int {
	rest, code, ok := parseArgs(newFlags("dev status", stderr), args, 0, 1)
	if !ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := localDev(ctx, dirArg(rest))
	if err != nil {
		return fail(stderr, err)
	}
	st, err := c.Status(ctx)
	if err != nil {
		return fail(stderr, err)
	}
	printStatus(stdout, st)
	return exitOK
}

// runDevRestart runs aicoded dev restart with the arguments after it.
func runDevRestart(args []string, stdout, stderr io.Writer) int {
	rest, code, ok := parseArgs(newFlags("dev restart", stderr), args, 1, 2)
	if !ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := localDev(ctx, dirArg(rest[1:]))
	if err != nil {
		return fail(stderr, err)
	}
	a, err := c.Restart(ctx, rest[0])
	if err != nil {
		return fail(stderr, err)
	}
	printApp(stdout, a)
	if a.State == devapi.Failed {
		return exitFail
	}
	return exitOK
}

// runDevStop runs aicoded dev stop with the arguments after it, and returns once aicoded dev has
// stopped.
func runDevStop(args []string, stderr io.Writer) int {
	rest, code, ok := parseArgs(newFlags("dev stop", stderr), args, 0, 1)
	if !ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := localDev(ctx, dirArg(rest))
	if err != nil {
		return fail(stderr, err)
	}
	if err := c.Shutdown(ctx); err != nil {
		return fail(stderr, err)
	}
	deadline := time.After(stopWait)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, _, ok := dev.FindRunning(ctx, dirArg(rest)); !ok && ctx.Err() == nil {
			return exitOK
		}
		select {
		case <-deadline:
			return fail(stderr, fmt.Errorf("aicoded dev did not stop within %s", stopWait))
		case <-ctx.Done():
			return fail(stderr, ctx.Err())
		case <-tick.C:
		}
	}
}

// localDev returns the client of the aicoded dev that runs for dir or a folder above it, or
// E-DEV-022 when none does.
func localDev(ctx context.Context, dir string) (*control.Client, error) {
	if _, sock, ok := dev.FindRunning(ctx, dir); ok {
		return control.Dial(sock), nil
	}
	return nil, errs.New("E-DEV-022", "aicoded dev does not run for this folder", "run aicoded dev --detach in the app's folder")
}

// printStatus prints each app of st as printApp does.
func printStatus(w io.Writer, st devapi.Status) {
	for _, a := range st.Apps {
		printApp(w, a)
	}
}

// printApp prints the line <name>  <state>  <url> of a, then each of its problems.
func printApp(w io.Writer, a devapi.App) {
	fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("%s  %s  %s", a.Name, a.State, a.URL), " "))
	for _, p := range a.Problems {
		fmt.Fprintln(w, p.String())
	}
}
