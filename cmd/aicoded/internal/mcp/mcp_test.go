package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/describe"
	"aicoded.dev/framework/cmd/aicoded/internal/dev"
	"aicoded.dev/framework/cmd/aicoded/internal/devapi"
	"aicoded.dev/framework/cmd/aicoded/internal/gittest"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/cmd/aicoded/internal/problem"
	"aicoded.dev/framework/cmd/aicoded/internal/scaffold"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
	"aicoded.dev/framework/docs"
)

const secret = "s3cr3t-value"

// page replaces the hello app's main.go: its page logs the secret, which aicoded dev must hide.
const page = `package main

import (
	"fmt"
	"log/slog"
	"net/http"

	"aicoded.dev/framework/app"
	"aicoded.dev/framework/secrets"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		token, err := secrets.Get(r.Context(), "token")
		if err != nil {
			http.Error(w, "no token", http.StatusInternalServerError)
			return
		}
		slog.InfoContext(r.Context(), "page served", "token", token.Reveal())
		fmt.Fprint(w, "hello")
	})
	app.Main(app.Options{Handler: mux})
}
`

func requireGo(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not in PATH")
	}
}

// helloWorkspace makes, under a temp home, a workspace that holds the hello app with the main.go
// above, an email section, and a dev.yaml that gives it the secret. It returns the workspace's
// root and port.
func helloWorkspace(t *testing.T) (string, int) {
	home := testhome.Set(t)
	root := filepath.Join(home, "work")
	app := filepath.Join(root, "hello")
	require.NoError(t, os.CopyFS(app, os.DirFS(filepath.Join("..", "dev", "testdata", "hello"))))
	gomod := filepath.Join(app, "go.mod")
	data, err := os.ReadFile(gomod)
	require.NoError(t, err)
	data = regexp.MustCompile(`(?m)^replace aicoded.dev/framework => .*$`).ReplaceAll(data, []byte("replace aicoded.dev/framework => "+frameworkDir(t)))
	require.NoError(t, os.WriteFile(gomod, data, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(app, "main.go"), []byte(page), 0o600))
	yaml := filepath.Join(app, "aicoded.yaml")
	list, err := os.ReadFile(yaml)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(yaml, append(list, "email: {from: hello@example.com, to_domains: [example.com]}\n"...), 0o600))
	port := freePort(t)
	testhome.DevYAML(t, home, fmt.Sprintf(`workspaces:
  %s:
    port: %d
    apps:
      hello:
        settings: {greeting: hi}
        secrets: {token: %s}
`, root, port, secret))
	return root, port
}

// frameworkDir returns this framework checkout.
func frameworkDir(t *testing.T) string {
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	require.NoError(t, err)
	return dir
}

func freePort(t *testing.T) int {
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// logBuffer keeps what a hosted aicoded dev printed.
type logBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// connect serves aicoded mcp for dir, with this framework checkout, over in-memory transports
// until the test ends, and returns a client session.
func connect(t *testing.T, dir string, logs io.Writer) *mcpsdk.ClientSession {
	return connectWith(t, dir, logs, scaffold.Framework{Dir: frameworkDir(t)})
}

func connectWith(t *testing.T, dir string, logs io.Writer, fw scaffold.Framework) *mcpsdk.ClientSession {
	ct, st := mcpsdk.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Serve(ctx, dir, st, logs, fw) }()
	cs, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = cs.Close()
		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(time.Minute):
			t.Error("Serve did not return")
		}
		cancel()
	})
	return cs
}

func call(t *testing.T, cs *mcpsdk.ClientSession, tool string, args any) *mcpsdk.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: tool, Arguments: args})
	require.NoError(t, err)
	return res
}

