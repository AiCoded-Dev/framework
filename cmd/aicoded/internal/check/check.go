// Package check runs aicoded check on the apps of a workspace: for each app, the precheck of the
// lint package, generate, the check of the snapshots it holds, the check of its pin file, the
// check of its schema-change draft, go build, go vet, the rules of the lint package and go test,
// with a test database for an app that declares sqldb.
package check

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"

	"aicoded.dev/framework/cmd/aicoded/internal/dev"
	"aicoded.dev/framework/cmd/aicoded/internal/devconfig"
	"aicoded.dev/framework/cmd/aicoded/internal/draft"
	"aicoded.dev/framework/cmd/aicoded/internal/fds"
	"aicoded.dev/framework/cmd/aicoded/internal/generate"
	"aicoded.dev/framework/cmd/aicoded/internal/gotool"
	"aicoded.dev/framework/cmd/aicoded/internal/migrations"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/problem"
	"aicoded.dev/framework/cmd/aicoded/internal/surface"
	"aicoded.dev/framework/cmd/aicoded/internal/workspace"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/lint"
	"aicoded.dev/framework/manifest"
)

// Options says what aicoded check checks.
type Options struct {
	// Frozen writes nothing; every generated file that would change is an E-CHK-001 problem.
	Frozen bool
	// App limits the check to one app; "" checks every app. An unknown name is E-DEV-014.
	App string
	// FrameworkDir is the framework checkout this aicoded was installed from, or "" for a
	// released aicoded. Lint lets an app's go.mod replace the framework with this folder only
	// (E-LINT-011).
	FrameworkDir string
	// NoTests skips the tests and the probe of -race.
	NoTests bool
	// MySQL returns the admin DSN of the MySQL server in dev.yaml, or ""; nil is "". aicoded check
	// asks for it once, and only when the tests of an app that declares sqldb run. With a server,
	// each such app gets a new test database, which aicoded check makes as aicoded dev makes a dev
	// database and drops after the tests; the tests find the data user's DSN in AICODED_TEST_DB.
	// An error of MySQL, or a DSN that is not valid (E-DEV-007), stops the whole check.
	MySQL func() (string, error)
	// Platform gives the migrations that the app in a folder published, applied to its test
	// database before its draft; with nil, they come from the app's cache.
	Platform func(dir string) migrations.Platform
}

// EnvTestDB is the variable that holds, for an app's tests, the DSN of the data user of its test
// database, or "" when it has none.
const EnvTestDB = "AICODED_TEST_DB"

// WithDatabase returns opts with the MySQL server that dev.yaml names for the workspace of dir, or
// of a folder above it, read only when an app needs it, and the platform that AICODED_PLATFORM
// names, which give each app that declares sqldb its test database. With NoTests, it returns opts
// as they are.
func WithDatabase(dir string, opts Options) (Options, error) {
	if opts.NoTests {
		return opts, nil
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return opts, err
	}
	opts.MySQL = func() (string, error) {
		path, err := devconfig.DefaultPath()
		if err != nil {
			return "", err
		}
		return devconfig.MySQL(path, root)
	}
	opts.Platform = dev.PlatformFor
	return opts, nil
}

// Report is what aicoded check found.
type Report struct {
	Apps   []App `json:"apps"`
	Frozen bool  `json:"frozen,omitempty"`
	// NoTests is set when the tests did not run.
	NoTests bool     `json:"no_tests,omitempty"`
	Race    bool     `json:"race"`
	Notes   []string `json:"notes,omitempty"`
}

// App is what aicoded check found in one app.
type App struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
	// Changed lists the generated files generate wrote, or with Frozen the ones out of date.
	Changed  []string          `json:"changed,omitempty"`
	Warnings []string          `json:"warnings,omitempty"`
	Problems []problem.Problem `json:"problems,omitempty"`
	// Notes are what lint reports without failing the app, such as E-DATA-001, once lint has
	// read its code.
	Notes []problem.Problem `json:"notes,omitempty"`
	// Surface is the app's size, once lint has read its code.
	Surface *surface.Surface `json:"surface,omitempty"`
}

var (
	precheck  = lint.Precheck
	probeRace = gotool.Race
	goBuild   = gotool.Build
	goVet     = gotool.Vet
	runLint   = lint.Run
	goTest    = gotool.Test
)

