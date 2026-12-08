//go:build !unix

package dev

import (
	"context"
	"os"
)

// Detach fails with ErrNoDetach on a system without sessions.
func Detach(context.Context, string, []string, string) (*os.Process, error) {
	return nil, ErrNoDetach
}