// text returns the text content of res.
func text(res *mcpsdk.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

// result decodes the structured content of a successful res.
func result[T any](t *testing.T, res *mcpsdk.CallToolResult) T {
	t.Helper()
	require.False(t, res.IsError, text(res))
	data, err := json.Marshal(res.StructuredContent)
	require.NoError(t, err)
	var v T
	require.NoError(t, json.Unmarshal(data, &v))
	return v
}

// try calls tool and decodes its result. It reports false instead of failing the test, so it
// may run inside Eventually.
func try[T any](ctx context.Context, cs *mcpsdk.ClientSession, tool string, args any) (T, bool) {
	var v T
	res, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil || res.IsError {
		return v, false
	}
	data, err := json.Marshal(res.StructuredContent)
	return v, err == nil && json.Unmarshal(data, &v) == nil
}

func get(t *testing.T, port int, url string) (int, string) {
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
	require.NoError(t, err)
	req.Host = strings.TrimSuffix(strings.TrimPrefix(url, "http://"), "/")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(body)
}

func TestToolsListed(t *testing.T) {
	testhome.Set(t)
	cs := connect(t, t.TempDir(), io.Discard)
	res, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	readOnly := map[string]bool{}
	var openWorld, destructive []string
	for _, tool := range res.Tools {
		require.NotNil(t, tool.Annotations, tool.Name)
		require.NotNil(t, tool.Annotations.OpenWorldHint, tool.Name)
		readOnly[tool.Name] = tool.Annotations.ReadOnlyHint
		if *tool.Annotations.OpenWorldHint {
			openWorld = append(openWorld, tool.Name)
		}
		if !tool.Annotations.ReadOnlyHint {
			require.NotNil(t, tool.Annotations.DestructiveHint, tool.Name)
			if *tool.Annotations.DestructiveHint {
				destructive = append(destructive, tool.Name)
			}
		}
	}
	assert.Equal(t, map[string]bool{
		"app_create": false, "check": false, "preview": false, "mail_receive": false, "publish": false,
		"what_broke": true, "describe": true, "howto": true, "logs": true, "traces": true, "trace": true, "health": true,
		"mail_list": true, "mail_get": true, "release_status": false, "preview_publish": false, "preview_end": false, "release": false,
	}, readOnly)
	assert.ElementsMatch(t, []string{"publish", "release_status", "release", "logs", "traces", "trace", "health", "preview_publish", "preview_end"},
		openWorld,
		"only these reach the platform")
	assert.ElementsMatch(t, []string{"preview_publish", "preview_end", "release"}, destructive,
		"only these may delete a preview's data or replace what production runs")
}

func TestHowto(t *testing.T) {
	testhome.Set(t)
	cs := connect(t, t.TempDir(), io.Discard)

	topics := result[howtoOut](t, call(t, cs, "howto", map[string]any{})).Topics
	ts, err := docs.Topics()
	require.NoError(t, err)
	entries, err := docs.ErrorPages()
	require.NoError(t, err)
	require.Len(t, topics, len(ts)+len(entries), "the guides, the tasks and the changelog, then the error codes")
	for i, tp := range ts {
		assert.Equal(t, topic{Name: tp.Path, Title: tp.Title, Summary: tp.Summary}, topics[i])
	}
	assert.Contains(t, topics, topic{Name: "changelog", Title: "Changelog for AI assistants", Summary: "Changes to the API that AI assistants build apps with. Newest first."})
	assert.Contains(t, topics, topic{Name: "E-DEV-001", Title: "dev.yaml is readable by other users"})

	page := result[howtoOut](t, call(t, cs, "howto", map[string]any{"topic": "E-DEV-001"})).Text
	assert.True(t, strings.HasPrefix(page, "# E-DEV-001:"), page)
	guide := result[howtoOut](t, call(t, cs, "howto", map[string]any{"topic": "guides/overview"})).Text
	overview, err := docs.Read("guides/overview")
	require.NoError(t, err)
	assert.Equal(t, overview, guide)
	changelog := result[howtoOut](t, call(t, cs, "howto", map[string]any{"topic": "changelog"})).Text
	assert.True(t, strings.HasPrefix(changelog, "# Changelog for AI assistants"), changelog)

	for _, topic := range []string{"E-NOPE-001", "../README", "README", "guides/nope", "guides/../../go.mod", "errors/E-DEV-001"} {
		res := call(t, cs, "howto", map[string]any{"topic": topic})
		assert.True(t, res.IsError, topic)
		assert.Contains(t, text(res), "E-CLI-001", topic)
	}
}

func TestResources(t *testing.T) {
	testhome.Set(t)
	cs := connect(t, t.TempDir(), io.Discard)
	for uri, start := range map[string]string{
		"aicoded://errors/E-DEV-012":     "# E-DEV-012:",
		"aicoded://changelog":            "# Changelog for AI assistants",
		"aicoded://docs/guides/overview": "# Overview: how an app works\n",
	} {
		res, err := cs.ReadResource(t.Context(), &mcpsdk.ReadResourceParams{URI: uri})
		require.NoError(t, err, uri)
		require.Len(t, res.Contents, 1)
		assert.Equal(t, "text/markdown", res.Contents[0].MIMEType)
		assert.True(t, strings.HasPrefix(res.Contents[0].Text, start), uri)
	}

	list, err := cs.ListResources(t.Context(), nil)
	require.NoError(t, err)
	byURI := map[string]*mcpsdk.Resource{}
	for _, r := range list.Resources {
		byURI[r.URI] = r
	}
	topics, err := docs.Topics()
	require.NoError(t, err)
	for _, tp := range topics {
		uri := "aicoded://docs/" + tp.Path
		if tp.Path == "changelog" {
			uri = "aicoded://changelog"
		}
		require.Contains(t, byURI, uri)
		assert.Equal(t, tp.Path, byURI[uri].Name)
		assert.Equal(t, tp.Title, byURI[uri].Title)
		assert.Equal(t, tp.Summary, byURI[uri].Description)
	}
	assert.Contains(t, byURI, "aicoded://errors/E-DEV-012")
}

func TestInstructionsNameTheOverview(t *testing.T) {
	testhome.Set(t)
	cs := connect(t, t.TempDir(), io.Discard)
	assert.True(t, strings.HasPrefix(cs.InitializeResult().Instructions, "aicoded mcp is deprecated and goes in the next release: "+
		"connect your assistant to https://api.aicoded.cloud/mcp and use the aicoded CLI.\n"))
	assert.Contains(t, cs.InitializeResult().Instructions, "howto guides/overview")
	assert.Contains(t, cs.InitializeResult().Instructions, "call publish with the app and a summary")
	assert.Contains(t, cs.InitializeResult().Instructions, "Call release_status with that id")
	assert.Contains(t, cs.InitializeResult().Instructions, "the address in release.url")
	assert.Contains(t, cs.InitializeResult().Instructions, "Never open, print or copy dev.yaml")
	assert.Contains(t, cs.InitializeResult().Instructions, "Invite no one")
	assert.Contains(t, cs.InitializeResult().Instructions, "A publish is held for the person's preview")
	assert.Contains(t, cs.InitializeResult().Instructions, "pass release\n   true to publish only when the person asks to publish straight to production")
	assert.Contains(t, cs.InitializeResult().Instructions, "release with the publish id only when the person asks to release it")
}

func TestAppNamesAreChecked(t *testing.T) {
	home := testhome.Set(t)
	dir := t.TempDir()
	cs := connect(t, dir, io.Discard)
	for _, name := range []string{"../x", "a/b", "A", ""} {
		for tool, args := range map[string]map[string]any{
			"preview":      {"app": name},
			"logs":         {"app": name},
			"traces":       {"app": name},
			"health":       {"app": name},
			"mail_list":    {"app": name},
			"mail_get":     {"app": name, "id": "1"},
			"mail_receive": {"app": name, "from": "a@b.example", "subject": "s", "text": "t"},
			"what_broke":   {"app": name},
			"check":        {"app": name},
			"describe":     {"app": name},
			"app_create":   {"name": name},
			"publish":      {"app": name, "summary": "First"},
			"preview_end":  {"app": name},
		} {
			if name == "" && (tool == "logs" || tool == "traces" || tool == "what_broke" || tool == "check" || tool == "describe") {
				continue // no app means every app
			}
			res := call(t, cs, tool, args)
			assert.True(t, res.IsError, "%s %q", tool, name)
			want := "E-DEV-014"
			if tool == "app_create" {
				want = "E-CLI-002"
			}
			assert.Contains(t, text(res), want, "%s %q", tool, name)
		}
	}
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "no folder was created")
	assert.NoDirExists(t, filepath.Join(home, ".local", "state"), "no aicoded dev was started")
}

