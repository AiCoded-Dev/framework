package main

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/manifest"
)

// localEnv is the environment of the aicoded dev on this computer, which --env dev reads.
const localEnv = "dev"

// telemetryFlags are the flags aicoded logs and aicoded traces share.
type telemetryFlags struct {
	app, env, since, until, trace, org *string
	limit                              *int
	json                               *bool
}

// traceNote is what --trace reads in aicoded dev, by what the command reads.
var traceNote = map[string]string{"spans": "; in aicoded dev, the spans of every app, each after its app, unless --app is given"}

func addTelemetryFlags(fs *flag.FlagSet, what string) telemetryFlags {
	return telemetryFlags{
		app:   fs.String("app", "", "read the app with this `name`, instead of the app in the folder"),
		env:   fs.String("env", "", "the `environment` to read: dev, the aicoded dev that runs for the folder, or preview or production on the platform; it must be given"),
		since: fs.String("since", "", "on the platform, read from this `time` on: RFC 3339, such as 2026-10-24T09:00:00Z, or a while ago, such as 30m, 6h or 2d; an hour before --until by default"),
		until: fs.String("until", "", "on the platform, read up to this `time`, as --since takes it; now by default"),
		trace: fs.String("trace", "", "only the "+what+" of this trace `id`"+traceNote[what]),
		limit: fs.Int("limit", 0, "the newest `rows` to read, 1 to 1000; 100 by default, and every span of a trace up to 1000 with --trace"),
		json:  fs.Bool("json", false, "print the "+what+" as JSON, newest first"),
		org:   fs.String("org", "", orgUsage),
	}
}

// query returns the query the flags give, of the app in dir when --app is not given, with times
// relative to now on the platform. With every true, a trace in aicoded dev without --app is read
// of every app, with App "". Flags that are not valid together are a usage error, which ok false
// reports.
func (f telemetryFlags) query(fs *flag.FlagSet, dir string, now time.Time, every bool) (q platform.TelemetryQuery, ok bool, err error) {
	bad := ""
	switch {
	case *f.env == "":
		bad = "give --env dev, preview or production"
	case *f.env != localEnv && !slices.Contains(platform.Envs, *f.env):
		bad = "--env is dev, preview or production"
	case *f.env == localEnv && (*f.since != "" || *f.until != "" || *f.org != ""):
		bad = "--since, --until and --org read the platform; aicoded dev keeps the newest rows of its apps"
	}
	if bad != "" {
		usageError(fs, fs.Output(), bad)
		return q, false, nil
	}
	q = platform.TelemetryQuery{App: *f.app, Env: *f.env, Trace: *f.trace, Limit: *f.limit}
	if everyApp := every && q.Env == localEnv && q.Trace != ""; q.App == "" && !everyApp {
		m, err := manifest.Load(filepath.Join(dir, manifest.FileName))
		if err != nil {
			return q, true, err
		}
		q.App = m.App
	}
	if q.Env == localEnv {
		return q, true, nil
	}
	if q.Since, err = platform.When("--since", *f.since, now); err != nil {
		return q, true, err
	}
	q.Until, err = platform.When("--until", *f.until, now)
	return q, true, err
}

// runLogs runs aicoded logs with the arguments after the command.
func runLogs(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("logs", stderr)
	f := addTelemetryFlags(fs, "log lines")
	level := fs.String("level", "", "only lines of this `level` or higher: DEBUG, INFO, WARN or ERROR")
	contains := fs.String("contains", "", "in aicoded dev, only lines whose text holds this `text`, in any case")
	rest, code, ok := parseArgs(fs, args, 0, 1)
	if !ok {
		return code
	}
	if *contains != "" && slices.Contains(platform.Envs, *f.env) {
		return usageError(fs, stderr, "--contains reads aicoded dev only; on the platform, narrow the lines with --level, --trace, --since and --until")
	}
	q, ok, err := f.query(fs, dirArg(rest), time.Now(), false)
	switch {
	case !ok:
		return exitUsage
	case err != nil:
		return fail(stderr, err)
	}
	q.Level = strings.ToUpper(*level)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var lines []platform.LogLine
	if q.Env == localEnv {
		lines, err = devLogs(ctx, dirArg(rest), q, *contains)
	} else {
		var c *platform.Client
		if c, err = orgClient(dirArg(rest), *f.org, stdout); err == nil {
			lines, err = c.Logs(ctx, q)
		}
	}
	if err != nil {
		return fail(stderr, err)
	}
	if *f.json {
		return printJSON(lines, stdout, stderr)
	}
	if len(lines) == 0 {
		fmt.Fprintf(stdout, "No log lines of %s in %s.\n", q.App, q.Env)
		return exitOK
	}
	for _, l := range slices.Backward(lines) {
		fmt.Fprintln(stdout, logLine(l))
	}
	return exitOK
}

