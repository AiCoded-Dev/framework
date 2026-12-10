//go:build !linux && !darwin

package fds

// CloseOnExec fails with E-CLI-015: on this system aicoded cannot list the open files of its
// process to keep them from the programs it starts.
func CloseOnExec() error {
	return refused("aicoded runs apps and their tests on Linux and macOS only")
}