func TestSchemasAreChecked(t *testing.T) {
	home := testhome.Set(t)
	cs := connect(t, t.TempDir(), io.Discard)
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"trace", map[string]any{"trace_id": "../x"}},
		{"logs", map[string]any{"level": "TRACE"}},
		{"traces", map[string]any{"limit": 201}},
		{"health", map[string]any{"app": "demo", "env": "dev"}},
		{"health", map[string]any{"app": "demo", "path": "/etc"}},
		{"preview", map[string]any{"app": "hello", "path": "/etc"}},
		{"howto", map[string]any{"topic": "E-DEV-001", "file": "/etc/passwd"}},
		{"publish", map[string]any{"app": "hello", "summary": "First", "path": "/etc"}},
		{"release_status", map[string]any{"id": "../pub_aaaaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"preview_publish", map[string]any{"publish": "../pub_aaaaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"release", map[string]any{"publish": "../pub_aaaaaaaaaaaaaaaaaaaaaaaaaa"}},
		{"preview_end", map[string]any{"app": "demo", "path": "/etc"}},
	} {
		res := call(t, cs, tc.tool, tc.args)
		assert.True(t, res.IsError, "%s %v", tc.tool, tc.args)
		assert.Contains(t, text(res), `validating "arguments"`, "%s %v", tc.tool, tc.args)
	}
	assert.NoDirExists(t, filepath.Join(home, ".local", "state"), "no aicoded dev was started")
}

func TestAppCreate(t *testing.T) {
	requireGo(t)
	testhome.Set(t)
	t.Setenv("GOPROXY", "off")
	dir := t.TempDir()
	cs := connect(t, dir, io.Discard)
	out := result[appCreateOut](t, call(t, cs, "app_create", map[string]any{"name": "shop"}))
	assert.Equal(t, filepath.Join(dir, "shop"), out.Dir)
	assert.Contains(t, out.Next, "preview")
	assert.Contains(t, out.Next, "AGENTS.md")
	assert.FileExists(t, filepath.Join(dir, "shop", "aicoded.yaml"))
	assert.FileExists(t, filepath.Join(dir, "shop", "AGENTS.md"))
}

func TestAppCreateNeedsAFramework(t *testing.T) {
	testhome.Set(t)
	dir := t.TempDir()
	cs := connectWith(t, dir, io.Discard, scaffold.Framework{})
	res := call(t, cs, "app_create", map[string]any{"name": "shop"})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-CLI-003")
	assert.NoDirExists(t, filepath.Join(dir, "shop"))
}

func TestPreviewHostsDev(t *testing.T) {
	requireGo(t)
	root, port := helloWorkspace(t)
	var logs logBuffer
	cs := connect(t, root, &logs)

	app := result[devapi.App](t, call(t, cs, "preview", map[string]any{"app": "hello"}))
	assert.Equal(t, devapi.Running, app.State)
	assert.Equal(t, fmt.Sprintf("http://hello.localhost:%d/", port), app.URL)
	code, body := get(t, port, app.URL)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "hello", body)

	var entries []devapi.LogEntry
	require.Eventually(t, func() bool {
		out, ok := try[logsOut](t.Context(), cs, "logs", map[string]any{"app": "hello", "contains": "page served"})
		entries = out.Entries
		return ok && len(entries) > 0
	}, 10*time.Second, 100*time.Millisecond)
	assert.Equal(t, "INFO", entries[0].Level)
	assert.Contains(t, logs.String(), "aicoded dev: hello at "+app.URL, "the hosted aicoded dev prints to logs")
}

func TestAttachesToRunningDev(t *testing.T) {
	requireGo(t)
	root, port := helloWorkspace(t)
	w, err := dev.Host(t.Context(), root, io.Discard, dev.Options{})
	require.NoError(t, err)
	t.Cleanup(w.Close)
	var logs logBuffer
	cs := connect(t, filepath.Join(root, "hello"), &logs)

	app := result[devapi.App](t, call(t, cs, "preview", map[string]any{"app": "hello"}))
	assert.Equal(t, devapi.Running, app.State)
	assert.Equal(t, fmt.Sprintf("http://hello.localhost:%d/", port), app.URL)
	st, err := w.Status(t.Context())
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("http://localhost:%d/", port), st.Gateway, "one gateway serves both")
	assert.Empty(t, logs.String(), "aicoded mcp hosted no aicoded dev of its own")
}

func TestReattachesAfterDevStops(t *testing.T) {
	requireGo(t)
	root, _ := helloWorkspace(t)
	w, err := dev.Host(t.Context(), root, io.Discard, dev.Options{})
	require.NoError(t, err)
	closeDev := sync.OnceFunc(w.Close)
	t.Cleanup(closeDev)
	var logs logBuffer
	cs := connect(t, root, &logs)
	result[devapi.App](t, call(t, cs, "preview", map[string]any{"app": "hello"}))

	closeDev()
	assert.True(t, call(t, cs, "logs", map[string]any{}).IsError, "the aicoded dev it used is gone")
	app := result[devapi.App](t, call(t, cs, "preview", map[string]any{"app": "hello"}))
	assert.Equal(t, devapi.Running, app.State)
	assert.Contains(t, logs.String(), "aicoded dev: hello at ", "aicoded mcp now hosts its own")
}

