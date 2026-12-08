package main

import (
	"cmp"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"aicoded.dev/framework/cmd/aicoded/internal/devapi"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/problem"
)

const (
	// devTraces is how many of the newest traces aicoded traces --env dev reads the spans of.
	devTraces = 200
	// mailLimit is how many messages aicoded mail list prints by default, and mailMost at most.
	mailLimit = 100
	mailMost  = 1000
	// mailText bounds the text and the HTML of a message that aicoded mail get prints.
	mailText = 64 << 10
)

// devLogs returns the log lines of the app q.App in the aicoded dev that runs for dir, newest
// first, as the platform's log lines are: of q.Level or higher, of the trace q.Trace, holding
// contains, at most q.Limit. It reads nothing of the platform.
func devLogs(ctx context.Context, dir string, q platform.TelemetryQuery, contains string) ([]platform.LogLine, error) {
	c, err := localDev(ctx, dir)
	if err != nil {
		return nil, err
	}
	es, err := c.Logs(ctx, devapi.LogQuery{App: q.App, Level: q.Level, TraceID: q.Trace, Contains: contains, Limit: q.Limit})
	if err != nil {
		return nil, err
	}
	lines := make([]platform.LogLine, 0, len(es))
	for _, e := range slices.Backward(es) {
		lines = append(lines, devLine(e))
	}
	return platform.CleanLogs(lines), nil
}

