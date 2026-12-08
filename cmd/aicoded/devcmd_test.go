package main

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/control"
	"aicoded.dev/framework/cmd/aicoded/internal/dev"
	"aicoded.dev/framework/cmd/aicoded/internal/devapi"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/scaffold"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
)

// runMainEnv makes this test binary run as aicoded, so that aicoded dev --detach can start it.
const runMainEnv = "AICODED_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// devWorkspace makes a workspace under a new home with the app notes, made by aicoded init,
// served on a free port, and returns its root. The aicoded dev it runs is stopped when the test
// ends.
func devWorkspace(t *testing.T) string {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not in PATH")
	}
	t.Setenv("GOPROXY", "off")
	home := testhome.Set(t)
	root := filepath.Join(home, "work")
	require.NoError(t, os.Mkdir(root, 0o700))
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	_, err = scaffold.Create(t.Context(), root, "notes", scaffold.Framework{Dir: checkout}, io.Discard, platform.AppFile{})
	require.NoError(t, err)
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := l.Addr().(*net.TCPAddr).Port
	require.NoError(t, l.Close())
	testhome.DevYAML(t, home, fmt.Sprintf("workspaces:\n  %s:\n    port: %d\n", root, port))
	t.Setenv(runMainEnv, "1")
	t.Cleanup(func() {
		var errOut bytes.Buffer
		if code := run([]string{"dev", "stop", root}, io.Discard, &errOut); code != 0 && !strings.Contains(errOut.String(), "E-DEV-022") {
			t.Errorf("aicoded dev stop: %s", errOut.String())
		}
	})
	return root
}

// devStatus returns the status of the aicoded dev that runs for root.
func devStatus(t *testing.T, root string) devapi.Status {
	_, sock, ok := dev.FindRunning(t.Context(), root)
	require.True(t, ok, "aicoded dev runs for "+root)
	st, err := control.Dial(sock).Status(t.Context())
	require.NoError(t, err)
	return st
}

// files returns the paths of the files under root.
func files(t *testing.T, root string) []string {
	var out []string
	require.NoError(t, filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		out = append(out, path)
		return err
	}))
	return out
}

func TestDetachServes(t *testing.T) {
	root := devWorkspace(t)
	before := files(t, root)

	var out, errOut bytes.Buffer
	require.Equal(t, 0, run([]string{"dev", "--detach", root}, &out, &errOut), errOut.String())
	st := devStatus(t, root)
	require.Len(t, st.Apps, 1)
	assert.Equal(t, devapi.Running, st.Apps[0].State)
	assert.Equal(t, "notes  running  "+st.Apps[0].URL+"\n", out.String())

	state, err := dev.StatePath(root)
	require.NoError(t, err)
	info, err := os.Stat(filepath.Join(state, "dev.log"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	assert.Equal(t, before, files(t, root), "aicoded dev --detach writes nothing into the workspace")
}

func TestDetachReportsFailure(t *testing.T) {
	root := devWorkspace(t)
	main := filepath.Join(root, "notes", "main.go")
	data, err := os.ReadFile(main)
	require.NoError(t, err)
	data = append(data, "\nvar broken int = \"text\"\n"...)
	require.NoError(t, os.WriteFile(main, data, 0o600))
	line := bytes.Count(data, []byte("\n"))

	var out, errOut bytes.Buffer
	assert.Equal(t, 1, run([]string{"dev", "--detach", root}, &out, &errOut), errOut.String())
	assert.True(t, strings.HasPrefix(out.String(), "notes  failed  http://notes.localhost:"), out.String())
	assert.Contains(t, out.String(), fmt.Sprintf("main.go:%d", line))

	out.Reset()
	assert.Equal(t, 0, run([]string{"dev", "status", root}, &out, &errOut), errOut.String())
	assert.Contains(t, out.String(), fmt.Sprintf("main.go:%d", line), "aicoded dev keeps running")
}

func TestDetachAlreadyRunning(t *testing.T) {
	root := devWorkspace(t)
	var out, errOut bytes.Buffer
	require.Equal(t, 0, run([]string{"dev", "--detach", root}, &out, &errOut), errOut.String())
	first := out.String()

	out.Reset()
	assert.Equal(t, 0, run([]string{"dev", "--detach", filepath.Join(root, "notes")}, &out, &errOut), errOut.String())
	assert.Equal(t, first, out.String())
}

func TestDetachChildFails(t *testing.T) {
	testhome.Set(t)
	t.Setenv(runMainEnv, "1")
	var out, errOut bytes.Buffer
	assert.Equal(t, 1, run([]string{"dev", "--detach", t.TempDir()}, &out, &errOut))
	assert.Contains(t, errOut.String(), "E-MAN-006", "the end of dev.log")
	assert.Empty(t, out.String())
}

// An aicoded dev of another control protocol is refused at once, not waited for.
func TestDetachOtherProtocol(t *testing.T) {
	testhome.Set(t)
	root := t.TempDir()
	state, err := dev.StateDir(root)
	require.NoError(t, err)
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "unix", control.SocketPath(state))
	require.NoError(t, err)
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Aicoded-Control", "2")
		_, _ = io.WriteString(w, `{}`)
	})}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })

	var out, errOut bytes.Buffer
	began := time.Now()
	assert.Equal(t, 1, run([]string{"dev", "--detach", root}, &out, &errOut))
	assert.Less(t, time.Since(began), 10*time.Second)
	assert.Contains(t, errOut.String(), "E-DEV-013")
	assert.Empty(t, out.String())
}

func TestDevRestartAndStop(t *testing.T) {
	root := devWorkspace(t)
	var out, errOut bytes.Buffer
	require.Equal(t, 0, run([]string{"dev", "--detach", root}, &out, &errOut), errOut.String())
	since := devStatus(t, root).Apps[0].Since

	out.Reset()
	t.Chdir(root)
	assert.Equal(t, 0, run([]string{"dev", "restart", "notes"}, &out, &errOut), errOut.String())
	app := devStatus(t, root).Apps[0]
	assert.Equal(t, "notes  running  "+app.URL+"\n", out.String())
	assert.True(t, app.Since.After(since), "the app was built and started again")

	assert.Equal(t, 1, run([]string{"dev", "restart", "nope"}, &out, &errOut))
	assert.Contains(t, errOut.String(), "E-DEV-014")

	assert.Equal(t, 0, run([]string{"dev", "stop"}, &out, &errOut), errOut.String())
	_, _, ok := dev.FindRunning(t.Context(), root)
	assert.False(t, ok, "aicoded dev stopped")
}

func TestDevCommandsWithoutDev(t *testing.T) {
	testhome.Set(t)
	root := t.TempDir()
	for _, args := range [][]string{{"status", root}, {"restart", "x", root}, {"stop", root}} {
		var out, errOut bytes.Buffer
		assert.Equal(t, 1, run(append([]string{"dev"}, args...), &out, &errOut), args)
		assert.Contains(t, errOut.String(), "E-DEV-022: aicoded dev does not run for this folder\n  fix: run aicoded dev --detach in the app's folder\n", args)
		assert.Empty(t, out.String(), args)
	}
}

func TestDevCommandsUsage(t *testing.T) {
	for _, args := range [][]string{{"status", "a", "b"}, {"restart"}, {"restart", "x", "a", "b"}, {"stop", "a", "b"}} {
		var out, errOut bytes.Buffer
		assert.Equal(t, 2, run(append([]string{"dev"}, args...), &out, &errOut), args)
	}
}