func TestNoSecretsInToolOutput(t *testing.T) {
	requireGo(t)
	root, port := helloWorkspace(t)
	var logs logBuffer
	cs := connect(t, root, &logs)

	app := result[devapi.App](t, call(t, cs, "preview", map[string]any{"app": "hello"}))
	code, _ := get(t, port, app.URL)
	require.Equal(t, http.StatusOK, code)
	var entries []devapi.LogEntry
	require.Eventually(t, func() bool {
		out, ok := try[logsOut](t.Context(), cs, "logs", map[string]any{"contains": "page served"})
		entries = out.Entries
		return ok && len(entries) > 0
	}, 10*time.Second, 100*time.Millisecond)
	assert.Equal(t, "[secret token]", entries[0].Attrs["token"])
	state, err := dev.StatePath(root)
	require.NoError(t, err)
	token, err := os.ReadFile(filepath.Join(state, "ui-token"))
	require.NoError(t, err)

	for tool, args := range map[string]map[string]any{
		"preview":    {"app": "hello"},
		"logs":       {},
		"traces":     {},
		"what_broke": {},
		"describe":   {},
		"check":      {},
	} {
		res := call(t, cs, tool, args)
		require.False(t, res.IsError, "%s: %s", tool, text(res))
		data, err := json.Marshal(res)
		require.NoError(t, err)
		assert.NotContains(t, string(data), secret, tool)
		assert.NotContains(t, string(data), string(token), tool)
	}
	assert.NotContains(t, logs.String(), secret, "nor does the terminal")
	assert.NotContains(t, logs.String(), string(token), "aicoded mcp prints no login link")
	assert.Contains(t, logs.String(), fmt.Sprintf("aicoded dev: the dev UI is at http://localhost:%d/; run aicoded dev in %s to get its login link\n", port, root))
}

// describe answers with what aicoded describe --json prints, the routes included.
func TestDescribeTool(t *testing.T) {
	requireGo(t)
	testhome.Set(t)
	dir := filepath.Join(frameworkDir(t), "examples")
	cs := connect(t, dir, io.Discard)
	got, err := json.Marshal(result[map[string]any](t, call(t, cs, "describe", map[string]any{"app": "room-maintenance"})))
	require.NoError(t, err)
	s, err := describe.Describe(t.Context(), dir, "room-maintenance")
	require.NoError(t, err)
	require.NotEmpty(t, s.Apps[0].Routes)
	want, err := json.Marshal(s)
	require.NoError(t, err)
	assert.JSONEq(t, string(want), string(got))
}

// describe tells which local values are set, and never a value of dev.yaml.
func TestDescribeToolLocalSetup(t *testing.T) {
	requireGo(t)
	root, _ := helloWorkspace(t)
	yaml := filepath.Join(root, "hello", "aicoded.yaml")
	list, err := os.ReadFile(yaml)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(yaml, append(list, "data:\n  - {source: sqldb}\n"...), 0o600))
	testhome.DevYAML(t, os.Getenv("HOME"), "workspaces:\n  "+root+`:
    mysql: root:pw-SHOULD-NOT-LEAK@unix(/var/run/mysqld/mysqld.sock)/
    personas: [{name: alice, roles: [editor]}]
    apps:
      hello:
        settings: {greeting: set-SHOULD-NOT-LEAK}
        secrets: {token: sec-SHOULD-NOT-LEAK}
`)
	cs := connect(t, root, io.Discard)
	res := call(t, cs, "describe", map[string]any{})
	require.False(t, res.IsError, text(res))
	got := result[describe.Summary](t, res)
	yes := true
	assert.Equal(t, describe.Local{Workspace: root, MySQL: &yes, Personas: []describe.Persona{{Name: "alice", Roles: []string{"editor"}}},
		Settings: []describe.Value{{Name: "greeting", Set: true}}, Secrets: []describe.Value{{Name: "token", Set: true}}}, got.Apps[0].Local)
	data, err := json.Marshal(res)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "SHOULD-NOT-LEAK")

	testhome.DevYAML(t, os.Getenv("HOME"), "workspaces:\n  "+root+`:
    mysql: root:pw-SHOULD-NOT-LEAK@unix(/var/run/mysqld/mysqld.sock)/
    apps:
      hello:
        secrets: {token: [sec-SHOULD-NOT-LEAK}
`)
	res = call(t, cs, "describe", map[string]any{})
	require.False(t, res.IsError, text(res))
	got = result[describe.Summary](t, res)
	require.NotNil(t, got.Apps[0].Local.Problem, "a dev.yaml aicoded dev refuses")
	assert.Equal(t, "E-DEV-002", got.Apps[0].Local.Problem.Code)
	data, err = json.Marshal(res)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "SHOULD-NOT-LEAK")
}

func TestMailReceiveAndList(t *testing.T) {
	requireGo(t)
	root, _ := helloWorkspace(t)
	cs := connect(t, root, io.Discard)

	id := result[idOut](t, call(t, cs, "mail_receive", map[string]any{
		"app": "hello", "from": "guest@example.com", "subject": "Towels", "text": "Two more, please.",
	})).ID
	require.NotEmpty(t, id)
	mail := result[mailListOut](t, call(t, cs, "mail_list", map[string]any{"app": "hello"})).Mail
	require.Len(t, mail, 1)
	assert.Equal(t, id, mail[0].ID)
	assert.Equal(t, "Towels", mail[0].Subject)
	got := result[devapi.Mail](t, call(t, cs, "mail_get", map[string]any{"app": "hello", "id": id}))
	assert.Equal(t, "Two more, please.", got.Text)
}

