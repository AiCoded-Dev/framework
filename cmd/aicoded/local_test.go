package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/control"
	"aicoded.dev/framework/cmd/aicoded/internal/dev"
	"aicoded.dev/framework/cmd/aicoded/internal/devapi"
	"aicoded.dev/framework/cmd/aicoded/internal/problem"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
)

var (
	at    = time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)
	spans = []devapi.Span{
		{TraceID: traceID, SpanID: "1111111111111111", App: "demo", Name: "GET /", Start: at, DurationMS: 3, Error: "E-SQL-001"},
		{TraceID: traceID, SpanID: "2222222222222222", ParentID: "1111111111111111", App: "demo", Name: "sql.query\x1b[2J",
			Start: at.Add(time.Millisecond), DurationMS: 1.5},
		{TraceID: traceID, SpanID: "3333333333333333", ParentID: "2222222222222222", App: "billing", Name: "rpc", Start: at.Add(2 * time.Millisecond)},
	}
	failed = devapi.LogEntry{Time: at.Add(time.Second), App: "demo", Source: "app", Level: "ERROR", Message: "failed\x1b[2J", TraceID: traceID}
	sentAt = devapi.MailSummary{ID: "sent-1", Folder: "sent", From: "ops@acme.example", To: []string{"a@acme.example"}, Subject: "Hi\x1b[2J", Time: at}
	inbox  = devapi.MailSummary{ID: "inbox-1", Folder: "inbox", From: "b@acme.example", To: []string{"ops@acme.example"}, Subject: "Re", Time: at.Add(time.Minute)}
)

// devFake answers as an aicoded dev would, and keeps the arguments of each call.
type devFake struct {
	mu   sync.Mutex
	args [][]any
}

func (f *devFake) got(args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.args = append(f.args, args)
}

func (f *devFake) calls() [][]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.args
}

func (f *devFake) Status(context.Context) (devapi.Status, error) { return devapi.Status{}, nil }

func (f *devFake) Restart(context.Context, string) (devapi.App, error) { return devapi.App{}, nil }

func (f *devFake) Logs(_ context.Context, q devapi.LogQuery) ([]devapi.LogEntry, error) {
	f.got("logs", q)
	return []devapi.LogEntry{{Time: at, App: "demo", Source: "app", Level: "INFO", Message: "started"}, failed}, nil
}

func (f *devFake) Traces(_ context.Context, q devapi.TraceQuery) ([]devapi.TraceSummary, error) {
	f.got("traces", q)
	return []devapi.TraceSummary{devapi.Summarize(traceID, spans)}, nil
}

func (f *devFake) Trace(_ context.Context, id string) (devapi.Trace, error) {
	f.got("trace", id)
	return devapi.Trace{TraceID: id, Spans: spans}, nil
}

func (f *devFake) Mail(_ context.Context, app string) ([]devapi.MailSummary, error) {
	f.got("mail", app)
	return []devapi.MailSummary{sentAt, inbox}, nil
}

func (f *devFake) MailGet(_ context.Context, app, id string) (devapi.Mail, error) {
	f.got("mail/get", app, id)
	return devapi.Mail{MailSummary: sentAt, Text: "Hello\x07\nworld", Attachments: []devapi.Attachment{{Name: "a.csv", Type: "text/csv", Size: 12}}}, nil
}

func (f *devFake) MailReceive(_ context.Context, app string, m devapi.InboundMail) (string, error) {
	f.got("mail/receive", app, m)
	return "inbox-2", nil
}

func (f *devFake) WhatBroke(_ context.Context, app string) (devapi.Broken, error) {
	f.got("what-broke", app)
	return devapi.Broken{
		Problems: []problem.Problem{{App: "demo", Code: "E-CHK-002", Pos: "main.go:3", Message: "undefined: x", Fix: "fix the Go code at this line"}},
		Errors:   []devapi.LogEntry{failed},
		Failed:   spans[:1],
	}, nil
}

func (f *devFake) Shutdown(context.Context) error { return nil }

