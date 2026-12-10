//go:build linux || darwin

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/dev"
)

// gatedWorkspace is devWorkspace with an app that, once started, waits for atGate's writer to
// close before it calls app.Main, so that aicoded dev stays starting until the test lets it go.
func gatedWorkspace(t *testing.T) (root, gate string) {
	root = devWorkspace(t)
	gate = filepath.Join(t.TempDir(), "gate")
	require.NoError(t, syscall.Mkfifo(gate, 0o600))
	main := fmt.Sprintf(`package main

import (
	"os"

	"aicoded.dev/framework/app"

	"notes/pages"
)

func main() {
	_, _ = os.ReadFile(%q)
	app.Main(app.Options{Handler: pages.NewHandler()})
}
`, gate)
	require.NoError(t, os.WriteFile(filepath.Join(root, "notes", "main.go"), []byte(main), 0o600))
	return root, gate
}

// atGate returns the writer of gate once the app waits at it; closing it lets the app go on.
func atGate(t *testing.T, gate string) *os.File {
	var f *os.File
	require.Eventually(t, func() bool {
		var err error
		f, err = os.OpenFile(gate, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		return err == nil
	}, 2*time.Minute, 20*time.Millisecond, "the app waits at the gate")
	t.Cleanup(func() { _ = f.Close() })
	return f
}

type outcome struct {
	code        int
	out, errOut string
}

// detachAsync runs aicoded dev --detach for root in the background.
func detachAsync(root string) <-chan outcome {
	ch := make(chan outcome, 1)
	go func() {
		var out, errOut bytes.Buffer
		code := run([]string{"dev", "--detach", root}, &out, &errOut)
		ch <- outcome{code, out.String(), errOut.String()}
	}()
	return ch
}

func TestDetachTwiceDuringStart(t *testing.T) {
	root, gate := gatedWorkspace(t)
	first := detachAsync(root)
	gateWriter := atGate(t, gate)

	var out, errOut bytes.Buffer
	require.Equal(t, 0, run([]string{"dev", "status", root}, &out, &errOut), errOut.String())
	assert.True(t, strings.HasPrefix(out.String(), "notes  starting  http://notes.localhost:"), out.String())
	second := detachAsync(root)
	require.NoError(t, gateWriter.Close())

	url := devStatus(t, root).Apps[0].URL
	for _, o := range []outcome{<-first, <-second} {
		assert.Equal(t, 0, o.code, o.errOut)
		assert.Equal(t, "notes  running  "+url+"\n", o.out)
	}
	path, err := dev.LogPath(root)
	require.NoError(t, err)
	log, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(log), "aicoded dev: the dev UI is at"), "one aicoded dev started")
	assert.NotContains(t, string(log), "E-DEV-012")
	assert.NotContains(t, string(log), "\x00")
}

func TestStopDuringStart(t *testing.T) {
	root, gate := gatedWorkspace(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out, errOut bytes.Buffer
	code, err := detachDev(ctx, root, nil, &out, &errOut)
	require.NoError(t, err)
	assert.Equal(t, 1, code)
	assert.Regexp(t, `^aicoded dev: stopped waiting; aicoded dev \(process \d+\) goes on starting in the background: `+
		`aicoded dev status shows its apps, and aicoded dev stop stops it\n$`, errOut.String())
	atGate(t, gate)

	out.Reset()
	require.Equal(t, 0, run([]string{"dev", "status", root}, &out, &errOut), errOut.String())
	assert.True(t, strings.HasPrefix(out.String(), "notes  starting  http://notes.localhost:"), out.String())
	require.Equal(t, 0, run([]string{"dev", "stop", root}, &out, &errOut), errOut.String())
	_, _, ok := dev.FindRunning(t.Context(), root)
	assert.False(t, ok, "aicoded dev stopped during the start")
}
