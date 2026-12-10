//go:build linux || darwin

package dev

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"aicoded.dev/framework/cmd/aicoded/internal/fds"
)

// Detach starts exe with args in a session of its own, with stdin from /dev/null and stdout and
// stderr appended to LogPath(root), which it empties first and keeps at mode 0600. The process
// gets no other file, also none that the caller inherited, and outlives ctx and the caller.
func Detach(ctx context.Context, exe string, args []string, root string) (*os.Process, error) {
	if err := fds.CloseOnExec(); err != nil {
		return nil, err
	}
	path, err := LogPath(root)
	if err != nil {
		return nil, err
	}
	log, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_TRUNC|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	defer log.Close()
	if err := log.Chmod(0o600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(context.WithoutCancel(ctx), exe, args...)
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Process, nil
}
