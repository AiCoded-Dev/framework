package dev

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"aicoded.dev/framework/cmd/aicoded/internal/devconfig"
	"aicoded.dev/framework/cmd/aicoded/internal/draft"
	"aicoded.dev/framework/cmd/aicoded/internal/fds"
	"aicoded.dev/framework/cmd/aicoded/internal/generate"
	"aicoded.dev/framework/cmd/aicoded/internal/gotool"
	"aicoded.dev/framework/cmd/aicoded/internal/migrations"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/runnerproto"
	"aicoded.dev/framework/runnerproto/egress"
	"aicoded.dev/framework/runnerproto/mysqlproxy"
	"aicoded.dev/framework/runnerproto/server"
)

const (
	readyTimeout  = 30 * time.Second
	stopTimeout   = 15 * time.Second
	maxSocketPath = 100
	runDirPattern = "aicoded-"
)

// Services are what the local runner gives an app besides the runner protocol.
type Services struct {
	// StateDir is the workspace's private folder from StateDir, an absolute path; file stores
	// and built apps live under it.
	StateDir string
	// MySQL creates the apps' databases; nil when dev.yaml names no MySQL server.
	MySQL *MySQLAdmin
	// Router carries the app's calls to the other apps of the workspace; with nil, every call
	// fails with E-RPC-011.
	Router *server.Router
	// Env is the environment the app runs in, which also names its database: devconfig.EnvDev
	// when empty, or devconfig.EnvPreview.
	Env devconfig.Env
	// Platform gives the migrations that the app in a folder published; with nil, they come from
	// the app's cache, .aicoded/migrations.json.
	Platform func(dir string) migrations.Platform

	// egress configures the client of the app's requests to outside services. Only tests set it.
	egress egress.Options
}

// env returns the environment of svc, devconfig.EnvDev when it names none.
func (svc Services) env() devconfig.Env { return cmp.Or(svc.Env, devconfig.EnvDev) }

// Instance is one app running under the local runner.
type Instance struct {
	Name string
	// Manifest is the app's permission list, with the sections aicoded generate wrote.
	Manifest manifest.Manifest

	values devconfig.AppValues
	dir    string
	// draft is the draft the instance's database got, as draftOf returns it.
	draft  string
	srv    *server.Server
	files  *fileStore
	egress *egress.Client
	store  *store
	runDir string
	cmd    *exec.Cmd
	exited chan struct{}
	// byHand marks the runner of an app the developer runs by hand: it has no process, and its
	// run folder outlives it.
	byHand bool
}

// Start builds the app in dir into the bin folder of svc.StateDir and runs it as launch does,
// with a store of its own that prints to out. It refuses an svc.StateDir that is not an
// absolute path.
func Start(ctx context.Context, dir string, m manifest.Manifest, values devconfig.AppValues, svc Services, signer *Signer, out io.Writer) (*Instance, error) {
	if err := checkStart(m, values, svc); err != nil {
		return nil, err
	}
	bin := filepath.Join(svc.StateDir, "bin", m.App)
	if err := build(ctx, dir, bin); err != nil {
		return nil, err
	}
	st := newStore(m.App, &lockedWriter{w: out})
	st.hideSecrets(values.Secrets)
	return launch(ctx, dir, bin, m, values, svc, signer, st)
}

// checkStart refuses to start the app of m when svc.StateDir is not an absolute path, when
// svc.Env is not empty, dev or preview, when values lack a setting or secret m declares, or when
// m declares sqldb and svc has no MySQL.
func checkStart(m manifest.Manifest, values devconfig.AppValues, svc Services) error {
	if !filepath.IsAbs(svc.StateDir) {
		return errors.New("dev: Services.StateDir must be an absolute path")
	}
	if !svc.env().Valid() {
		return errors.New("dev: Services.Env must be empty, dev or preview")
	}
	if missing := missingValues(m, values); len(missing) > 0 {
		return errs.New("E-DEV-003", fmt.Sprintf("no local values for %s of app %s", strings.Join(missing, ", "), m.App),
			"add them under workspaces.<this directory>.apps."+m.App+" in dev.yaml")
	}
	if m.SQLDB() && svc.MySQL == nil {
		return errs.New("E-DEV-006", m.App+" declares sqldb, but dev.yaml names no MySQL server",
			"add mysql: user:password@unix(/var/run/mysqld/mysqld.sock)/ under workspaces.<this directory> in dev.yaml")
	}
	return nil
}