// devSpans returns the spans of the app q.App in the aicoded dev that runs for dir, newest first,
// as the platform's spans are, each with its app: those of the trace q.Trace, of every app when
// q.App is "", at most q.Limit or 1000, or else those of its newest traces, at most q.Limit or 100.
// It reads nothing of the platform.
func devSpans(ctx context.Context, dir string, q platform.TelemetryQuery) ([]appSpan, error) {
	if q.Limit < 0 || q.Limit > platform.MaxRows {
		return nil, fmt.Errorf("limit %d is not between 1 and %d", q.Limit, platform.MaxRows)
	}
	c, err := localDev(ctx, dir)
	if err != nil {
		return nil, err
	}
	ids, limit := []string{q.Trace}, cmp.Or(q.Limit, platform.MaxRows)
	if q.Trace == "" {
		ts, err := c.Traces(ctx, devapi.TraceQuery{App: q.App, Limit: devTraces})
		if err != nil {
			return nil, err
		}
		ids, limit = ids[:0], cmp.Or(q.Limit, 100)
		for _, t := range ts {
			ids = append(ids, t.TraceID)
		}
	}
	var out []devapi.Span
	for _, id := range ids {
		t, err := c.Trace(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, sp := range t.Spans {
			if q.App == "" || sp.App == q.App {
				out = append(out, sp)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b devapi.Span) int { return b.Start.Compare(a.Start) })
	spans := []appSpan{}
	for _, sp := range out[:min(limit, len(out))] {
		spans = append(spans, cleanSpan(sp))
	}
	return spans, nil
}

// cleanSpan is sp as a span of the platform, with its app, every text fit to print.
func cleanSpan(sp devapi.Span) appSpan {
	return appSpan{App: platform.Clean(sp.App, 63), Span: platform.CleanSpans([]platform.Span{devSpan(sp)})[0]}
}

// devLine is e, a line of a log in aicoded dev, as a line of the platform's logs. A line that
// aicoded dev wrote about the app, not the app itself, has its source as an attribute.
func devLine(e devapi.LogEntry) platform.LogLine {
	l := platform.LogLine{Time: e.Time, Level: e.Level, Body: e.Message, TraceID: e.TraceID, Env: localEnv}
	if len(e.Attrs) > 0 || (e.Source != "" && e.Source != "app") {
		l.Attributes = map[string]string{}
	}
	for k, v := range e.Attrs {
		s, ok := v.(string)
		if !ok {
			data, err := json.Marshal(v)
			s = string(data)
			if err != nil {
				s = fmt.Sprint(v)
			}
		}
		l.Attributes[k] = s
	}
	if e.Source != "" && e.Source != "app" {
		l.Attributes["source"] = e.Source
	}
	return l
}

// devSpan is sp, a span in aicoded dev, as a span of the platform: a failed span has the status
// Error, with its error as the message, and any other the status Unset.
func devSpan(sp devapi.Span) platform.Span {
	out := platform.Span{Time: sp.Start, TraceID: sp.TraceID, SpanID: sp.SpanID, ParentSpanID: sp.ParentID, Name: sp.Name,
		DurationNS: int64(math.Round(sp.DurationMS * float64(time.Millisecond))), Status: "Unset", Env: localEnv, Attributes: sp.Attrs}
	if sp.Error != "" {
		out.Status, out.StatusMessage = "Error", sp.Error
	}
	return out
}

// broken is what went wrong in aicoded dev, as aicoded what-broke prints it.
type broken struct {
	Problems []problem.Problem `json:"problems"`
	Errors   []appLine         `json:"errors"`
	Failed   []appSpan         `json:"failed_spans"`
}

// appLine is a log line of the app App.
type appLine struct {
	App string `json:"app"`
	platform.LogLine
}

// appSpan is a span of the app App.
type appSpan struct {
	App string `json:"app"`
	platform.Span
}

// runWhatBroke runs aicoded what-broke with the arguments after the command.
func runWhatBroke(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("what-broke", stderr)
	app := fs.String("app", "", "only the app with this `name`; every app of the aicoded dev by default")
	asJSON := fs.Bool("json", false, "print what broke as JSON, oldest first")
	rest, code, ok := parseArgs(fs, args, 0, 1)
	if !ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := localDev(ctx, dirArg(rest))
	if err != nil {
		return fail(stderr, err)
	}
	b, err := c.WhatBroke(ctx, *app)
	if err != nil {
		return fail(stderr, err)
	}
	out := brokenOf(b)
	if *asJSON {
		return printJSON(out, stdout, stderr)
	}
	printBroken(stdout, out)
	return exitOK
}

// brokenOf returns b with every text fit to print.
func brokenOf(b devapi.Broken) broken {
	out := broken{Problems: []problem.Problem{}, Errors: []appLine{}, Failed: []appSpan{}}
	for _, p := range b.Problems {
		out.Problems = append(out.Problems, problem.Problem{App: platform.Clean(p.App, 63), Code: platform.Clean(p.Code, 16),
			Pos: platform.Clean(p.Pos, 300), Message: platform.CleanLines(p.Message, 4000), Fix: platform.Clean(p.Fix, 500),
			Docs: platform.Clean(p.Docs, 300)})
	}
	for _, e := range b.Errors {
		out.Errors = append(out.Errors, appLine{App: platform.Clean(e.App, 63), LogLine: platform.CleanLogs([]platform.LogLine{devLine(e)})[0]})
	}
	for _, sp := range b.Failed {
		out.Failed = append(out.Failed, cleanSpan(sp))
	}
	return out
}

// printBroken prints the problems of b, then its log lines and spans as aicoded logs and traces
// print them, each after its app.
func printBroken(w io.Writer, b broken) {
	if len(b.Problems)+len(b.Errors)+len(b.Failed) == 0 {
		fmt.Fprintln(w, "Nothing broke in aicoded dev.")
		return
	}
	for _, p := range b.Problems {
		fmt.Fprintln(w, p.String())
	}
	if len(b.Errors) > 0 {
		fmt.Fprintln(w, "Errors in the logs:")
		for _, l := range b.Errors {
			fmt.Fprintln(w, l.App+" "+logLine(l.LogLine))
		}
	}
	if len(b.Failed) > 0 {
		fmt.Fprintln(w, "Failed spans:")
		for _, s := range b.Failed {
			fmt.Fprintln(w, s.App+" "+spanLine(s.Span, 0, true))
		}
	}
}

// runMail runs aicoded mail list, get or receive with the arguments after mail.
func runMail(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "list":
			return runMailList(args[1:], stdout, stderr)
		case "get":
			return runMailGet(args[1:], stdout, stderr)
		case "receive":
			return runMailReceive(args[1:], stdout, stderr)
		}
	}
	return usageError(newFlags("mail", stderr), stderr, "give mail list, get or receive")
}

// parseLead is parseArgs for a command that takes exactly n arguments, which may come before the
// flags as well as after them.
func parseLead(fs *flag.FlagSet, args []string, n int) (rest []string, code int, ok bool) {
	i := 0
	for i < n && i < len(args) && !strings.HasPrefix(args[i], "-") {
		i++
	}
	rest, code, ok = parseArgs(fs, args[i:], n-i, n-i)
	return append(args[:i:i], rest...), code, ok
}

