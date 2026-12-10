//go:build linux || darwin

package fds

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// child reports whether a shell started now gets fd.
func child(t *testing.T, fd int) string {
	out, err := exec.CommandContext(t.Context(), "/bin/sh", "-c",
		fmt.Sprintf("if [ -e /dev/fd/%d ]; then echo inherited; else echo kept; fi", fd)).Output()
	require.NoError(t, err)
	return string(out)
}

func TestCloseOnExec(t *testing.T) {
	f, err := os.Open(t.TempDir())
	require.NoError(t, err)
	defer f.Close()
	fd, err := syscall.Dup(int(f.Fd()))
	require.NoError(t, err)
	defer syscall.Close(fd)
	require.Equal(t, "inherited\n", child(t, fd), "a child gets a file without the mark")

	require.NoError(t, CloseOnExec())
	assert.Equal(t, "kept\n", child(t, fd), "a child does not get it once marked")
	var st syscall.Stat_t
	require.NoError(t, syscall.Fstat(fd, &st), "the process keeps it")
	for fd := range 3 {
		assert.False(t, marked(t, fd), "descriptor %d keeps going to children", fd)
	}
}

// marked reports whether fd has the close-on-exec mark.
func marked(t *testing.T, fd int) bool {
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFD, 0)
	require.Zero(t, errno)
	return flags&syscall.FD_CLOEXEC != 0
}