// build compiles the main package in dir into the file bin, in a folder of mode 0700. The Go
// compiler's problems come back as one generate.Diagnostics.
func build(ctx context.Context, dir, bin string) error {
	if err := os.MkdirAll(filepath.Dir(bin), 0o700); err != nil {
		return err
	}
	problems, err := gotool.BuildBinary(ctx, dir, bin)
	if err != nil {
		return err
	}
	return generate.Diagnostics(problems).Err()
}

// launch runs bin, the built app in dir, with only AICODED_RUNNER_DIR in its environment and no
// files but stdin from /dev/null and its output, and returns once the app reports ready. The
// app's output lines, spans and mail go to st.
func launch(ctx context.Context, dir, bin string, m manifest.Manifest, values devconfig.AppValues, svc Services, signer *Signer, st *store) (*Instance, error) {
	if err := checkStart(m, values, svc); err != nil {
		return nil, err
	}
	runDir, err := newRunDir()
	if err != nil {
		return nil, err
	}
	i := &Instance{Name: m.App, Manifest: m, values: values, dir: dir, store: st, runDir: runDir, exited: make(chan struct{})}
	if err := i.run(ctx, bin, svc, signer); err != nil {
		i.Stop()
		return nil, err
	}
	return i, nil
}

// launchByHand serves the runner of the app of m in dir in runDir, for a process the developer
// starts by hand as often as they like. The instance has no process, and Stop leaves runDir in
// place.
func launchByHand(ctx context.Context, dir, runDir string, m manifest.Manifest, values devconfig.AppValues, svc Services, signer *Signer, st *store) (*Instance, error) {
	if err := checkStart(m, values, svc); err != nil {
		return nil, err
	}
	i := &Instance{Name: m.App, Manifest: m, values: values, dir: dir, store: st, runDir: runDir, exited: make(chan struct{}), byHand: true}
	if err := i.serve(ctx, svc, signer); err != nil {
		i.Stop()
		return nil, err
	}
	return i, nil
}

