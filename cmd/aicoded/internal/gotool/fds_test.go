//go:build linux || darwin

package gotool

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fdTest = `package main

import (
	"os"
	"strconv"
	"syscall"
	"testing"
)

func TestFD(t *testing.T) {
	fd, err := strconv.Atoi(os.Getenv("AICODED_TEST_FD"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(os.Getenv("AICODED_TEST_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	want := info.Sys().(*syscall.Stat_t)
	var got syscall.Stat_t
	if syscall.Fstat(fd, &got) == nil && got.Dev == want.Dev && got.Ino == want.Ino {
		t.Error("the test got the file")
	}
}
`

// The tests get none of the files that aicoded inherited.
func TestTestKeepsInheritedFiles(t *testing.T) {
	requireGo(t)
	file := t.TempDir()
	f, err := os.Open(file)
	require.NoError(t, err)
	defer f.Close()
	fd, err := syscall.Dup(int(f.Fd()))
	require.NoError(t, err)
	defer syscall.Close(fd)
	dir := module(t, "ok")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "fd_test.go"), []byte(fdTest), 0o600))
	ps, err := Test(t.Context(), dir, false, []string{"AICODED_TEST_FD=" + strconv.Itoa(fd), "AICODED_TEST_FILE=" + file})
	require.NoError(t, err)
	assert.Empty(t, ps)
}
