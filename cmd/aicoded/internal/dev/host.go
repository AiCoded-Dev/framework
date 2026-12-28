package dev

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"aicoded.dev/framework/cmd/aicoded/internal/control"
	"aicoded.dev/framework/cmd/aicoded/internal/devconfig"
	"aicoded.dev/framework/cmd/aicoded/internal/fds"
	"aicoded.dev/framework/cmd/aicoded/internal/generate"
	"aicoded.dev/framework/cmd/aicoded/internal/migrations"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/workspace"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/migrate"
)

// pingTimeout bounds the wait for an answer from an aicoded dev that may be running.
const pingTimeout = 2 * time.Second

// Options are what the developer chose for Host and Run.
type Options struct {
	// Manual names the apps the developer runs by hand, as aicoded dev --manual does.
	Manual []string
	// Login prints the login link of the dev UI, as aicoded dev does. Without it, the line names
	// only the dev UI's address.
	Login bool
}

// Run serves every app under dir on the local runner until ctx is done, as Host does, and
// prints the same lines. It refuses a dir with no app before it reads dev.yaml.
func Run(ctx context.Context, dir string, out io.Writer, opts Options) error {
	w, err := Host(ctx, dir, out, opts)
	if err != nil {
		return unlessStopped(ctx, err)
	}
	<-w.done
	w.Close()
	return nil
}

// Host starts aicoded dev for dir with the settings in dev.yaml, watching, and serves its control
// socket until Close, which comes by itself when ctx is done or Shutdown is called. It first keeps
// the files the process inherited from the apps, and fails with E-CLI-015 where it cannot. It
// refuses a dir with no app before it reads dev.yaml, and, with E-DEV-012, a dir that an aicoded
// dev runs for already, directly or through a folder above it, or that holds a folder an aicoded
// dev runs for. It claims the control socket before it starts any app, so that two starts never
// both build, and serves it while the apps start, each in state starting. A Shutdown then ends the
// start, and Host returns the closed workspace; when ctx ends it, Host returns ctx's error.
// dev.yaml is read again at every start of an app, for its values.
func Host(ctx context.Context, dir string, out io.Writer, opts Options) (*Workspace, error) {
	if err := fds.CloseOnExec(); err != nil {
		return nil, err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if _, err := workspace.AppsWith(root, generate.LoadManifest); err != nil {
		return nil, err
	}
	if sock, ok := running(ctx, root); ok {
		sctx, cancel := context.WithTimeout(ctx, pingTimeout)
		defer cancel()
		st, err := control.Dial(sock).Status(sctx)
		if err != nil {
			return nil, err
		}
		return nil, control.AlreadyRunning(st)
	}
	cfg, err := configPath()
	if err != nil {
		return nil, err
	}
	ws, err := devconfig.Load(cfg, root)
	if err != nil {
		return nil, err
	}
	state, err := stateDir(root)
	if err != nil {
		return nil, err
	}
	sock := control.SocketPath(state)
	l, err := control.Listen(ctx, sock)
	if err != nil {
		return nil, err
	}
	run, shutdown := context.WithCancel(ctx)
	w, err := prepare(run, Config{Root: root, State: state, Dev: ws, Out: out, Watch: true, Manual: opts.Manual, Login: opts.Login,
		Platform: PlatformFor,
		Values: func(app string) (devconfig.AppValues, error) {
			ws, err := devconfig.Load(cfg, root)
			if err != nil {
				return devconfig.AppValues{}, err
			}
			return ws.Apps[app], nil
		}})
	if err != nil {
		shutdown()
		_ = l.Close()
		return nil, err
	}
	sctx, cancel := context.WithCancel(context.WithoutCancel(run))
	done := make(chan struct{})
	w.control = sync.OnceFunc(func() {
		cancel()
		<-done
		_ = os.Remove(sock)
	})
	w.shutdown, w.done = shutdown, run.Done()
	go func() {
		defer close(done)
		if err := control.Serve(sctx, l, w); err != nil {
			fmt.Fprintf(w.out, "aicoded dev: the control socket stopped: %v\n", err)
		}
	}()
	if err := w.startApps(run); err != nil {
		if ctx.Err() != nil {
			return nil, err
		}
		return w, nil
	}
	context.AfterFunc(run, w.Close)
	return w, nil
}

// PlatformFor returns the client of the platform that AICODED_PLATFORM names, which gives the
// migrations that the app in dir published, with the sign-in that its commands use, as
// platform.SignedIn picks it. When there is no such sign-in, such as with a .aicoded/platform.json
// that names another platform, or when AICODED_PLATFORM is not valid, asking it fails with that
// error, and sends nothing.
func PlatformFor(dir string) migrations.Platform {
	address, err := platform.Address()
	if err != nil {
		return unreachable{err}
	}
	c, err := platform.SignedIn(address, dir, "", io.Discard)
	if err != nil {
		return unreachable{err}
	}
	return c
}

// unreachable is a platform that cannot be asked, for err.
type unreachable struct{ err error }

func (u unreachable) Migrations(context.Context, string) ([]migrate.Step, error) { return nil, u.err }

// FindRunning returns the root and control socket of an aicoded dev that runs for dir or a
// folder above it. One that answers with another control protocol counts as running.
func FindRunning(ctx context.Context, dir string) (root, socket string, ok bool) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", "", false
	}
	for {
		if state, err := StatePath(dir); err == nil {
			sock := control.SocketPath(state)
			if info, err := os.Lstat(sock); err == nil && info.Mode().Type() == fs.ModeSocket && answers(ctx, sock) {
				return dir, sock, true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false
		}
		dir = parent
	}
}

// running returns the control socket of an aicoded dev that runs for root, for a folder above
// it, or for a folder below it. The last it finds by asking every control socket under
// ~/.local/state/aicoded but root's own for the folder it runs for.
func running(ctx context.Context, root string) (string, bool) {
	if _, sock, ok := FindRunning(ctx, root); ok {
		return sock, true
	}
	own, err := StatePath(root)
	if err != nil {
		return "", false
	}
	states := filepath.Dir(own)
	entries, err := os.ReadDir(states)
	if err != nil {
		return "", false
	}
	below := strings.TrimSuffix(root, string(filepath.Separator)) + string(filepath.Separator)
	for _, e := range entries {
		if e.Name() == filepath.Base(own) {
			continue
		}
		sock := control.SocketPath(filepath.Join(states, e.Name()))
		if info, err := os.Lstat(sock); err != nil || info.Mode().Type() != fs.ModeSocket {
			continue
		}
		sctx, cancel := context.WithTimeout(ctx, pingTimeout)
		st, err := control.Dial(sock).Status(sctx)
		cancel()
		if err == nil && strings.HasPrefix(st.Root, below) {
			return sock, true
		}
	}
	return "", false
}

// RunningLogin returns the login link of the dev UI of the aicoded dev that Host refuses dir
// for, with E-DEV-012. It reads the token from that aicoded dev's state folder, and reports false
// when none runs or its token cannot be read.
func RunningLogin(ctx context.Context, dir string) (string, bool) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	sock, ok := running(ctx, root)
	if !ok {
		return "", false
	}
	sctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	st, err := control.Dial(sock).Status(sctx)
	if err != nil {
		return "", false
	}
	token, err := readToken(filepath.Dir(sock), false)
	if err != nil {
		return "", false
	}
	return loginLink(st.Gateway, token), true
}

// answers reports whether an aicoded dev answers on the control socket sock.
func answers(ctx context.Context, sock string) bool {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	err := control.Dial(sock).Ping(ctx)
	return err == nil || errs.Code(err) == "E-DEV-013"
}
