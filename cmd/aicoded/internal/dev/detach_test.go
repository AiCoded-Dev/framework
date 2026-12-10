//go:build linux || darwin

package dev

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
)

func TestLogPath(t *testing.T) {
	testhome.Set(t)
	root := t.TempDir()
	path, err := LogPath(root)
	require.NoError(t, err)
	state, err := StatePath(root)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(state, "dev.log"), path)
	assert.DirExists(t, state)
}

func TestDetach(t *testing.T) {
	testhome.Set(t)
	root := t.TempDir()
	path, err := LogPath(root)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, []byte("the last run\n"), 0o644))
	open, err := os.Open(root)
	require.NoError(t, err)
	defer open.Close()

	script := `echo started; if [ -d /proc/$$/fd ]; then ls /proc/$$/fd; readlink /proc/$$/fd/0; fi; echo oops >&2`
	proc, err := Detach(t.Context(), "/bin/sh", []string{"-c", script}, root)
	require.NoError(t, err)
	pgid, err := syscall.Getpgid(proc.Pid)
	require.NoError(t, err)
	assert.Equal(t, proc.Pid, pgid, "the child leads a session of its own")
	state, err := proc.Wait()
	require.NoError(t, err)
	assert.True(t, state.Success())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	want := "started\noops\n"
	if runtime.GOOS == "linux" {
		want = "started\n0\n1\n2\n/dev/null\noops\n"
	}
	assert.Equal(t, want, string(data), "the log starts empty, and the child has only stdin from /dev/null and the log")
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	entries, err := os.ReadDir(root)
	require.NoError(t, err)
	assert.Empty(t, entries, "nothing is written in the workspace")
}

// inheritable returns a descriptor of a new file without the close-on-exec mark, as a file that
// aicoded inherited may have, and a shell command that prints whether the shell got it.
func inheritable(t *testing.T) (fd int, probe string) {
	f, err := os.Open(t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	fd, err = syscall.Dup(int(f.Fd()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Close(fd) })
	probe = fmt.Sprintf("if [ -e /dev/fd/%d ]; then echo inherited; else echo kept; fi", fd)
	out, err := exec.CommandContext(t.Context(), "/bin/sh", "-c", probe).Output()
	require.NoError(t, err)
	require.Equal(t, "inherited\n", string(out), "a plain child gets the file")
	return fd, probe
}

func TestDetachKeepsInheritedFiles(t *testing.T) {
	testhome.Set(t)
	root := t.TempDir()
	fd, probe := inheritable(t)
	proc, err := Detach(t.Context(), "/bin/sh", []string{"-c", probe}, root)
	require.NoError(t, err)
	_, err = proc.Wait()
	require.NoError(t, err)

	path, err := LogPath(root)
	require.NoError(t, err)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "kept\n", string(data), "the detached child does not get the inherited file")
	var st syscall.Stat_t
	assert.NoError(t, syscall.Fstat(fd, &st), "the caller keeps the file")
}

func TestDetachRefusesALinkedLog(t *testing.T) {
	testhome.Set(t)
	root := t.TempDir()
	path, err := LogPath(root)
	require.NoError(t, err)
	target := filepath.Join(t.TempDir(), "elsewhere")
	require.NoError(t, os.WriteFile(target, []byte("keep"), 0o600))
	require.NoError(t, os.Symlink(target, path))

	_, err = Detach(t.Context(), "/bin/sh", []string{"-c", "echo x"}, root)
	require.Error(t, err)
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(data))
}
