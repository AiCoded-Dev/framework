// Package fds keeps the files aicoded inherited from the programs it starts: apps and their
// tests, which are not trusted, get only the files aicoded gives them.
package fds

import "aicoded.dev/framework/internal/errs"

func refused(msg string) error {
	return errs.New("E-CLI-015", msg, "run aicoded on macOS, or on Linux with /proc mounted")
}
