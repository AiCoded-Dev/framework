package generate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

// Options says how Run generates an app.
type Options struct {
	// Workspace maps the name of every app of the workspace to its folder. With nil, the
	// workspace is the apps in the folders directly next to dir, and two of them with one name
	// that hold a snapshot of this app are E-DEV-010.
	Workspace map[string]string
	// Frozen writes nothing; every generated file that would change is an E-CHK-001 problem.
	Frozen bool
	// Module is the import path of dir, for an app that lies inside an enclosing module and has
	// no go.mod of its own. With "", the go.mod in dir names it.
	Module string
}

// Result is what Run changed and what it warns about.
type Result struct {
	// Changed lists the generated files written, or with Frozen the ones that differ,
	// relative to the app folder, slash-separated and sorted. Removed files are included.
	Changed []string
	// Files lists every file the generator owns in the app: the generated Go and TypeScript
	// files, the built assets and the snapshot of the functions the app serves, relative to the
	// app folder, slash-separated and sorted. Every other file of the app is hand-written.
	Files []string
	// Warnings are the esbuild warnings, the pages that visitor="optional" keeps out of every
	// cache, and what is left in errorpage/ of an app without an error page, each
	// "<file>:<line>: <text>".
	Warnings []string
	// Routes lists every page and layout of the app, sorted by URL pattern.
	Routes []RouteInfo
	// ErrorPage tells whether the app has an error page of its own, in errorpage/. It is none of
	// the Routes.
	ErrorPage bool
}

// Run generates the app in dir as Generate describes. Before it writes anything, it checks the
// new schema of the app's functions against every snapshot of them held by another app of the
// workspace, and refuses a change that breaks one with E-RPC-013.
func Run(dir string, opts Options) (Result, error) {
	app, err := loadApp(dir, opts.Module)
	if err != nil {
		return Result{}, err
	}
	g := newGen(app)
	res, err := g.run(opts)
	res.Warnings = append(g.assets.warnings, g.warnings...)
	return res, err
}