// logLine is the line aicoded logs prints for l.
func logLine(l platform.LogLine) string {
	line := fmt.Sprintf("%s %-5s %s", stamp(l.Time), l.Level, l.Body)
	if l.TraceID != "" {
		line += "  trace " + l.TraceID
	}
	return line
}

// runTraces runs aicoded traces with the arguments after the command.
func runTraces(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("traces", stderr)
	f := addTelemetryFlags(fs, "spans")
	rest, code, ok := parseArgs(fs, args, 0, 1)
	if !ok {
		return code
	}
	q, ok, err := f.query(fs, dirArg(rest), time.Now(), true)
	switch {
	case !ok:
		return exitUsage
	case err != nil:
		return fail(stderr, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var spans []platform.Span
	var apps []string // the app of each span, for a trace of every app in aicoded dev
	if q.Env == localEnv {
		var as []appSpan
		if as, err = devSpans(ctx, dirArg(rest), q); err == nil && q.App == "" {
			if *f.json {
				return printJSON(as, stdout, stderr)
			}
			apps = make([]string, 0, len(as))
		}
		spans = make([]platform.Span, 0, len(as))
		for _, a := range as {
			spans = append(spans, a.Span)
			if apps != nil {
				apps = append(apps, a.App)
			}
		}
	} else if c, cerr := orgClient(dirArg(rest), *f.org, stdout); cerr != nil {
		err = cerr
	} else if q.Trace != "" {
		spans, err = c.Trace(ctx, q)
	} else {
		spans, err = c.Spans(ctx, q)
	}
	if err != nil {
		return fail(stderr, err)
	}
	if *f.json {
		return printJSON(spans, stdout, stderr)
	}
	if len(spans) == 0 {
		fmt.Fprintf(stdout, "No spans of %s in %s.\n", cmp.Or(q.App, "the trace"), q.Env)
		return exitOK
	}
	depth := depths(spans)
	for i, s := range slices.Backward(spans) {
		line := spanLine(s, depth[s.SpanID], q.Trace == "")
		if apps != nil {
			line = apps[i] + " " + line
		}
		fmt.Fprintln(stdout, line)
	}
	return exitOK
}

// spanLine is the line aicoded traces prints for s, depth spans below its root, with its trace
// when withTrace.
func spanLine(s platform.Span, depth int, withTrace bool) string {
	line := fmt.Sprintf("%s %s%s  %s", stamp(s.Time), strings.Repeat("  ", depth), s.Name, time.Duration(s.DurationNS))
	if s.Status == "Error" {
		line += "  failed"
		if s.StatusMessage != "" {
			line += ": " + s.StatusMessage
		}
	}
	if withTrace {
		line += "  trace " + s.TraceID
	}
	return line
}

// depths returns how deep each span is below the spans of the list that hold it.
func depths(spans []platform.Span) map[string]int {
	parent := map[string]string{}
	for _, s := range spans {
		parent[s.SpanID] = s.ParentSpanID
	}
	out := map[string]int{}
	for _, s := range spans {
		n := 0
		for p := parent[s.SpanID]; p != "" && n < len(spans); p = parent[p] {
			if _, ok := parent[p]; !ok {
				break
			}
			n++
		}
		out[s.SpanID] = n
	}
	return out
}

// stamp writes t as the logs show it: in UTC, to the millisecond.
func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func printJSON(v any, stdout, stderr io.Writer) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fail(stderr, err)
	}
	return exitOK
}

