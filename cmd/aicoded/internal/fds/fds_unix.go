//go:build linux || darwin

package fds

import (
	"os"
	"runtime"
	"strconv"
	"syscall"
)

// CloseOnExec marks every open descriptor of the process above stderr close-on-exec, so that a
// program the process starts gets only the files given to it. The mark holds for every program
// the process starts afterwards. It lists the descriptors from /proc/self/fd on Linux and /dev/fd
// on macOS, and fails with E-CLI-015 when it cannot.
func CloseOnExec() error {
	dir := "/dev/fd"
	if runtime.GOOS == "linux" {
		dir = "/proc/self/fd"
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return refused("cannot list the open files of aicoded: " + err.Error())
	}
	for _, e := range entries {
		fd, err := strconv.Atoi(e.Name())
		if err != nil {
			return refused("cannot list the open files of aicoded: " + dir + " holds " + strconv.Quote(e.Name()))
		}
		if fd > 2 {
			syscall.CloseOnExec(fd)
		}
	}
	return nil
}