// fakeDev serves a devFake as the aicoded dev of the app demo in a new folder, which also holds
// an .aicoded/platform.json of another platform, with no sign-in and a platform address that is
// not valid. It returns the folder, the fake and a function that runs aicoded there.
func fakeDev(t *testing.T) (string, *devFake, func(args ...string) (int, string, string)) {
	testhome.Set(t)
	t.Setenv("AICODED_PLATFORM", "ftp://nowhere")
	root := demoDir(t)
	require.NoError(t, os.Mkdir(filepath.Join(root, ".aicoded"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".aicoded", "platform.json"), []byte(`{"platform":"https://elsewhere.example","org":"acme"}`), 0o600))
	state, err := dev.StateDir(root)
	require.NoError(t, err)
	l, err := control.Listen(t.Context(), control.SocketPath(state))
	require.NoError(t, err)
	f := &devFake{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- control.Serve(ctx, l, f) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})
	t.Chdir(root)
	return root, f, func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := run(args, &out, &errOut)
		return code, out.String(), errOut.String()
	}
}

func TestWhatBroke(t *testing.T) {
	_, f, aicoded := fakeDev(t)

	code, out, errOut := aicoded("what-broke", "--app", "demo")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "demo: main.go:3: E-CHK-002: undefined: x\n  fix: fix the Go code at this line\n  docs: https://aicoded.dev/docs/errors/E-CHK-002\n"+
		"Errors in the logs:\ndemo 2026-09-29T12:00:01.000Z ERROR failed?[2J  trace "+traceID+"\n"+
		"Failed spans:\ndemo 2026-09-29T12:00:00.000Z GET /  3ms  failed: E-SQL-001  trace "+traceID+"\n", out)

	code, out, errOut = aicoded("what-broke", "--json")
	require.Equal(t, 0, code, errOut)
	var b struct {
		Problems []problem.Problem `json:"problems"`
		Errors   []struct{ App, Body string }
	}
	require.NoError(t, json.Unmarshal([]byte(out), &b))
	assert.Equal(t, "main.go:3", b.Problems[0].Pos)
	assert.Equal(t, []struct{ App, Body string }{{"demo", "failed?[2J"}}, b.Errors)
	assert.Equal(t, [][]any{{"what-broke", "demo"}, {"what-broke", ""}}, f.calls())
}

func TestMailCommands(t *testing.T) {
	_, f, aicoded := fakeDev(t)

	code, out, errOut := aicoded("mail", "list", "demo")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "id       folder  time                      from              to                subject\n"+
		"inbox-1  inbox   2026-09-29T12:01:00.000Z  b@acme.example    ops@acme.example  Re\n"+
		"sent-1   sent    2026-09-29T12:00:00.000Z  ops@acme.example  a@acme.example    Hi?[2J\n", out)
	code, out, errOut = aicoded("mail", "list", "demo", "--limit", "1", "--json")
	require.Equal(t, 0, code, errOut)
	var list []devapi.MailSummary
	require.NoError(t, json.Unmarshal([]byte(out), &list))
	assert.Equal(t, []devapi.MailSummary{inbox}, list)

	code, out, errOut = aicoded("mail", "get", "demo", "sent-1")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "From: ops@acme.example\nTo: a@acme.example\nSubject: Hi?[2J\nTime: 2026-09-29T12:00:00.000Z\nFolder: sent\n"+
		"Attachment: a.csv (text/csv, 12 bytes)\n\nHello?\nworld\n", out)

	code, out, errOut = aicoded("mail", "receive", "demo", "--from", "c@acme.example", "--subject", "Order", "--text", "Two rooms")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Delivered inbox-2 to the inbox of demo.\n", out)
	assert.Equal(t, [][]any{{"mail", "demo"}, {"mail", "demo"}, {"mail/get", "demo", "sent-1"},
		{"mail/receive", "demo", devapi.InboundMail{From: "c@acme.example", Subject: "Order", Text: "Two rooms"}}}, f.calls())
}

func TestLogsEnvDev(t *testing.T) {
	root, f, aicoded := fakeDev(t)

	code, out, errOut := aicoded("logs", "--env", "dev", "--level", "warn", "--contains", "Fail", "--trace", traceID, "--limit", "5", root)
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "2026-09-29T12:00:00.000Z INFO  started\n2026-09-29T12:00:01.000Z ERROR failed?[2J  trace "+traceID+"\n", out,
		"the platform's lines, cleaned for a terminal")
	assert.Equal(t, [][]any{{"logs", devapi.LogQuery{App: "demo", Level: "WARN", TraceID: traceID, Contains: "Fail", Limit: 5}}}, f.calls())

	code, out, errOut = aicoded("logs", "--env", "dev", "--app", "other", "--json")
	require.Equal(t, 0, code, errOut)
	var lines []struct{ Body, Env string }
	require.NoError(t, json.Unmarshal([]byte(out), &lines))
	assert.Equal(t, []struct{ Body, Env string }{{"failed?[2J", "dev"}, {"started", "dev"}}, lines, "newest first")
}

