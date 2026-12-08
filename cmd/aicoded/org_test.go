package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// initApp runs aicoded init with args in a new current folder, with this checkout as the
// framework, and returns its exit code and errors.
func initApp(t *testing.T, args ...string) (int, string) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not in PATH")
	}
	t.Setenv("GOPROXY", "off")
	t.Setenv("AICODED_PLATFORM", "https://api.acme.example")
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	old := frameworkDir
	t.Cleanup(func() { frameworkDir = old })
	frameworkDir = checkout
	t.Chdir(t.TempDir())
	var out, errOut bytes.Buffer
	return run(append([]string{"init"}, args...), &out, &errOut), errOut.String()
}

func TestInitWritesPlatformFile(t *testing.T) {
	code, errOut := initApp(t, "--org", "acme", "rooms")
	require.Equal(t, 0, code, errOut)
	data, err := os.ReadFile(filepath.Join("rooms", ".aicoded", "platform.json"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"platform": "https://api.acme.example", "org": "acme"}`, string(data))

	git := func(args ...string) error {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = "rooms"
		return cmd.Run()
	}
	require.NoError(t, git("init", "-q"))
	var exit *exec.ExitError
	require.ErrorAs(t, git("check-ignore", "-q", ".aicoded/platform.json"), &exit, "the file is committed with the app")
	assert.Equal(t, 1, exit.ExitCode())
}

func TestInitWithoutOrgNoFile(t *testing.T) {
	code, errOut := initApp(t, "rooms")
	require.Equal(t, 0, code, errOut)
	assert.FileExists(t, filepath.Join("rooms", "aicoded.yaml"))
	assert.NoFileExists(t, filepath.Join("rooms", ".aicoded", "platform.json"))
}

func TestInitBadOrg(t *testing.T) {
	code, errOut := initApp(t, "--org", "Bad_Slug", "rooms")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "--org must name an organisation")
	assert.NoDirExists(t, "rooms")
}

func TestOrgCommand(t *testing.T) {
	t.Setenv("AICODED_PLATFORM", "https://api.acme.example")
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aicoded.yaml"), []byte("app: rooms\n"), 0o644))
	var out, errOut bytes.Buffer
	require.Equal(t, 0, run([]string{"org", "beta", dir}, &out, &errOut), errOut.String())
	data, err := os.ReadFile(filepath.Join(dir, ".aicoded", "platform.json"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"platform": "https://api.acme.example", "org": "beta"}`, string(data))
	assert.Contains(t, out.String(), "commit")

	t.Chdir(dir)
	require.Equal(t, 0, run([]string{"org", "acme"}, &out, &errOut), errOut.String())
	data, err = os.ReadFile(filepath.Join(dir, ".aicoded", "platform.json"))
	require.NoError(t, err)
	assert.JSONEq(t, `{"platform": "https://api.acme.example", "org": "acme"}`, string(data))

	assert.Equal(t, 2, run([]string{"org", "Bad_Slug", dir}, &out, &errOut))
	assert.Equal(t, 2, run([]string{"org"}, &out, &errOut))
	errOut.Reset()
	empty := t.TempDir()
	assert.Equal(t, 2, run([]string{"org", "acme", empty}, &out, &errOut))
	assert.Contains(t, errOut.String(), "not an app folder")
	assert.NoDirExists(t, filepath.Join(empty, ".aicoded"))
}