// Run checks the apps under dir. Its error is one of the whole run: E-CLI-015 first, when the
// tests would run where aicoded cannot keep its inherited files from them, no app, a permission
// list that does not load, two apps with one name, an unknown Options.App, no go command, a
// package that lint cannot load once the app builds, or ctx ending. Everything else is a problem
// of an app, such as E-CHK-007 when lint cannot run with this go command. Lint's precheck of
// GOFLAGS and the vendor folder runs for every app before any other go command, since both
// decide what the go command builds and runs; -race is then probed in the first app that passed
// it, unless Options.NoTests skips the tests. A step that fails skips the later steps of its app,
// and every app is checked.
func Run(ctx context.Context, dir string, opts Options) (Report, error) {
	if !opts.NoTests {
		if err := fds.CloseOnExec(); err != nil {
			return Report{}, err
		}
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return Report{}, err
	}
	all, err := workspace.Apps(root)
	if err != nil {
		return Report{}, err
	}
	apps, err := workspace.Select(all, opts.App)
	if err != nil {
		return Report{}, err
	}
	if err := gotool.Find(); err != nil {
		return Report{}, err
	}
	refused := map[string][]*errs.Error{}
	probe := ""
	for _, a := range apps {
		ps, err := precheck(ctx, a.Dir)
		if err != nil {
			return Report{}, err
		}
		if len(ps) > 0 {
			refused[a.Name] = ps
		} else if probe == "" {
			probe = a.Dir
		}
	}
	r := Report{Frozen: opts.Frozen, NoTests: opts.NoTests}
	if probe != "" && !opts.NoTests {
		race, why, err := probeRace(ctx, probe)
		if err != nil {
			why = err.Error()
		}
		r.Race = race
		if !race {
			r.Notes = append(r.Notes, "tests ran without -race: "+why+"; the delivery pipeline will run them with -race")
		}
	}
	names := workspace.Names(all)
	admin := sync.OnceValues(func() (*dev.MySQLAdmin, error) {
		if opts.MySQL == nil {
			return nil, nil
		}
		dsn, err := opts.MySQL()
		if err != nil || dsn == "" {
			return nil, err
		}
		return dev.NewMySQLAdmin(dsn)
	})
	for _, a := range apps {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		if ps := refused[a.Name]; len(ps) > 0 {
			r.Apps = append(r.Apps, App{Name: a.Name, Dir: a.Dir, Problems: problem.FromErrs(a.Name, ps)})
			continue
		}
		app, held, err := checkApp(ctx, a, names, opts, r.Race, admin)
		if err != nil {
			return Report{}, err
		}
		r.Apps = append(r.Apps, app)
		r.Notes = append(r.Notes, held...)
	}
	return r, nil
}

// checkApp checks the app a of the workspace names, which passed lint's precheck, and returns
// the notes of its held snapshots. admin gives the MySQL server of the test databases, or nil.
// Its error stops the whole check.
func checkApp(ctx context.Context, a workspace.App, names map[string]string, opts Options, race bool,
	admin func() (*dev.MySQLAdmin, error)) (App, []string, error) {
	out := App{Name: a.Name, Dir: a.Dir}
	res, err := generate.Run(a.Dir, generate.Options{Workspace: names, Frozen: opts.Frozen})
	out.Changed, out.Warnings = res.Changed, res.Warnings
	if err != nil {
		out.Problems = problem.From(a.Name, err)
		return out, nil, nil
	}
	path := filepath.Join(a.Dir, manifest.FileName)
	data, err := readFile(a.Dir, manifest.FileName)
	if errors.Is(err, fs.ErrNotExist) {
		err = errs.New("E-MAN-006", path+" does not exist", "run aicoded in the app's directory, next to aicoded.yaml")
	}
	if err != nil {
		out.Problems = problem.From(a.Name, err)
		return out, nil, nil
	}
	m, err := manifest.Parse(path, data)
	if err != nil {
		out.Problems = problem.From(a.Name, err)
		return out, nil, nil
	}
	if frameworkBefore(a.Dir, classesOptional) {
		if missing := manifest.MissingClasses(path, data); len(missing) > 0 {
			out.Problems = problem.FromErrs(a.Name, missing)
			return out, nil, nil
		}
	} else {
		out.Notes = append(out.Notes, problem.FromErrs(a.Name, manifest.ClassNotes(path, data))...)
	}
	held, err := generate.CheckHeld(a.Name, names)
	if err != nil {
		out.Problems = problem.From(a.Name, err)
		return out, nil, nil
	}
	steps := []func() ([]*errs.Error, error){
		func() ([]*errs.Error, error) { return checkPins(a.Dir, m), nil },
		func() ([]*errs.Error, error) {
			_, notes, err := draft.Check(a.Dir, m)
			out.Notes = append(out.Notes, problem.FromErrs(a.Name, notes)...)
			return codedErrs(err)
		},
		func() ([]*errs.Error, error) { return goBuild(ctx, a.Dir) },
		func() ([]*errs.Error, error) { return goVet(ctx, a.Dir) },
		func() ([]*errs.Error, error) {
			r, err := runLint(ctx, a.Dir, lint.Config{Generated: res.Files, Modules: m.Modules, FrameworkDir: opts.FrameworkDir})
			var coded *errs.Error
			if errors.As(err, &coded) {
				return []*errs.Error{coded}, nil
			}
			if err == nil {
				s := surface.Of(m, r.Writes)
				out.Surface = &s
				out.Notes = append(out.Notes, problem.FromErrs(a.Name, r.Notes)...)
			}
			return r.Problems, err
		},
	}
	if !opts.NoTests {
		steps = append(steps, func() ([]*errs.Error, error) {
			var server *dev.MySQLAdmin
			if m.SQLDB() {
				got, err := admin()
				if err != nil {
					return nil, err
				}
				server = got
			}
			env, drop, err := testDatabase(ctx, a.Dir, m, server, opts.Platform, &out)
			if coded := (*errs.Error)(nil); errors.As(err, &coded) {
				return []*errs.Error{coded}, nil
			}
			if err != nil {
				return nil, err
			}
			defer drop()
			return goTest(ctx, a.Dir, race, []string{EnvTestDB + "=" + env})
		})
	}
	for _, step := range steps {
		ps, err := step()
		if err != nil {
			return App{}, nil, err
		}
		if len(ps) > 0 {
			out.Problems = problem.FromErrs(a.Name, ps)
			break
		}
	}
	return out, held, nil
}