func TestTracesEnvDev(t *testing.T) {
	root, f, aicoded := fakeDev(t)
	noApp := filepath.Join(root, "pages")
	require.NoError(t, os.Mkdir(noApp, 0o700))

	code, out, errOut := aicoded("traces", "--env", "dev", "--trace", traceID, noApp)
	require.Equal(t, 0, code, errOut)
	every := "demo 2026-09-29T12:00:00.000Z GET /  3ms  failed: E-SQL-001\ndemo 2026-09-29T12:00:00.001Z   sql.query?[2J  1.5ms\n" +
		"billing 2026-09-29T12:00:00.002Z     rpc  0s\n"
	assert.Equal(t, every, out, "the spans of every app, each after its app, in a folder with no app")
	code, out, errOut = aicoded("traces", "--env", "dev", "--trace", traceID)
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, every, out, "the spans of every app in an app's folder too")
	code, out, errOut = aicoded("traces", "--env", "dev", "--trace", traceID, "--json")
	require.Equal(t, 0, code, errOut)
	var got []struct{ App, Name string }
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	assert.Equal(t, []struct{ App, Name string }{{"billing", "rpc"}, {"demo", "sql.query?[2J"}, {"demo", "GET /"}}, got)
	code, out, errOut = aicoded("traces", "--env", "dev", "--trace", traceID, "--app", "demo")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "2026-09-29T12:00:00.000Z GET /  3ms  failed: E-SQL-001\n2026-09-29T12:00:00.001Z   sql.query?[2J  1.5ms\n", out,
		"the spans of the app only")
	assert.Equal(t, slices.Repeat([][]any{{"trace", traceID}}, 4), f.calls())

	code, out, errOut = aicoded("traces", "--env", "dev", "--limit", "1")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "2026-09-29T12:00:00.001Z sql.query?[2J  1.5ms  trace "+traceID+"\n", out)
	assert.Equal(t, devapi.TraceQuery{App: "demo", Limit: 200}, f.calls()[4][1])
}

func TestLocalCommandsWithoutDev(t *testing.T) {
	testhome.Set(t)
	t.Chdir(demoDir(t))
	for _, args := range [][]string{
		{"what-broke"},
		{"mail", "list", "demo"},
		{"mail", "get", "demo", "sent-1"},
		{"mail", "receive", "demo", "--from", "c@acme.example", "--subject", "S", "--text", "T"},
		{"logs", "--env", "dev"},
		{"traces", "--env", "dev"},
		{"traces", "--env", "dev", "--trace", traceID},
	} {
		var out, errOut bytes.Buffer
		assert.Equal(t, 1, run(args, &out, &errOut), args)
		assert.Contains(t, errOut.String(), "E-DEV-022: aicoded dev does not run for this folder\n  fix: run aicoded dev --detach in the app's folder\n", args)
		assert.Empty(t, out.String(), args)
	}
}

func TestEnvFlag(t *testing.T) {
	testhome.Set(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"logs", "--env", "staging", "--app", "demo"}, "--env is dev, preview or production"},
		{[]string{"traces", "--env", "staging", "--app", "demo"}, "--env is dev, preview or production"},
		{[]string{"logs", "--app", "demo"}, "give --env dev, preview or production"},
		{[]string{"logs", "--env", "dev", "--since", "1h"}, "--since, --until and --org read the platform"},
		{[]string{"traces", "--env", "dev", "--org", "acme"}, "--since, --until and --org read the platform"},
		{[]string{"logs", "--env", "production", "--app", "demo", "--contains", "x"}, "--contains reads aicoded dev only"},
		{[]string{"mail", "send", "demo"}, "mail list, get or receive"},
		{[]string{"mail", "receive", "demo", "--subject", "S"}, "--from must give the sender's address"},
	} {
		var out, errOut bytes.Buffer
		assert.Equal(t, 2, run(tc.args, &out, &errOut), tc.args)
		assert.Contains(t, errOut.String(), tc.want, tc.args)
	}
}
