//go:build linux || darwin

package dev

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLaunchKeepsInheritedFiles(t *testing.T) {
	_, probe := inheritable(t)
	bin := filepath.Join(t.TempDir(), "app")
	// The shell that reads the script holds it open; the one it execs holds only what it got.
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh\nexec /bin/sh -c '"+probe+"'\n"), 0o700))
	signer, err := NewSigner()
	require.NoError(t, err)
	var out syncBuffer
	// The stand-in app prints whether it got the file and exits, so it never reports ready.
	_, err = launch(t.Context(), helloDir(t), bin, helloManifest(t), helloValues,
		Services{StateDir: t.TempDir()}, signer, newStore("hello", &out))
	require.ErrorContains(t, err, "exited before it was ready")
	assert.Contains(t, out.String(), "hello | kept\n", "the app does not get the inherited file")
}