// runMailList runs aicoded mail list with the arguments after it.
func runMailList(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("mail list", stderr)
	limit := fs.Int("limit", 0, fmt.Sprintf("the newest `messages` to list, 1 to %d; %d by default", mailMost, mailLimit))
	asJSON := fs.Bool("json", false, "print the messages as JSON, newest first")
	rest, code, ok := parseLead(fs, args, 1)
	if !ok {
		return code
	}
	if *limit < 0 || *limit > mailMost {
		return usageError(fs, stderr, fmt.Sprintf("--limit is 1 to %d", mailMost))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := localDev(ctx, ".")
	if err != nil {
		return fail(stderr, err)
	}
	ms, err := c.Mail(ctx, rest[0])
	if err != nil {
		return fail(stderr, err)
	}
	slices.SortStableFunc(ms, func(a, b devapi.MailSummary) int { return b.Time.Compare(a.Time) })
	ms = ms[:min(cmp.Or(*limit, mailLimit), len(ms))]
	for i := range ms {
		ms[i] = cleanSummary(ms[i])
	}
	if *asJSON {
		return printJSON(ms, stdout, stderr)
	}
	if len(ms) == 0 {
		fmt.Fprintf(stdout, "No mail of %s in aicoded dev.\n", platform.Clean(rest[0], 63))
		return exitOK
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "id\tfolder\ttime\tfrom\tto\tsubject")
	for _, m := range ms {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", m.ID, m.Folder, stamp(m.Time), m.From, strings.Join(m.To, ", "), m.Subject)
	}
	_ = tw.Flush()
	return exitOK
}

// runMailGet runs aicoded mail get with the arguments after it.
func runMailGet(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("mail get", stderr)
	asJSON := fs.Bool("json", false, "print the message as JSON")
	rest, code, ok := parseLead(fs, args, 2)
	if !ok {
		return code
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := localDev(ctx, ".")
	if err != nil {
		return fail(stderr, err)
	}
	m, err := c.MailGet(ctx, rest[0], rest[1])
	if err != nil {
		return fail(stderr, err)
	}
	m = cleanMail(m)
	if *asJSON {
		return printJSON(m, stdout, stderr)
	}
	printMail(stdout, m)
	return exitOK
}

// printMail prints the headers of m, its attachments, then its text and its HTML.
func printMail(w io.Writer, m devapi.Mail) {
	fmt.Fprintln(w, "From: "+m.From)
	fmt.Fprintln(w, "To: "+strings.Join(m.To, ", "))
	if len(m.Cc) > 0 {
		fmt.Fprintln(w, "Cc: "+strings.Join(m.Cc, ", "))
	}
	if len(m.Bcc) > 0 {
		fmt.Fprintln(w, "Bcc: "+strings.Join(m.Bcc, ", "))
	}
	if m.ReplyTo != "" {
		fmt.Fprintln(w, "Reply-To: "+m.ReplyTo)
	}
	fmt.Fprintln(w, "Subject: "+m.Subject)
	fmt.Fprintln(w, "Time: "+stamp(m.Time))
	fmt.Fprintln(w, "Folder: "+m.Folder)
	for _, a := range m.Attachments {
		fmt.Fprintf(w, "Attachment: %s (%s, %d bytes)\n", a.Name, a.Type, a.Size)
	}
	if m.Text != "" {
		fmt.Fprintln(w)
		fmt.Fprintln(w, m.Text)
	}
	if m.HTML != "" {
		fmt.Fprintln(w, "\nHTML:")
		fmt.Fprintln(w, m.HTML)
	}
}

// cleanSummary returns m with every text fit to print.
func cleanSummary(m devapi.MailSummary) devapi.MailSummary {
	m.ID, m.Folder, m.From, m.Subject = platform.Clean(m.ID, 64), platform.Clean(m.Folder, 32), platform.Clean(m.From, 320), platform.Clean(m.Subject, 1000)
	m.To = cleanAddresses(m.To)
	return m
}

// cleanMail returns m with every text fit to print; its text and HTML keep their line breaks.
func cleanMail(m devapi.Mail) devapi.Mail {
	m.MailSummary = cleanSummary(m.MailSummary)
	m.Cc, m.Bcc, m.ReplyTo = cleanAddresses(m.Cc), cleanAddresses(m.Bcc), platform.Clean(m.ReplyTo, 320)
	m.Text, m.HTML = platform.CleanLines(m.Text, mailText), platform.CleanLines(m.HTML, mailText)
	for i, a := range m.Attachments {
		m.Attachments[i] = devapi.Attachment{Name: platform.Clean(a.Name, 255), Type: platform.Clean(a.Type, 128), Size: a.Size}
	}
	return m
}

func cleanAddresses(as []string) []string {
	if as == nil {
		return nil
	}
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = platform.Clean(a, 320)
	}
	return out
}

// runMailReceive runs aicoded mail receive with the arguments after it.
func runMailReceive(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("mail receive", stderr)
	from := fs.String("from", "", "the sender's `address`")
	subject := fs.String("subject", "", "the message's `subject`")
	text := fs.String("text", "", "the message's plain `text`")
	rest, code, ok := parseLead(fs, args, 1)
	if !ok {
		return code
	}
	if *from == "" {
		return usageError(fs, stderr, "--from must give the sender's address")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := localDev(ctx, ".")
	if err != nil {
		return fail(stderr, err)
	}
	id, err := c.MailReceive(ctx, rest[0], devapi.InboundMail{From: *from, Subject: *subject, Text: *text})
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Delivered %s to the inbox of %s.\n", platform.Clean(id, 64), platform.Clean(rest[0], 63))
	return exitOK
}