// testDatabase makes, on the server of admin, the test database of the app in dir whose
// permission list is m, when it declares sqldb and admin is not nil, with the steps aicoded dev
// would apply with the migrations that platformFor(dir) gives, and returns the DSN of its data user
// and a function that drops it. A warning about the published steps goes to out's warnings. With
// no test database, the DSN is "".
func testDatabase(ctx context.Context, dir string, m manifest.Manifest, admin *dev.MySQLAdmin, platformFor func(string) migrations.Platform,
	out *App) (string, func(), error) {
	if !m.SQLDB() || admin == nil {
		return "", func() {}, nil
	}
	var p migrations.Platform
	if platformFor != nil {
		p = platformFor(dir)
	}
	steps, warning, err := migrations.Steps(ctx, dir, m, p)
	if err != nil {
		return "", nil, err
	}
	if warning != "" {
		out.Warnings = append(out.Warnings, warning)
	}
	env := "test-" + strings.ToLower(rand.Text()[:8])
	drop := func() { _ = admin.Drop(context.WithoutCancel(ctx), m.App, env) }
	users, err := admin.Migrate(ctx, m.App, env, steps)
	if err != nil {
		drop()
		return "", nil, err
	}
	cfg := mysql.NewConfig()
	cfg.Net, cfg.Addr, cfg.User, cfg.Passwd, cfg.DBName = users.Data.Network, users.Data.Address, users.Data.User, users.Data.Password, users.Data.Database
	return cfg.FormatDSN(), drop, nil
}

// checkPins checks the pin file of the app in dir, whose permission list is m, and returns its
// E-FILE-004 problem, or nil when the file is valid or absent. A pin file that is not a regular
// file, a symbolic link included, is a problem and is never opened.
func checkPins(dir string, m manifest.Manifest) []*errs.Error {
	data, err := readRegular(dir, manifest.PinsFile, manifest.MaxPinsBytes+1)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		_, err = manifest.ReadPins(data, m.Stores())
	}
	if err == nil {
		return nil
	}
	if coded := (*errs.Error)(nil); errors.As(err, &coded) {
		return []*errs.Error{errs.At(manifest.PinsFile+":1", coded.Code, coded.Msg, coded.Fix)}
	}
	msg := "the file cannot be read: " + err.Error()
	if errors.Is(err, errNotRegular) {
		msg = "the file is not a regular file"
	}
	return []*errs.Error{errs.At(manifest.PinsFile+":1", "E-FILE-004", msg, platform.Fix("E-FILE-004"))}
}

// codedErrs returns the coded errors that err is or joins, or err itself when one of them has no
// code.
func codedErrs(err error) ([]*errs.Error, error) {
	if err == nil {
		return nil, nil
	}
	all := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		all = joined.Unwrap()
	}
	var out []*errs.Error
	for _, e := range all {
		var coded *errs.Error
		if !errors.As(e, &coded) {
			return nil, err
		}
		out = append(out, coded)
	}
	return out, nil
}

// readFile reads the file name inside dir.
func readFile(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.ReadFile(name)
}

// errNotRegular is the error of readRegular for a file that is not a regular file.
var errNotRegular = errors.New("not a regular file")

// readRegular reads at most limit bytes of the file name inside dir, which must be a regular file
// and not a symbolic link; otherwise it returns errNotRegular without opening it.
func readRegular(dir, name string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errNotRegular
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(info, opened) {
		return nil, errNotRegular
	}
	return io.ReadAll(io.LimitReader(f, limit))
}

// classesOptional is the first framework version whose permission list may leave out the classes
// of a data source.
const classesOptional = "v0.14.0"

// frameworkBefore reports whether the go.mod of the app in dir requires aicoded.dev/framework
// older than version without replacing it: the delivery pipeline checks such an app with that
// version. A go.mod that cannot be read, or that requires no framework, reports false.
func frameworkBefore(dir, version string) bool {
	data, err := readFile(dir, "go.mod")
	if err != nil {
		return false
	}
	f, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		return false
	}
	for _, r := range f.Replace {
		if r.Old.Path == lint.Framework {
			return false
		}
	}
	for _, r := range f.Require {
		if r.Mod.Path == lint.Framework {
			return semver.Compare(r.Mod.Version, version) < 0
		}
	}
	return false
}