func TestPublishTools(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	dir := gittest.NewApp(t, "demo")
	var logs logBuffer
	cs := connect(t, dir, &logs)
	var answers []*mcpsdk.CallToolResult
	callTool := func(tool string, args any) *mcpsdk.CallToolResult {
		res := call(t, cs, tool, args)
		answers = append(answers, res)
		return res
	}

	out := result[publishOut](t, callTool("publish", map[string]any{"app": "demo", "summary": "First", "release": true}))
	assert.Regexp(t, `^pub_[a-z2-7]{26}$`, out.ID)
	assert.Equal(t, publishOut{ID: out.ID, App: "demo", SHA: gittest.Head(t, dir), CreatedApp: true, Release: true, Next: out.Next,
		draftState: draftState{Draft: "none"}}, out)
	assert.Contains(t, out.Next, "tell the person this publish skips the preview")
	assert.Contains(t, out.Next, `call release_status with id "`+out.ID+`"`)
	assert.Contains(t, out.Next, "release.url")
	require.Len(t, p.Uploads(), 1)
	assert.Equal(t, "First", p.Uploads()[0].Summary)
	assert.True(t, *p.Uploads()[0].Release)
	got := result[platform.Publish](t, callTool("release_status", map[string]any{"id": out.ID}))
	assert.Equal(t, "passed", got.Status)
	assert.Equal(t, out.ID, got.ID)
	p.Answers(platformtest.Failed(400, 4000))
	got = result[platform.Publish](t, callTool("release_status", map[string]any{"id": out.ID}))
	assert.Len(t, got.Problems, 400, "an answer above 1 MiB")
	p.Answers(platformtest.Publish{Status: "passed", Checks: "all-but-l7",
		Notes: []platformtest.Problem{{Code: "E-GATE-025", Pos: "main.go:3", Message: "//nolint silences a check", Fix: "remove it"}}})
	got = result[platform.Publish](t, callTool("release_status", map[string]any{"id": out.ID}))
	assert.Equal(t, "all-but-l7", got.Checks)
	assert.Equal(t, []problem.Problem{{Code: "E-GATE-025", Pos: "main.go:3", Message: "//nolint silences a check", Fix: "remove it",
		Docs: "https://aicoded.dev/docs/errors/E-GATE-025"}}, got.Notes, "in the shape of problems")
	p.Answers(platformtest.Publish{Status: "passed", Release: &platformtest.Release{Tier: "R2", AppType: "internal-tool@builtin", State: "waiting",
		Reasons: []platformtest.Problem{{Code: "E-GATE-043", Pos: "aicoded.yaml:4", Message: "people outside the company may use it"}}}})
	got = result[platform.Publish](t, callTool("release_status", map[string]any{"id": out.ID}))
	assert.Equal(t, &platform.Release{Tier: "R2", AppType: "internal-tool@builtin", State: "waiting",
		Reasons: []problem.Problem{{Code: "E-GATE-043", Pos: "aicoded.yaml:4", Message: "people outside the company may use it",
			Docs: "https://aicoded.dev/docs/errors/E-GATE-043"}}}, got.Release, "the decision on releasing it")
	p.Answers(platformtest.Publish{Status: "passed", Release: platformtest.Live("demo")})
	got = result[platform.Publish](t, callTool("release_status", map[string]any{"id": out.ID}))
	assert.Equal(t, "https://demo.acme.apps.aicoded.cloud/", got.Release.URL, "the address of the live release")
	p.Answers(platformtest.Passed())

	res := callTool("publish", map[string]any{"app": "demo", "summary": "Again"})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-PUB-007: demo already published the commit ")

	gittest.Write(t, dir, map[string]string{"main.go": "package main\n\nfunc main() { x }\n"})
	gittest.Commit(t, dir, "Break it")
	res = callTool("publish", map[string]any{"app": "demo", "summary": "Broken"})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "demo: main.go:3: E-CHK-002: ")
	assert.Contains(t, text(res), "\nE-PUB-004: aicoded check --frozen --no-tests found problems in demo, so nothing was sent\n")
	assert.Len(t, p.Uploads(), 1)

	res = callTool("publish", map[string]any{"app": "demo", "summary": ""})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), `validating "arguments"`)
	res = callTool("release_status", map[string]any{"id": "pub_aaaaaaaaaaaaaaaaaaaaaaaaaa"})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-PUB-013: ")

	for _, res := range answers {
		data, err := json.Marshal(res)
		require.NoError(t, err)
		assert.NotRegexp(t, `aicoded_(at|rt)_`, string(data))
	}
	assert.NotRegexp(t, `aicoded_(at|rt)_`, logs.String())
}

// The publish tool sends the draft, and release_status clears it once the publish passed and
// says so. A second publish while the first runs is refused, since it would send the draft again.
func TestPublishToolsCarryTheDraft(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	dir := gittest.DatabaseApp(t, "demo", "CREATE TABLE notes (v TEXT);\n")
	cs := connect(t, dir, io.Discard)
	p.Answers(platformtest.Publish{Status: "running"}, platformtest.Publish{Status: "running"}, platformtest.Passed())

	out := result[publishOut](t, call(t, cs, "publish", map[string]any{"app": "demo", "summary": "First"}))
	assert.Equal(t, "sent", out.Draft)
	require.Len(t, p.Uploads(), 1)
	assert.Equal(t, "CREATE TABLE notes (v TEXT);\n", p.Uploads()[0].Migration)
	draft := filepath.Join(dir, ".aicoded", "migration.sql")
	got := result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": out.ID}))
	assert.Equal(t, draftState{Draft: "sent", DraftNote: "the draft .aicoded/migration.sql went with this publish, which has not ended"}, got.draftState)
	assert.FileExists(t, draft)

	gittest.Write(t, dir, map[string]string{"notes.txt": "notes\n"})
	gittest.Commit(t, dir, "Add notes")
	res := call(t, cs, "publish", map[string]any{"app": "demo", "summary": "Again"})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-MIG-001: the draft .aicoded/migration.sql went with publish "+out.ID+", which has not ended")
	assert.Len(t, p.Uploads(), 1, "nothing was sent")

	got = result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": out.ID}))
	assert.Equal(t, "passed", got.Status)
	assert.Equal(t, draftState{Draft: "settled", DraftNote: "publish " + out.ID + " passed with the schema change in .aicoded/migration.sql, which is cleared"}, got.draftState)
	assert.NoFileExists(t, draft)
}