// Manifest returns the permission list of the app in dir with the sections Run would write,
// checked as Run checks it, without building or writing anything.
func Manifest(dir string) (manifest.Manifest, error) {
	app, err := loadApp(dir, "")
	if err != nil {
		return manifest.Manifest{}, err
	}
	g := newGen(app)
	routes, _, err := g.discover()
	if err != nil {
		return manifest.Manifest{}, err
	}
	if err := g.plan(routes); err != nil {
		return manifest.Manifest{}, err
	}
	path := filepath.Join(g.app.Dir, manifest.FileName)
	if g.manifest == nil {
		return manifest.Load(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return manifest.Manifest{}, err
	}
	return g.parsePlanned(path, data)
}

func (g *gen) run(opts Options) (Result, error) {
	routes, pages, err := g.discover()
	if err != nil {
		return Result{}, err
	}
	if pages {
		if err := g.build(routes); err != nil {
			return Result{}, err
		}
	}
	if g.errorPage == nil {
		g.dropErrorPage()
	}
	for _, r := range routes {
		if a := r.Template.Access(); a != nil && a.VisitorOptional {
			g.warnings = append(g.warnings, fmt.Sprintf(`%s:%d: visitor="optional" keeps this page out of every cache`, templateFile(r.Path), a.Line))
		}
	}
	if err := g.plan(routes); err != nil {
		return Result{}, err
	}
	if err := g.compatible(opts.Workspace); err != nil {
		return Result{}, err
	}
	changes, err := g.changes()
	if err != nil {
		return Result{}, err
	}
	res := Result{Changed: slices.Sorted(maps.Keys(changes)), Files: g.owned(), Routes: inventory(routes, g.sitemap != ""), ErrorPage: g.errorPage != nil}
	if opts.Frozen {
		var d Diagnostics
		for _, rel := range res.Changed {
			d = append(d, errs.At(rel+":1", "E-CHK-001", rel+" "+changes[rel],
				"run aicoded generate in "+g.app.Dir+" and keep the result; never edit generated files by hand"))
		}
		return res, d.Err()
	}
	if err := g.write(); err != nil {
		return Result{}, err
	}
	return res, nil
}

// discover returns the routes of the app's pages, and whether it has a pages folder. With one, it
// keeps the app's error page in g.errorPage and the place of the root page's Sitemap method in
// g.sitemap.
func (g *gen) discover() ([]*Route, bool, error) {
	if _, err := os.Stat(filepath.Join(g.app.Dir, "pages")); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	routes, err := discover(g.app, g.assets.image)
	var diags Diagnostics
	if err != nil && !errors.As(err, &diags) {
		return nil, true, err
	}
	found := err == nil
	page, problems, err := discoverErrorPage(g.app, g.assets.image)
	if err != nil {
		return nil, true, err
	}
	g.errorPage = page
	diags = append(diags, problems...)
	if found {
		at, problems, err := findSitemap(g.app, routes)
		if err != nil {
			return nil, true, err
		}
		g.sitemap = at
		diags = append(diags, problems...)
	}
	return routes, true, diags.Err()
}

// plan generates the code for the functions the app serves and calls, and the sections of its
// permission list.
func (g *gen) plan(routes []*Route) error {
	serves, err := g.callee()
	if err != nil {
		return err
	}
	calls, err := g.callers()
	if err != nil {
		return err
	}
	return g.sections(routes, manifest.Services{Calls: calls, Serves: serves})
}

// owned returns the files the generator owns in the app, as Result.Files lists them.
func (g *gen) owned() []string {
	files := slices.Collect(maps.Keys(g.files))
	for rel := range g.assets.files {
		files = append(files, path.Join("pages", assetsDir, rel))
	}
	if g.schema != nil {
		files = append(files, snapshotFile)
	}
	slices.Sort(files)
	return files
}

// changes returns what write would change, by path relative to the app: a file it writes that
// holds other content "is out of date", one that is not there "is missing", and one it removes
// "should not exist". It only reads the app's folder.
func (g *gen) changes() (map[string]string, error) {
	root, err := os.OpenRoot(g.app.Dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	out := map[string]string{}
	want := maps.Clone(g.files)
	maps.Copy(want, g.snapshots)
	if g.manifest != nil {
		want[manifestFile] = g.manifest
	}
	var gone []string
	assetsPath := path.Join("pages", assetsDir)
	st, err := root.Lstat(filepath.FromSlash(assetsPath))
	switch {
	case err == nil && st.IsDir():
		err = fs.WalkDir(root.FS(), assetsPath, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if _, ok := g.assets.files[strings.TrimPrefix(p, assetsPath+"/")]; !ok {
				gone = append(gone, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		for rel, data := range g.assets.files {
			want[path.Join(assetsPath, rel)] = data
		}
	case err == nil:
		gone = append(gone, assetsPath)
		for rel := range g.assets.files {
			out[path.Join(assetsPath, rel)] = "is missing"
		}
	case errors.Is(err, fs.ErrNotExist):
		for rel := range g.assets.files {
			out[path.Join(assetsPath, rel)] = "is missing"
		}
	default:
		return nil, err
	}
	if _, err := root.Stat("pages"); err == nil {
		err = fs.WalkDir(root.FS(), "pages", func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && p == assetsPath:
				return fs.SkipDir
			case d.IsDir() || !generatedNames[d.Name()]:
				return nil
			}
			if _, ok := g.files[p]; !ok {
				gone = append(gone, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	for rel, data := range want {
		state, err := compare(root, rel, data)
		if err != nil {
			return nil, err
		}
		if state != "" {
			out[rel] = state
		}
	}
	for rel := range g.stubs {
		if _, err := root.Lstat(filepath.FromSlash(rel)); errors.Is(err, fs.ErrNotExist) {
			out[rel] = "is missing"
		} else if err != nil {
			return nil, err
		}
	}
	for _, rel := range append(gone, g.stale...) {
		if _, err := root.Lstat(filepath.FromSlash(rel)); err == nil {
			out[rel] = "should not exist"
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return out, nil
}

// compare returns how the file at rel in root differs from data: "" when it holds data, "is
// missing" when nothing is there, and "is out of date" otherwise.
func compare(root *os.Root, rel string, data []byte) (string, error) {
	name := filepath.FromSlash(rel)
	st, err := root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "is missing", nil
	case err != nil:
		return "", err
	case !st.Mode().IsRegular():
		return "is out of date", nil
	}
	have, err := root.ReadFile(name)
	if err != nil {
		return "", err
	}
	if bytes.Equal(have, data) {
		return "", nil
	}
	return "is out of date", nil
}
