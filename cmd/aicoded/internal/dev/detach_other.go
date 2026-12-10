//go:build !linux && !darwin

package dev

import (
	"context"
	"os"
)

// Detach fails with ErrNoDetach on a system other than Linux and macOS.
func Detach(context.Context, string, []string, string) (*os.Process, error) {
	return nil, ErrNoDetach
}