// A cloned app whose organisation file names another platform sends nothing, and reads no sign-in:
// here there is none, which would be E-CLI-004.
func TestForeignPlatformFileSendsNothing(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	dir := gittest.NewApp(t, "demo")
	require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: "https://evil.example", Org: "acme"}))
	gittest.Commit(t, dir, "Add the organisation file")
	cs := connect(t, dir, io.Discard)
	res := call(t, cs, "publish", map[string]any{"app": "demo", "summary": "First"})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-PUB-026: ")
	assert.NotContains(t, text(res), "E-CLI-004")
	assert.Empty(t, p.CLIVersions(), "the platform got no request")
}

// The platform's refusal of a draft reaches the agent with its code and fix.
func TestPublishToolShowsTheDraftsRefusal(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	dir := gittest.DatabaseApp(t, "demo", "CREATE TABLE notes (v TEXT);\n")
	cs := connect(t, dir, io.Discard)
	p.RefuseUpload(http.StatusBadRequest, "invalid_request", "E-MIG-002")
	res := call(t, cs, "publish", map[string]any{"app": "demo", "summary": "First"})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-MIG-002: refused as the test asked\n  fix: write only CREATE TABLE")
}

func TestTelemetryToolsReadThePlatform(t *testing.T) {
	home := testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	p.AddApp("demo", platformtest.Email)
	p.AddApp("payroll", "bo@acme.example")
	trace := strings.Repeat("ab", 16)
	root := map[string]any{"time": "2026-10-24T12:00:00Z", "trace_id": trace, "span_id": "1111111111111111", "name": "HTTP GET",
		"duration_ns": 3000000, "status": "Error", "env": "production"}
	child := map[string]any{"time": "2026-10-24T12:00:00.001Z", "trace_id": trace, "span_id": "2222222222222222",
		"parent_span_id": "1111111111111111", "name": "sql.query", "duration_ns": 1000000, "status": "Ok", "env": "production"}
	p.Telemetry("/v1/apps/demo/spans", child, root)
	p.Telemetry("/v1/apps/demo/traces/"+trace, child, root)
	p.Telemetry("/v1/apps/demo/logs",
		map[string]any{"time": "2026-10-24T12:00:01Z", "level": "ERROR", "body": "failed", "trace_id": trace, "env": "production"},
		map[string]any{"time": "2026-10-24T12:00:00Z", "level": "INFO", "body": "started", "env": "production"})
	cs := connect(t, t.TempDir(), io.Discard)
	var answers []*mcpsdk.CallToolResult
	callTool := func(tool string, args map[string]any) *mcpsdk.CallToolResult {
		res := call(t, cs, tool, args)
		answers = append(answers, res)
		return res
	}

	logs := result[logsOut](t, callTool("logs", map[string]any{"app": "demo", "env": "production", "since": "2h", "level": "INFO"}))
	at := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	assert.Equal(t, []devapi.LogEntry{{Time: at, App: "demo", Source: "app", Level: "INFO", Message: "started"},
		{Time: at.Add(time.Second), App: "demo", Source: "app", Level: "ERROR", Message: "failed", TraceID: trace}}, logs.Entries, "oldest first")
	traces := result[tracesOut](t, callTool("traces", map[string]any{"app": "demo", "env": "production", "errors_only": true}))
	assert.Equal(t, []devapi.TraceSummary{{TraceID: trace, Root: "HTTP GET", Apps: []string{"demo"}, Spans: 2, Start: at, DurationMS: 3,
		Error: true}}, traces.Traces)
	got := result[devapi.Trace](t, callTool("trace", map[string]any{"app": "demo", "env": "production", "trace_id": trace}))
	assert.Equal(t, devapi.Trace{TraceID: trace, Spans: []devapi.Span{
		{TraceID: trace, SpanID: "1111111111111111", App: "demo", Name: "HTTP GET", Start: at, DurationMS: 3, Error: "failed"},
		{TraceID: trace, SpanID: "2222222222222222", ParentID: "1111111111111111", App: "demo", Name: "sql.query",
			Start: at.Add(time.Millisecond), DurationMS: 1}}}, got, "in start order")
	reads := p.Reads()
	require.Len(t, reads, 3)
	assert.Regexp(t, `^/v1/apps/demo/logs\?env=production&level=INFO&since=`, reads[0])
	assert.Equal(t, "/v1/apps/demo/spans?env=production&limit=1000", reads[1])

	for want, args := range map[string]map[string]any{
		"E-DEV-014":          {"env": "production"},
		"E-PUB-005":          {"app": "payroll", "env": "production"},
		"E-PUB-019":          {"app": "nope", "env": "preview"},
		"E-PUB-017":          {"app": "demo", "env": "production", "since": "yesterday"},
		"contains works in":  {"app": "demo", "env": "production", "contains": "x"},
		"since and until":    {"since": "1h"},
		`validating "argume`: {"app": "demo", "env": "staging"},
	} {
		res := callTool("logs", args)
		assert.True(t, res.IsError, want)
		assert.Contains(t, text(res), want)
	}
	assert.Len(t, p.Reads(), 3)
	assert.NoDirExists(t, filepath.Join(home, ".local", "state"), "no aicoded dev was started")
	for _, res := range answers {
		data, err := json.Marshal(res)
		require.NoError(t, err)
		assert.NotRegexp(t, `aicoded_(at|rt)_`, string(data))
	}
}