func (i *Instance) run(ctx context.Context, bin string, svc Services, signer *Signer) error {
	if err := i.serve(ctx, svc, signer); err != nil {
		return err
	}

	if err := fds.CloseOnExec(); err != nil {
		return err
	}
	// Stop ends the app with SIGTERM; the context only bounds the start-up.
	i.cmd = exec.CommandContext(context.WithoutCancel(ctx), bin)
	i.cmd.Dir = i.dir
	i.cmd.Env = []string{runnerproto.EnvRunnerDir + "=" + i.runDir}
	i.cmd.SysProcAttr = appSysProcAttr()
	i.cmd.Stdout, i.cmd.Stderr = i.store.writer(sourceApp), i.store.writer(sourceApp)
	if err := i.cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = i.cmd.Wait()
		close(i.exited)
	}()

	select {
	case <-i.srv.Ready():
		return nil
	case <-i.exited:
		return errs.New("E-DEV-004", i.Name+" exited before it was ready", "read the app's log lines above; main must call app.Main")
	case <-time.After(readyTimeout):
		return errs.New("E-DEV-004", i.Name+" did not report ready within 30s", "read the app's log lines above; main must call app.Main")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// serve serves the runner protocol on runner.sock in the run folder through the runner server,
// and the database on mysql.sock when the app declares sqldb, with a fresh form key. Before the
// server starts, it applies the app's migrations to its database, as the database's owner, and
// the proxy on mysql.sock then logs in as the data user.
func (i *Instance) serve(ctx context.Context, svc Services, signer *Signer) error {
	m := i.Manifest
	database, err := i.migrate(ctx, svc)
	if err != nil {
		return err
	}
	files, err := newFileStore(filepath.Join(svc.StateDir, "files", m.App), m.Stores())
	if err != nil {
		return err
	}
	i.files = files
	i.egress = egress.New(svc.egress)
	i.store.mail.setEmail(m.Email)
	opts := server.Options{
		Dir:        i.runDir,
		Manifest:   m,
		Env:        string(svc.env()),
		Version:    "dev",
		ViewerKeys: []ed25519.PublicKey{signer.Public()},
		CSRFKey:    newCSRFKey(),
		Providers:  providers(m, files, i.store, i.store.visitors, i.values, svc.Router, i.egress),
	}
	if database != nil {
		opts.Database = database
		opts.OnDatabaseError = func(err error) { i.store.add(sourceRunner, "ERROR", "database: "+err.Error(), true) }
	}
	if i.byHand {
		opts.OnReady = func() { fmt.Fprintf(i.store.out, "aicoded dev: %s is ready (run by hand)\n", m.App) }
	}
	i.srv, err = server.New(ctx, opts)
	return err
}

// migrate applies to the database of an app that declares sqldb the migrations it published and
// its draft, as Services.MySQL.Migrate does, and returns where the data user logs in. For any other
// app, it only refuses a draft, which the app has no database for.
func (i *Instance) migrate(ctx context.Context, svc Services) (*mysqlproxy.Upstream, error) {
	m := i.Manifest
	i.draft = draftOf(i.dir)
	if !m.SQLDB() {
		_, _, err := draft.Check(i.dir, m)
		return nil, err
	}
	var p migrations.Platform
	if svc.Platform != nil {
		p = svc.Platform(i.dir)
	}
	steps, warning, err := migrations.Steps(ctx, i.dir, m, p)
	if err != nil {
		return nil, err
	}
	if warning != "" {
		i.store.add(sourceRunner, "WARN", warning, true)
	}
	users, err := svc.MySQL.Migrate(ctx, m.App, string(svc.env()), steps)
	if err != nil {
		return nil, err
	}
	return &users.Data, nil
}

// draftOf returns the hex SHA-256 of the draft of the app in dir, or "" when it has none or it
// cannot be read.
func draftOf(dir string) string {
	text, err := draft.Read(dir)
	if err != nil || text == nil {
		return ""
	}
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:])
}

// Stop sends SIGTERM, waits for the app to exit (killing it after 15s) and removes its sockets.
// For an app run by hand, it stops only the runner, keeps the run folder and closes Exited.
func (i *Instance) Stop() {
	if i.cmd != nil && i.cmd.Process != nil {
		_ = i.cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-i.exited:
		case <-time.After(stopTimeout):
			_ = i.cmd.Process.Kill()
			<-i.exited
		}
	}
	if i.srv != nil {
		_ = i.srv.Close()
	}
	if i.files != nil {
		i.files.close()
	}
	if i.egress != nil {
		i.egress.CloseIdleConnections()
	}
	if i.byHand {
		close(i.exited)
		return
	}
	_ = os.RemoveAll(i.runDir)
}

// AppSocket returns the path of the app's HTTP socket.
func (i *Instance) AppSocket() string { return filepath.Join(i.runDir, runnerproto.AppSocket) }

// Exited is closed when the app process ends, or, for an app run by hand, when Stop stops its
// runner.
func (i *Instance) Exited() <-chan struct{} { return i.exited }

func missingValues(m manifest.Manifest, v devconfig.AppValues) []string {
	var missing []string
	for _, n := range m.Settings {
		if _, ok := v.Settings[n]; !ok {
			missing = append(missing, "setting "+n)
		}
	}
	for _, n := range m.Secrets {
		if _, ok := v.Secrets[n]; !ok {
			missing = append(missing, "secret "+n)
		}
	}
	return missing
}

// newRunDir creates the private directory for an app's sockets.
func newRunDir() (string, error) {
	env, base := "XDG_RUNTIME_DIR", os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		env, base = "TMPDIR", os.TempDir()
	}
	// os.MkdirTemp appends at most 10 random digits to the pattern.
	if len(filepath.Join(base, runDirPattern+"0123456789", runnerproto.RunnerSocket)) > maxSocketPath {
		return "", errs.New("E-DEV-005", "the socket directory "+base+" is too long for a Unix socket path",
			"set "+env+" to a short directory such as /tmp")
	}
	return os.MkdirTemp(base, runDirPattern)
}