// runHealth runs aicoded health with the arguments after the command.
func runHealth(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("health", stderr)
	app := fs.String("app", "", "read the app with this `name`, instead of the app in the folder")
	env := fs.String("env", "production", "the `environment` to read, preview or production")
	since := fs.String("since", "", "read from this `time` on: RFC 3339, such as 2026-10-24T09:00:00Z, or a while ago, such as 30m, 6h or 2d; an hour before --until by default")
	until := fs.String("until", "", "read up to this `time`, as --since takes it; now by default")
	asJSON := fs.Bool("json", false, "print the health as JSON, as the platform answers it")
	org := fs.String("org", "", orgUsage)
	rest, code, ok := parseArgs(fs, args, 0, 1)
	if !ok {
		return code
	}
	name := *app
	if name == "" {
		m, err := manifest.Load(filepath.Join(dirArg(rest), manifest.FileName))
		if err != nil {
			return fail(stderr, err)
		}
		name = m.App
	}
	now := time.Now()
	from, err := platform.When("--since", *since, now)
	if err != nil {
		return fail(stderr, platform.HealthError(err))
	}
	to, err := platform.When("--until", *until, now)
	if err != nil {
		return fail(stderr, platform.HealthError(err))
	}
	c, err := orgClient(dirArg(rest), *org, stdout)
	if err != nil {
		return fail(stderr, err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h, err := c.Health(ctx, name, *env, from, to)
	if err != nil {
		return fail(stderr, err)
	}
	if *asJSON {
		return printJSON(h, stdout, stderr)
	}
	printHealth(stdout, name, *env, h)
	return exitOK
}

// printHealth prints the health h of the app in env: the steps with requests, then the pages and
// outside services.
func printHealth(w io.Writer, app, env string, h platform.Health) {
	var busy []platform.HealthPoint
	for _, p := range h.Series {
		if p.PerSecond > 0 {
			busy = append(busy, p)
		}
	}
	if len(busy) == 0 {
		fmt.Fprintf(w, "No requests to %s in %s in this time.\n", app, env)
	} else {
		step := time.Duration(h.StepSeconds) * time.Second
		from, to := h.Series[0].At.UTC(), h.Series[len(h.Series)-1].At.UTC().Add(step)
		until := to.Format("2006-01-02 15:04")
		if from.Format(time.DateOnly) == to.Format(time.DateOnly) {
			until = to.Format("15:04")
		}
		fmt.Fprintf(w, "Health of %s in %s from %s to %s UTC, %s:\n", app, env, from.Format("2006-01-02 15:04"), until, steps(step))
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "time\trequests/s\tp50 ms\tp95 ms\tp99 ms\tfailed\tclient errors (4xx)")
		for _, p := range busy {
			fmt.Fprintf(tw, "%s\t%.2f\t%s\t%s\t%s\t%s\t%s\n", p.At.UTC().Format("2006-01-02 15:04"), p.PerSecond, latency(p.P50Ms),
				latency(p.P95Ms), latency(p.P99Ms), percent(p.FailedShare), percent(p.Client4xxShare))
		}
		_ = tw.Flush()
		if len(busy) < len(h.Series) {
			fmt.Fprintln(w, "Steps without requests are left out.")
		}
	}
	if len(h.Targets) > 0 {
		fmt.Fprintln(w)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "kind\ttarget\trequests\tp95 ms\tfailed")
		for _, t := range h.Targets {
			var p95 *float64
			if t.P95Ms > 0 {
				p95 = &t.P95Ms
			}
			fmt.Fprintf(tw, "%s\t%s\t%d\t%s\t%s\n", t.Shown(), t.Target, t.Requests, latency(p95), percent(t.FailedShare))
		}
		_ = tw.Flush()
	}
	if h.NotRecorded != nil && *h.NotRecorded > 0 {
		fmt.Fprintf(w, "\n%d requests were not recorded.\n", *h.NotRecorded)
	}
}

// steps names the step of a series.
func steps(step time.Duration) string {
	switch step {
	case time.Minute:
		return "by the minute"
	case time.Hour:
		return "by the hour"
	}
	return "in steps of " + step.String()
}

// latency writes a latency in milliseconds, or a dash when none was timed.
func latency(ms *float64) string {
	if ms == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f", *ms)
}

func percent(share float64) string { return fmt.Sprintf("%.1f%%", share*100) }