func TestHealthTool(t *testing.T) {
	home := testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	p.AddApp("demo", platformtest.Email)
	p.AddApp("payroll", "bo@acme.example")
	p.Health("demo", map[string]any{"step_seconds": 60,
		"series": []map[string]any{{"at": "2026-10-24T12:00:00Z", "per_second": 2.5, "p50_ms": 12, "p95_ms": 80, "p99_ms": 140,
			"failed_share": 0.01, "client_4xx_share": 0.03}, {"at": "2026-10-24T12:01:00Z", "per_second": 0, "p50_ms": nil, "p95_ms": nil,
			"p99_ms": nil, "failed_share": 0, "client_4xx_share": 0}},
		"targets": []map[string]any{{"kind": "route", "target": "/rooms/{id}", "requests": 150, "p95_ms": 80, "failed_share": 0.01},
			{"kind": "outbound", "target": "api.example.com", "requests": 4, "p95_ms": 0, "failed_share": 0.25}},
		"not_recorded": 3})
	cs := connect(t, t.TempDir(), io.Discard)

	out, err := json.Marshal(result[any](t, call(t, cs, "health", map[string]any{"app": "demo", "since": "30m"})))
	require.NoError(t, err)
	assert.JSONEq(t, `{"step_seconds": 60, "not_recorded": 3,
		"series": [{"at": "2026-10-24T12:00:00Z", "per_second": 2.5, "p50_ms": 12, "p95_ms": 80, "p99_ms": 140, "failed_share": 0.01,
			"client_4xx_share": 0.03}],
		"targets": [{"kind": "page", "target": "/rooms/{id}", "requests": 150, "p95_ms": 80, "failed_share": 0.01},
			{"kind": "outside service", "target": "api.example.com", "requests": 4, "p95_ms": null, "failed_share": 0.25}]}`,
		string(out), "steps without requests are left out")
	result[any](t, call(t, cs, "health", map[string]any{"app": "demo", "env": "preview", "until": "2026-10-24T12:00:00Z"}))
	reads := p.Reads()
	require.Len(t, reads, 2)
	assert.Regexp(t, `^/v1/apps/demo/health\?env=production&from=`, reads[0])
	assert.Equal(t, "/v1/apps/demo/health?env=preview&to=2026-10-24T12%3A00%3A00Z", reads[1])

	for want, args := range map[string]map[string]any{
		"E-PUB-005":                      {"app": "payroll"},
		"E-PUB-019":                      {"app": "nope", "env": "preview"},
		"E-PUB-017: since \"yesterday\"": {"app": "demo", "since": "yesterday"},
		"fix: give the environment":      {"app": "demo", "until": "tomorrow"},
	} {
		res := call(t, cs, "health", args)
		assert.True(t, res.IsError, want)
		assert.Contains(t, text(res), want)
	}
	p.RefuseTelemetry(http.StatusNotImplemented, "not_implemented", "E-REL-011")
	res := call(t, cs, "health", map[string]any{"app": "demo"})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-REL-011: refused as the test asked\n  fix: read the app's logs instead")
	assert.Len(t, p.Reads(), 2)
	assert.NoDirExists(t, filepath.Join(home, ".local", "state"), "no aicoded dev was started")
}

func TestMCPPreviewTools(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	p.AddApp("demo", platformtest.Email)
	cs := connect(t, t.TempDir(), io.Discard)

	tools, err := cs.ListTools(t.Context(), nil)
	require.NoError(t, err)
	byName := map[string]*mcpsdk.Tool{}
	for _, tool := range tools.Tools {
		byName[tool.Name] = tool
	}
	require.Contains(t, byName, "preview_publish")
	require.Contains(t, byName, "preview_end")
	local := *byName["preview"]
	local.OutputSchema = nil
	data, err := json.Marshal(local)
	require.NoError(t, err)
	assert.JSONEq(t, `{"name": "preview", "annotations": {"readOnlyHint": false, "idempotentHint": true, "destructiveHint": false, "openWorldHint": false},
		"description": "Build and start, or restart, an app in aicoded dev and return its state and local address, or the problems that stop it.",
		"inputSchema": {"type": "object", "required": ["app"], "additionalProperties": false,
			"properties": {"app": {"type": "string", "description": "the app's name, from the app: line of its aicoded.yaml"}}}}`,
		string(data), "the local preview tool is unchanged")

	id := p.AddPublish("demo")
	out := result[previewOut](t, call(t, cs, "preview_publish", map[string]any{"publish": id}))
	assert.Equal(t, "https://demo.acme.preview.aicoded.cloud/", out.URL)
	assert.Equal(t, id, out.Publish)
	assert.Contains(t, out.Next, "the person invites")
	assert.Contains(t, out.Next, "reaches no outside service that production does not reach yet")
	ended := result[previewEndOut](t, call(t, cs, "preview_end", map[string]any{"app": "demo"}))
	assert.Equal(t, previewEndOut{App: "demo", Ended: true}, ended)
	res := call(t, cs, "preview_end", map[string]any{"app": "demo"})
	assert.True(t, res.IsError)
	assert.Equal(t, "no preview of demo is running", text(res))

	p.Answers(platformtest.Failed(1, 10))
	res = call(t, cs, "preview_publish", map[string]any{"publish": id})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-REL-029: the publish "+id+" did not pass its checks\n  fix: preview a publish that passed its checks")
}

