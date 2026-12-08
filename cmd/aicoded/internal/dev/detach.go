package dev

import (
	"errors"
	"path/filepath"
)

// ErrNoDetach is the usage error of aicoded dev --detach on a system where it does not run.
var ErrNoDetach = errors.New("aicoded dev --detach runs on Linux and macOS; run aicoded dev in a terminal")

// LogPath returns the file that aicoded dev --detach writes the output of the aicoded dev for the
// workspace rooted at root into, dev.log in its state folder, which it creates.
func LogPath(root string) (string, error) {
	state, err := StateDir(root)
	if err != nil {
		return "", err
	}
	return filepath.Join(state, "dev.log"), nil
}