// A publish is held for its preview once it passed: release_status tells the assistant to start its
// preview, then to give its address, and release asks for the release only when called.
func TestPublishToolsHoldForPreview(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	dir := gittest.NewApp(t, "demo")
	cs := connect(t, dir, io.Discard)

	out := result[publishOut](t, call(t, cs, "publish", map[string]any{"app": "demo", "summary": "Search"}))
	assert.False(t, out.Release)
	assert.Contains(t, out.Next, "release.state is held, do what release_status's next says")
	require.NotNil(t, p.Uploads()[0].Release)
	assert.False(t, *p.Uploads()[0].Release)

	p.RefusePreview(http.StatusConflict, "conflict", "E-REL-030", "the permission list declares the setting report_day with no value set for the preview")
	got := result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": out.ID}))
	assert.Equal(t, "held", got.Release.State)
	assert.Empty(t, got.Notes, "the note E-REL-039 for older clients is dropped: the state says held")
	assert.Equal(t, `the publish is held for preview: unless the person ended its preview, call preview_publish with publish "`+out.ID+
		`" and give the person the preview's url; call release with publish "`+out.ID+`" only when the person asks to release it; `+
		`until then it does not go live`, got.Next)
	res := call(t, cs, "preview_publish", map[string]any{"publish": out.ID})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-REL-030: the permission list declares the setting report_day")
	got = result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": out.ID}))
	assert.Contains(t, got.Next, "call preview_publish", "still held, with no preview")

	result[previewOut](t, call(t, cs, "preview_publish", map[string]any{"publish": out.ID}))
	got = result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": out.ID}))
	assert.Regexp(t, `^the publish is held for preview, and its preview runs at https://demo\.acme\.preview\.aicoded\.cloud/ until \S+Z: `+
		`give the person that address, and call release with publish "`+out.ID+`" only when`, got.Next)

	p.ReleaseAnswers(&platformtest.Release{Tier: "R1", AppType: "internal-tool@builtin", Reasons: []platformtest.Problem{}, State: "due"},
		platformtest.Live("demo"))
	released := result[releaseOut](t, call(t, cs, "release", map[string]any{"publish": out.ID}))
	assert.Equal(t, "due", released.Release.State)
	assert.Contains(t, released.Next, `call release_status with id "`+out.ID+`"`)
	result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": out.ID}))
	got = result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": out.ID}))
	assert.Equal(t, "https://demo.acme.apps.aicoded.cloud/", got.Release.URL)
	assert.Empty(t, got.Next)

	again := result[releaseOut](t, call(t, cs, "release", map[string]any{"publish": out.ID}))
	assert.True(t, again.Release.Live, "a request made again shows the publish as it is")
	assert.Equal(t, "tell the person the release is live, at its address, release.url", again.Next)

	plain := p.AddPublish("demo")
	res = call(t, cs, "release", map[string]any{"publish": plain})
	assert.True(t, res.IsError)
	assert.Equal(t, "E-REL-037: publish "+plain+" is not held for its owner's preview: it was published with --release, so its release was asked for at once\n"+
		"  fix: release only a held publish that passed its checks: aicoded status shows it as held\n"+
		"  docs: https://aicoded.dev/docs/errors/E-REL-037", text(res))
}

func TestReleaseTool(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	p.AddApp("demo", platformtest.Email)
	cs := connect(t, t.TempDir(), io.Discard)

	for state, next := range map[string]string{
		"waiting": "tell the person that an approver must approve the release before it goes live",
		"refused": "tell the person the publish was not released, and why: release.reason",
	} {
		id := p.AddPublish("demo")
		p.Hold(id)
		p.ReleaseAnswers(&platformtest.Release{Tier: "R2", AppType: "internal-tool@builtin", Reasons: []platformtest.Problem{}, State: state})
		out := result[releaseOut](t, call(t, cs, "release", map[string]any{"publish": id}))
		assert.Equal(t, state, out.Release.State)
		assert.Contains(t, out.Next, next)
	}

	older := p.AddPublish("demo")
	p.Hold(older)
	p.AddPublish("demo")
	res := call(t, cs, "release", map[string]any{"publish": older})
	assert.True(t, res.IsError)
	assert.Contains(t, text(res), "E-REL-038: publish "+older+" was superseded by a newer publish of the app, and only the app's newest publish is released\n  fix: release the app's newest publish")
}

func TestReleaseStatusReplaced(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignIn(t)
	p.AddApp("demo", platformtest.Email)
	cs := connect(t, t.TempDir(), io.Discard)
	older, id := p.AddPublish("demo"), p.AddPublish("demo")
	p.Hold(id)
	p.Answers(platformtest.Publish{Status: "passed", Release: &platformtest.Release{Tier: "R1", AppType: "internal-tool@builtin",
		Reasons: []platformtest.Problem{}, Replaced: older, ReplacedState: "waiting"}})

	got := result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": id}))
	assert.Equal(t, older, got.Release.Replaced)
	assert.Contains(t, got.Next, `call preview_publish with publish "`+id+`"`)
	assert.True(t, strings.HasSuffix(got.Next, "; tell the person: This publish replaced "+older+
		", which was waiting for approval; its approval card is gone. Ask for this one's release to get a new card."), got.Next)

	p.Answers(platformtest.Publish{Status: "passed", Release: &platformtest.Release{Tier: "R1", AppType: "internal-tool@builtin",
		Reasons: []platformtest.Problem{}, State: "superseded", Replaced: older, ReplacedState: "waiting"}})
	got = result[releaseStatusOut](t, call(t, cs, "release_status", map[string]any{"id": older}))
	assert.Empty(t, got.Next, "a superseded publish says nothing of what it replaced")
}
