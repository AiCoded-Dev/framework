package check

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/dev"
	"aicoded.dev/framework/cmd/aicoded/internal/generate"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/cmd/aicoded/internal/problem"
	"aicoded.dev/framework/cmd/aicoded/internal/surface"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/testmysql"
	"aicoded.dev/framework/lint"
	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/sqldb/sqltest"
)

func requireGo(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not in PATH")
	}
}

func write(t *testing.T, path, data string) {
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))
}

func read(t *testing.T, path string) string {
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

// checkout returns this framework checkout, which the apps of these tests replace the framework
// with.
func checkout(t *testing.T) string {
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	require.NoError(t, err)
	return dir
}

// tempRoot returns a temp folder for apps, with the symbolic links in its path resolved.
func tempRoot(t *testing.T) string {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	return root
}

// hello copies the hello app of the dev runner's tests into root/name, as copyApp does.
func hello(t *testing.T, root, name string) string {
	return copyApp(t, filepath.Join("..", "dev", "testdata", "hello"), root, name)
}

// pagesApp copies the one-page app testdata/shop into root/name, as copyApp does.
func pagesApp(t *testing.T, root, name string) string {
	return copyApp(t, filepath.Join("testdata", "shop"), root, name)
}

// copyApp copies the app in the folder src into root/name under the name name, with its replace
// directive pointing at this checkout, and returns its folder.
func copyApp(t *testing.T, src, root, name string) string {
	dir := filepath.Join(root, name)
	require.NoError(t, os.CopyFS(dir, os.DirFS(src)))
	gomod := filepath.Join(dir, "go.mod")
	write(t, gomod, strings.Replace(read(t, gomod), "=> ../../../../../..", "=> "+checkout(t), 1))
	yaml := filepath.Join(dir, "aicoded.yaml")
	write(t, yaml, regexp.MustCompile(`(?m)^app: .*$`).ReplaceAllLiteralString(read(t, yaml), "app: "+name))
	return dir
}

// calc writes an app named name into root/name, without the framework, whose one test fails
// when fails is set, and returns its folder.
func calc(t *testing.T, root, name string, fails bool) string {
	dir := filepath.Join(root, name)
	sum := "4"
	if fails {
		sum = "5"
	}
	write(t, filepath.Join(dir, "aicoded.yaml"), "app: "+name+"\naudience: {internal: [everyone]}\n"+
		"# access is written by aicoded generate from <ssr:access>; do not edit it\naccess: {}\n")
	write(t, filepath.Join(dir, "go.mod"), "module "+name+"\n\ngo 1.26.0\n")
	write(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
	write(t, filepath.Join(dir, "calc", "calc.go"), "// Package calc adds.\npackage calc\n\n// Add returns a plus b.\nfunc Add(a, b int) int { return a + b }\n")
	write(t, filepath.Join(dir, "calc", "calc_test.go"), `package calc

import "testing"

func TestAdd(t *testing.T) {
	if Add(2, 2) != `+sum+` {
		t.Error("wrong sum")
	}
}
`)
	return dir
}

// record makes the steps of a check, and the probe of -race, note the app folder they run in.
func record(t *testing.T) *[]string {
	var ran []string
	pre, probe, build, vet, analyze, test := precheck, probeRace, goBuild, goVet, runLint, goTest
	t.Cleanup(func() { precheck, probeRace, goBuild, goVet, runLint, goTest = pre, probe, build, vet, analyze, test })
	precheck = func(ctx context.Context, dir string) ([]*errs.Error, error) {
		ran = append(ran, "precheck "+filepath.Base(dir))
		return pre(ctx, dir)
	}
	probeRace = func(ctx context.Context, dir string) (bool, string, error) {
		ran = append(ran, "race "+filepath.Base(dir))
		return probe(ctx, dir)
	}
	goBuild = func(ctx context.Context, dir string) ([]*errs.Error, error) {
		ran = append(ran, "build "+filepath.Base(dir))
		return build(ctx, dir)
	}
	goVet = func(ctx context.Context, dir string) ([]*errs.Error, error) {
		ran = append(ran, "vet "+filepath.Base(dir))
		return vet(ctx, dir)
	}
	runLint = func(ctx context.Context, dir string, cfg lint.Config) (lint.Result, error) {
		ran = append(ran, "lint "+filepath.Base(dir))
		return analyze(ctx, dir, cfg)
	}
	goTest = func(ctx context.Context, dir string, race bool, env []string) ([]*errs.Error, error) {
		ran = append(ran, "test "+filepath.Base(dir))
		return test(ctx, dir, race, env)
	}
	return &ran
}

// brief is the part of a problem the tests compare.
type brief struct{ App, Code, Pos string }

func briefs(ps []problem.Problem) []brief {
	var out []brief
	for _, p := range ps {
		out = append(out, brief{p.App, p.Code, p.Pos})
	}
	return out
}

func TestCheckOK(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pagesApp(t, root, "shop")
	stale := filepath.Join(dir, "services", "billing", "client_gen.go")
	write(t, stale, "package billing\n")
	ran := record(t)

	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.True(t, r.OK())
	assert.Equal(t, []App{{Name: "shop", Dir: dir, Changed: []string{"services/billing/client_gen.go"},
		Surface: &surface.Surface{Size: 1, EntryPoints: 1}}}, r.Apps, "one page")
	assert.Equal(t, []string{"precheck shop", "race shop", "build shop", "vet shop", "lint shop", "test shop"}, *ran)
	assert.NoFileExists(t, stale)
}

func TestCheckLint(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	hello(t, root, "hello")
	ran := record(t)

	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.Equal(t, []brief{
		{"hello", "E-LINT-001", "main.go:9"},
		{"hello", "E-LINT-009", "main.go:20"},
		{"hello", "E-LINT-004", "main.go:30"},
		{"hello", "E-LINT-009", "main.go:37"},
		{"hello", "E-LINT-009", "main.go:47"},
		{"hello", "E-LINT-009", "main.go:53"},
		{"hello", "E-LINT-009", "main.go:66"},
		{"hello", "E-LINT-008", "main.go:70"},
		{"hello", "E-LINT-008", "main.go:72"},
	}, briefs(r.Apps[0].Problems), "os, a raw mux as the handler, the parts of net/http that serve, and the secret it leaks")
	assert.Equal(t, `app code may not import "os"`, r.Apps[0].Problems[0].Message)
	assert.Equal(t, "app code may not use http.NewServeMux", r.Apps[0].Problems[1].Message)
	assert.Equal(t, "a secret reaches telemetry.Span.SetAttr", r.Apps[0].Problems[7].Message)
	assert.Equal(t, []string{"precheck hello", "race hello", "build hello", "vet hello", "lint hello"}, *ran, "the tests do not run")
}

func TestCheckLintTemplate(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pagesApp(t, root, "shop")
	write(t, filepath.Join(dir, "pages", "store.go"), "package pages\n\nimport \"database/sql\"\n\n// Store holds the database.\ntype Store struct{ DB *sql.DB }\n")
	write(t, filepath.Join(dir, "pages", "index.html"), `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<ssr:access role="*"/>
<ssr:var name="store" type="Store"/>
<ssr:var name="q" type="string"/>
<title>Shop</title>
</head>
<body>
<p>{{ store.DB.QueryRow('SELECT ' + q).Err() }}</p>
<p>{{ store.DB.Driver() }}</p>
</body>
</html>
`)

	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	require.Equal(t, []brief{
		{"shop", "E-LINT-007", "pages/index.html:11"},
		{"shop", "E-LINT-006", "pages/index.html:12"},
	}, briefs(r.Apps[0].Problems), "the code of the template's expressions, at their lines")
	assert.Equal(t, "the SQL passed to sql.DB.QueryRow is not a constant", r.Apps[0].Problems[0].Message)
}

func TestCheckLintErrorPage(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pagesApp(t, root, "shop")
	write(t, filepath.Join(dir, "errorpage", "index.html"), "<!doctype html><html><body><p>{{ failure.Message }}</p></body></html>")
	write(t, filepath.Join(dir, "errorpage", "dataprovider.go"), `package errorpage

import (
	"context"
	"os/exec"

	_ "aicoded.dev/framework/secrets"
	"aicoded.dev/framework/web"
)

// DP provides the data of the error page.
type DP struct{}

// NewDP returns the error page's data provider.
func NewDP() *DP { return &DP{} }

// Data runs a command.
func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.Failure, _ *RouteData) error {
	return exec.CommandContext(ctx, "true").Run()
}
`)

	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.Contains(t, r.Apps[0].Changed, "errorpage/route_gen.go")
	assert.Equal(t, []brief{
		{"shop", "E-LINT-001", "errorpage/dataprovider.go:5"},
		{"shop", "E-LINT-015", "errorpage/dataprovider.go:7"},
	}, briefs(r.Apps[0].Problems), "and nothing in the generated file")
}

func TestCheckLintTemplateLogs(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pagesApp(t, root, "shop")
	write(t, filepath.Join(dir, "pages", "find", "logger.go"), "package find\n\nimport \"log/slog\"\n\n// Logger is the logger of the page.\ntype Logger = slog.Logger\n")
	write(t, filepath.Join(dir, "pages", "find", "index.html"), `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<ssr:access role="*"/>
<ssr:var name="log" type="*Logger"/>
<title>Find</title>
</head>
<body>
<ssr:form name="find">
<ssr:input name="q" type="text"/>
<p>{{ log.With('q', form.Q.GetValue()) }}</p>
</ssr:form>
</body>
</html>
`)

	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	require.Equal(t, []brief{{"shop", "E-LINT-008", "pages/find/index.html:12"}}, briefs(r.Apps[0].Problems),
		"the template's expression logs a form value")
	assert.Equal(t, "a form value reaches slog.Logger.With", r.Apps[0].Problems[0].Message)
}

// The analyzers know Sitemap as a hook: logging the request's query there is refused as in Data.
func TestCheckLintSitemap(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pagesApp(t, root, "shop")
	write(t, filepath.Join(dir, "aicoded.yaml"), "app: shop\naudience: {public: true}\naccess: {/: {public: true}}\n")
	write(t, filepath.Join(dir, "pages", "index.html"), strings.Replace(read(t, filepath.Join(dir, "pages", "index.html")), `role="*"`, `role="public"`, 1))
	write(t, filepath.Join(dir, "pages", "dataprovider.go"), `package pages

import (
	"context"
	"log/slog"

	"aicoded.dev/framework/web"
)

var _ RouteDataProvider = &DP{}

// DP provides the data of this page.
type DP struct{}

// NewDP returns the page's data provider.
func NewDP() *DP { return &DP{} }

// Data logs the query.
func (p *DP) Data(ctx context.Context, r *web.Request, w web.ResponseWriter, data *RouteData) error {
	slog.InfoContext(ctx, "page", "query", r.URL.Query())
	return nil
}

// Sitemap logs the query.
func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error) {
	slog.InfoContext(ctx, "sitemap", "query", r.URL.Query())
	return nil, nil
}
`)

	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	require.Equal(t, []brief{
		{"shop", "E-LINT-008", "pages/dataprovider.go:20"},
		{"shop", "E-LINT-008", "pages/dataprovider.go:26"},
	}, briefs(r.Apps[0].Problems))
	assert.Equal(t, "the request reaches slog.InfoContext", r.Apps[0].Problems[1].Message)
}

func TestCheckLintCannotRun(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	pagesApp(t, root, "shop")
	analyze := runLint
	t.Cleanup(func() { runLint = analyze })
	runLint = func(context.Context, string, lint.Config) (lint.Result, error) {
		return lint.Result{}, errs.New("E-CHK-007", "aicoded was built with go1.25.8, and the go command is go1.26.8", "fix")
	}
	ran := record(t)

	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err)
	assert.False(t, r.OK(), "an app that lint cannot read does not pass")
	assert.Equal(t, []brief{{"shop", "E-CHK-007", ""}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, []string{"precheck shop", "race shop", "build shop", "vet shop", "lint shop"}, *ran, "the tests do not run")
}

func TestCheckLintLoadError(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	pagesApp(t, root, "shop")
	analyze := runLint
	t.Cleanup(func() { runLint = analyze })
	runLint = func(context.Context, string, lint.Config) (lint.Result, error) {
		return lint.Result{}, errors.New("lint cannot load package shop/pages: pages/x.go:3:9: undefined: y")
	}
	ran := record(t)

	_, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.EqualError(t, err, "lint cannot load package shop/pages: pages/x.go:3:9: undefined: y", "an uncoded lint error stops the whole check")
	assert.Equal(t, []string{"precheck shop", "race shop", "build shop", "vet shop", "lint shop"}, *ran)
}

func TestCheckLintGetsModules(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	yaml := filepath.Join(pagesApp(t, root, "shop"), "aicoded.yaml")
	write(t, yaml, strings.Replace(read(t, yaml), "app: shop\n", "app: shop\nmodules: [golang.org/x/text]\n", 1))
	analyze := runLint
	t.Cleanup(func() { runLint = analyze })
	var got lint.Config
	runLint = func(_ context.Context, _ string, cfg lint.Config) (lint.Result, error) {
		got = cfg
		return lint.Result{}, nil
	}

	r, err := Run(t.Context(), root, Options{FrameworkDir: "/fw"})
	require.NoError(t, err)
	assert.True(t, r.OK())
	assert.Equal(t, []string{"golang.org/x/text"}, got.Modules, "the modules: of the permission list")
	assert.Contains(t, got.Generated, "pages/route_gen.go")
	assert.Equal(t, "/fw", got.FrameworkDir)
}

func TestCheckReplace(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	pagesApp(t, root, "shop")
	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err)
	assert.Equal(t, []brief{{"shop", "E-LINT-011", "go.mod:13"}}, briefs(r.Apps[0].Problems), "an aicoded not installed from a checkout accepts no replace")

	r, err = Run(t.Context(), root, Options{FrameworkDir: t.TempDir()})
	require.NoError(t, err)
	assert.Equal(t, []brief{{"shop", "E-LINT-011", "go.mod:13"}}, briefs(r.Apps[0].Problems), "nor one to a checkout other than its own")
}

func TestCheckFrozenDrift(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := filepath.Join(root, "shop")
	write(t, filepath.Join(dir, "aicoded.yaml"), "app: shop\naudience: {internal: [everyone]}\n")
	write(t, filepath.Join(dir, "go.mod"), "module shop\n\ngo 1.26.0\n")
	write(t, filepath.Join(dir, "pages", "index.html"), `<!doctype html><html><head><ssr:access role="*"/><title>Shop</title></head><body></body></html>`)
	require.NoError(t, generate.Generate(dir))
	route := filepath.Join(dir, "pages", "route_gen.go")
	edited := read(t, route) + "// edited\n"
	write(t, route, edited)
	ran := record(t)

	r, err := Run(t.Context(), root, Options{Frozen: true})
	require.NoError(t, err)
	assert.False(t, r.OK())
	require.Len(t, r.Apps, 1)
	assert.Equal(t, []string{"pages/route_gen.go"}, r.Apps[0].Changed)
	assert.Equal(t, []brief{{"shop", "E-CHK-001", "pages/route_gen.go:1"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, "pages/route_gen.go is out of date", r.Apps[0].Problems[0].Message)
	assert.Equal(t, []string{"precheck shop", "race shop"}, *ran, "nothing is built after generate fails")
	assert.Equal(t, edited, read(t, route), "a frozen check writes nothing")
}

// visitorSite copies the one-page app testdata/shop into root/name as someone turns it into a site
// with visitor login by hand: a public page, a visitors' page, and a permission list with no access
// section yet, with extra at its end.
func visitorSite(t *testing.T, root, name, extra string) string {
	dir := pagesApp(t, root, name)
	write(t, filepath.Join(dir, "aicoded.yaml"), "app: "+name+"\naudience: {public: true}\nvisitors: {login: aicoded}\n"+extra)
	page := filepath.Join(dir, "pages", "index.html")
	write(t, page, strings.Replace(read(t, page), `role="*"`, `role="public"`, 1))
	write(t, filepath.Join(dir, "pages", "my", "index.html"), `<!doctype html><html lang="en"><head><ssr:access role="visitor"/><title>My</title></head><body></body></html>`)
	return dir
}

// breakPage makes the template of the visitors' page of the visitorSite in dir one that does not parse.
func breakPage(t *testing.T, dir string) {
	page := filepath.Join(dir, "pages", "my", "index.html")
	write(t, page, strings.Replace(read(t, page), "<body>", "<body>{{ 1 + }}", 1))
}

func TestCheckGeneratesFirst(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := visitorSite(t, root, "site", "")

	r, err := Run(t.Context(), root, Options{NoTests: true, FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.True(t, r.OK(), "%v", r.Apps[0].Problems)
	assert.Contains(t, r.Apps[0].Changed, "aicoded.yaml")
	m, err := manifest.Load(filepath.Join(dir, "aicoded.yaml"))
	require.NoError(t, err)
	assert.Equal(t, map[string]manifest.Access{"/": {Public: true}, "/my": {Visitor: manifest.VisitorRequired}}, m.Access)
}

func TestCheckRefusesList(t *testing.T) {
	requireGo(t)
	for extra, want := range map[string]brief{
		"colour: red\n":      {"site", "E-MAN-014", ":4"},
		"size: XL\n":         {"site", "E-MAN-020", ":4"},
		"settings: [\n":      {"site", "E-MAN-003", ":4"},
		"settings: {a: b}\n": {"site", "E-MAN-003", ":4"},
	} {
		for _, broken := range []bool{false, true} {
			root := tempRoot(t)
			dir := visitorSite(t, root, "site", extra)
			if broken {
				breakPage(t, dir)
			}
			want := want
			want.Pos = filepath.Join(dir, "aicoded.yaml") + want.Pos
			_, err := Run(t.Context(), root, Options{NoTests: true})
			assert.Equal(t, []brief{want}, briefs(problem.From("site", err)), "%s broken template: %v", extra, broken)
		}
	}
}

func TestCheckBrokenTemplateIsTheAppsProblem(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	calc(t, root, "calc", false)
	breakPage(t, visitorSite(t, root, "site", ""))

	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	require.Len(t, r.Apps, 2)
	assert.Empty(t, r.Apps[0].Problems, "the other app is checked")
	require.Len(t, r.Apps[1].Problems, 1)
	assert.Regexp(t, "^E-GEN-", r.Apps[1].Problems[0].Code)
	assert.Equal(t, "pages/my/index.html:1", r.Apps[1].Problems[0].Pos)
}

func TestCheckFrozenBeforeGenerate(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	yaml := filepath.Join(visitorSite(t, root, "site", ""), "aicoded.yaml")
	before := read(t, yaml)

	r, err := Run(t.Context(), root, Options{Frozen: true, NoTests: true})
	require.NoError(t, err)
	assert.Contains(t, briefs(r.Apps[0].Problems), brief{"site", "E-CHK-001", "aicoded.yaml:1"})
	for _, p := range r.Apps[0].Problems {
		assert.Equal(t, "E-CHK-001", p.Code)
	}
	assert.Equal(t, before, read(t, yaml), "a frozen check writes nothing")
}

func TestCheckStopsAfterBuildFailure(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := calc(t, root, "calc", true)
	write(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {\n\tundefined()\n}\n")
	ran := record(t)

	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err)
	assert.Equal(t, []brief{{"calc", "E-CHK-002", "main.go:4"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, []string{"precheck calc", "race calc", "build calc"}, *ran, "vet and the tests do not run")
}

func TestCheckNamesFrameworkPackage(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pagesApp(t, root, "shop")
	write(t, filepath.Join(dir, "pages", "fields.go"), "package pages\n\nimport \"aicoded.dev/framework/form\"\n\nvar _ form.Textarea\n")

	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	require.Equal(t, []brief{{"shop", "E-CHK-002", "pages/fields.go:3"}}, briefs(r.Apps[0].Problems), "the import's line")
	p := r.Apps[0].Problems[0]
	assert.Contains(t, p.Message, "\nthe framework has no package aicoded.dev/framework/form; its form package is aicoded.dev/framework/web/form")
	assert.Equal(t, `import "aicoded.dev/framework/web/form" instead`, p.Fix)
}

func TestCheckTestFailure(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	calc(t, root, "calc", true)
	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err)
	assert.Equal(t, []brief{{"calc", "E-CHK-004", "calc/calc_test.go:7"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, "TestAdd failed: calc_test.go:7: wrong sum", r.Apps[0].Problems[0].Message)
}

func TestCheckOneApp(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	calc(t, root, "adder", true)
	summer := calc(t, root, "summer", false)

	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err)
	require.Len(t, r.Apps, 2, "every app is checked")
	assert.Equal(t, []brief{{"adder", "E-CHK-004", "calc/calc_test.go:7"}}, briefs(r.Apps[0].Problems))
	assert.Empty(t, r.Apps[1].Problems)

	r, err = Run(t.Context(), root, Options{App: "summer"})
	require.NoError(t, err)
	assert.Equal(t, []App{{Name: "summer", Dir: summer, Surface: &surface.Surface{}}}, r.Apps)

	_, err = Run(t.Context(), root, Options{App: "ledger"})
	assert.Equal(t, "E-DEV-014", errs.Code(err))
}

func TestCheckRaceNote(t *testing.T) {
	requireGo(t)
	t.Setenv("CGO_ENABLED", "0")
	root := tempRoot(t)
	calc(t, root, "calc", false)
	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err)
	assert.False(t, r.Race)
	assert.Equal(t, []string{"tests ran without -race: cgo is off; the delivery pipeline will run them with -race"}, r.Notes)
}

func TestCheckNoTests(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	calc(t, root, "calc", true)
	ran := record(t)

	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	assert.True(t, r.OK(), "the failing test does not run")
	assert.Equal(t, []string{"precheck calc", "build calc", "vet calc", "lint calc"}, *ran, "neither -race is probed nor the tests run")
	assert.False(t, r.Race)
	assert.Empty(t, r.Notes)
	b, err := json.Marshal(r)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"no_tests":true`)
}

func TestCheckPrecheckFirst(t *testing.T) {
	requireGo(t)
	t.Setenv("GOTOOLCHAIN", "auto")
	t.Setenv("GOPROXY", "off")
	root := tempRoot(t)
	adder := calc(t, root, "adder", false)
	write(t, filepath.Join(adder, "go.mod"), "module adder\n\ngo 9.99\n")
	calc(t, root, "summer", false)
	ran := record(t)

	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err, "a first app whose go env fails does not stop the check")
	assert.Equal(t, []brief{{"adder", "E-LINT-011", "GOFLAGS"}}, briefs(r.Apps[0].Problems))
	assert.Regexp(t, "^lint cannot read GOFLAGS with go env: go: [^\n]+$", r.Apps[0].Problems[0].Message, "the first line of what go env printed")
	assert.Empty(t, r.Apps[1].Problems)
	assert.Equal(t, []string{"precheck adder", "precheck summer", "race summer", "build summer", "vet summer", "lint summer", "test summer"}, *ran,
		"no other go command runs for an app that the precheck refuses, and -race is probed in summer")
	for _, n := range r.Notes {
		assert.NotContains(t, n, "go env failed")
	}
}

func TestCheckPrecheckBeforeBuild(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	pagesApp(t, root, "shop")
	ran := record(t)
	marker := filepath.Join(t.TempDir(), "ran")
	tool := filepath.Join(t.TempDir(), "tool")
	write(t, tool, "#!/bin/sh\ntouch "+marker+"\nexec \"$@\"\n")
	require.NoError(t, os.Chmod(tool, 0o700))
	t.Setenv("GOFLAGS", "-toolexec="+tool)

	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.Equal(t, []brief{{"shop", "E-LINT-011", "GOFLAGS"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, []string{"precheck shop"}, *ran)
	assert.Empty(t, r.Notes, "-race is not probed when no app passes the precheck")
	assert.NoFileExists(t, marker, "the tool that GOFLAGS names never runs")
}

const (
	invoiceSnapshot = `{
  "app": "billing",
  "methods": {
    "GetInvoice": {"in": "InvoiceID", "out": "Invoice"}
  },
  "types": {
    "Invoice": {"fields": {"ID": {"number": 1, "type": "int64"}, "Total": {"number": 2, "type": "int64"}}},
    "InvoiceID": {"fields": {"ID": {"number": 1, "type": "int64"}}}
  }
}
`
	retiredTotal = `{
  "app": "billing",
  "methods": {"GetInvoice": {"in": "InvoiceID", "out": "Invoice"}},
  "types": {
    "Invoice": {"fields": {"ID": {"number": 1, "type": "int64"}}, "retired": [2]},
    "InvoiceID": {"fields": {"ID": {"number": 1, "type": "int64"}}}
  }
}
`
	ledgerSnapshot = `{"app": "ledger", "methods": {"Post": {"in": "Entry", "out": "Entry"}}, "types": {"Entry": {"fields": {"ID": {"number": 1, "type": "int64"}}}}}`
)

func TestCheckHeldSnapshots(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	shop := pagesApp(t, root, "shop")
	calc(t, root, "billing", false)
	write(t, filepath.Join(shop, ".aicoded", "services", "ledger.json"), ledgerSnapshot)

	r, err := Run(t.Context(), root, Options{App: "shop", FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.True(t, r.OK())
	assert.Contains(t, r.Notes, "shop holds a snapshot of ledger, which is not in this workspace")

	held := filepath.Join(shop, ".aicoded", "services", "billing.json")
	write(t, held, invoiceSnapshot)
	write(t, filepath.Join(root, "billing", ".aicoded", "rpc.json"), retiredTotal)
	ran := record(t)
	r, err = Run(t.Context(), root, Options{App: "shop", FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.Equal(t, []brief{{"shop", "E-RPC-013", held + ":4"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, []string{"precheck shop", "race shop"}, *ran, "nothing is built with a broken held snapshot")
}

// withDraft declares sqldb in the permission list of the app in dir, and writes text as its draft
// unless text is "".
func withDraft(t *testing.T, dir, text string) {
	yaml := filepath.Join(dir, "aicoded.yaml")
	write(t, yaml, read(t, yaml)+"data:\n  - source: sqldb\n")
	if text != "" {
		write(t, filepath.Join(dir, ".aicoded", "migration.sql"), text)
	}
}

func TestCheckDraft(t *testing.T) {
	requireGo(t)
	ran := record(t)
	for name, c := range map[string]struct {
		text string
		want brief
	}{
		"not destructive":    {"CREATE TABLE a (x INT);\nDROP DATABASE b;\n", brief{"calc", "E-MIG-002", ".aicoded/migration.sql:2"}},
		"executable comment": {"/*!50000 CREATE TABLE a (x INT) */;", brief{"calc", "E-MIG-002", ".aicoded/migration.sql:1"}},
		"over 64 KiB":        {"-- " + strings.Repeat("x", 64<<10), brief{"calc", "E-MIG-001", ".aicoded/migration.sql"}},
	} {
		root := tempRoot(t)
		withDraft(t, calc(t, root, "calc", false), c.text)
		*ran = nil
		r, err := Run(t.Context(), root, Options{})
		require.NoError(t, err)
		assert.Equal(t, []brief{c.want}, briefs(r.Apps[0].Problems), name)
		assert.Equal(t, []string{"precheck calc", "race calc"}, *ran, "nothing is built after the draft fails: %s", name)
	}
}

func TestCheckDestructiveDraft(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	withDraft(t, calc(t, root, "calc", false), "CREATE TABLE a (x INT, y INT);\n\nALTER TABLE a DROP COLUMN y;\n")
	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err)
	assert.True(t, r.OK(), "a destructive statement is a note")
	assert.Equal(t, []brief{{"calc", "E-MIG-003", ".aicoded/migration.sql:3"}}, briefs(r.Apps[0].Notes))
}

func TestCheckDraftWithoutDatabase(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	write(t, filepath.Join(calc(t, root, "calc", false), ".aicoded", "migration.sql"), "CREATE TABLE a (x INT);")
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	assert.Equal(t, []brief{{"calc", "E-MIG-006", ".aicoded/migration.sql"}}, briefs(r.Apps[0].Problems))
}

func TestCheckCleanDraft(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	withDraft(t, calc(t, root, "drafted", false), "CREATE TABLE a (x INT);\n")
	withDraft(t, calc(t, root, "plain", false), "")
	r, err := Run(t.Context(), root, Options{})
	require.NoError(t, err)
	assert.True(t, r.OK(), "a clean draft and no draft pass")
}

func TestCheckNotes(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pagesApp(t, root, "shop")
	write(t, filepath.Join(dir, "mail", "mail.go"), `// Package mail mails the first user's name.
package mail

import (
	"context"
	"database/sql"

	"aicoded.dev/framework/mailer"
)

// Mail mails the first user's name.
func Mail(ctx context.Context, db *sql.DB) error {
	var name string
	if err := db.QueryRowContext(ctx, "SELECT name FROM users LIMIT 1").Scan(&name); err != nil {
		return err
	}
	_, err := mailer.Send(ctx, mailer.Message{IdempotencyKey: "first", Text: name})
	return err
}
`)
	r, err := Run(t.Context(), root, Options{NoTests: true, FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.True(t, r.OK(), "a note does not fail the app")
	assert.Equal(t, []brief{{"shop", "E-DATA-001", "mail/mail.go:17"}}, briefs(r.Apps[0].Notes))
	b, err := json.Marshal(r)
	require.NoError(t, err)
	assert.Contains(t, string(b), `"notes":[{"app":"shop","code":"E-DATA-001","pos":"mail/mail.go:17","message":"the app's database reaches mail","fix":`)
}

func TestCheckClassNotes(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := calc(t, root, "calc", false)
	yaml := filepath.Join(dir, "aicoded.yaml")
	write(t, yaml, read(t, yaml)+"data:\n  - source: sqldb\n    classes: [internal]\n")
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	assert.True(t, r.OK(), "a note does not fail the app")
	assert.Equal(t, []brief{{"calc", "E-MAN-026", yaml + ":6"}}, briefs(r.Apps[0].Notes))
}

func TestCheckNotesKeys(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pagesApp(t, root, "shop")
	page, yaml := filepath.Join(dir, "pages", "index.html"), filepath.Join(dir, "aicoded.yaml")
	write(t, page, strings.Replace(read(t, page), `role="*"`, `role="visitor"`, 1))
	base := strings.Replace(read(t, yaml), `require: ["*"]`, "visitor: required", 1)
	for login, want := range map[string][]brief{"[google]": {{"shop", "E-REL-052", yaml + ":5"}}, "aicoded": nil} {
		write(t, yaml, strings.Replace(base, "internal: [everyone]", "public: true\nvisitors:\n  login: "+login, 1))
		r, err := Run(t.Context(), root, Options{NoTests: true, FrameworkDir: checkout(t)})
		require.NoError(t, err)
		require.True(t, r.OK(), "%s: %v", login, r.Apps[0].Problems)
		assert.Equal(t, want, briefs(r.Apps[0].Notes), login)
	}
}

func TestCheckClassesOnAnOlderFramework(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := calc(t, root, "calc", false)
	gomod := filepath.Join(dir, "go.mod")
	write(t, gomod, read(t, gomod)+"\nrequire aicoded.dev/framework v0.13.0\n")
	yaml := filepath.Join(dir, "aicoded.yaml")
	base := read(t, yaml)
	write(t, yaml, base+"data:\n  - source: sqldb\n    classes: [internal]\n  - source: filestore:a\n")
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	assert.Equal(t, []brief{{"calc", "E-MAN-008", yaml + ":8"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, "add classes: [internal] to filestore:a, or update aicoded.dev/framework to v0.14.0 or newer", r.Apps[0].Problems[0].Fix)
	assert.Empty(t, r.Apps[0].Notes, "classes are still needed, so not noted")

	write(t, yaml, base+"data:\n  - source: sqldb\n    classes: [internal]\n")
	r, err = Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	assert.True(t, r.OK(), "every source lists classes")
	assert.Empty(t, r.Apps[0].Notes, "classes are still needed, so not noted")
}

func TestFrameworkBefore(t *testing.T) {
	for gomod, want := range map[string]bool{
		"module a\n\nrequire aicoded.dev/framework v0.13.0\n":                                                  true,
		"module a\n\nrequire aicoded.dev/framework v0.13.1-0.20261120101010-0123456789ab\n":                    true,
		"module a\n\nrequire aicoded.dev/framework v0.14.0\n":                                                  false,
		"module a\n\nrequire aicoded.dev/framework v1.0.0\n":                                                   false,
		"module a\n\nrequire aicoded.dev/framework v0.13.0\n\nreplace aicoded.dev/framework => ../framework\n": false,
		"module a\n":                     false,
		"module aicoded.dev/framework\n": false,
		"not a go.mod":                   false,
	} {
		dir := t.TempDir()
		write(t, filepath.Join(dir, "go.mod"), gomod)
		assert.Equal(t, want, frameworkBefore(dir, "v0.14.0"), gomod)
	}
	assert.False(t, frameworkBefore(t.TempDir(), "v0.14.0"), "no go.mod")
}

func TestCheckRefusesWorkspace(t *testing.T) {
	_, err := Run(t.Context(), t.TempDir(), Options{})
	assert.Equal(t, "E-MAN-006", errs.Code(err))
}

func TestWriteText(t *testing.T) {
	fail := problem.From("shop", errs.At("main.go:4", "E-CHK-002", "undefined: x", "fix the Go code at this line"))
	note := errs.At("deps/mail.go:9", "E-DATA-001", "a secret reaches mail", "send an id instead")
	r := Report{
		Apps: []App{
			{Name: "billing", Dir: "/w/billing", Changed: []string{"rpc/server_gen.go"}, Warnings: []string{"pages/x.ts:3: duplicate key"},
				Surface: &surface.Surface{Size: 2, EntryPoints: 2, Effects: 1}, Notes: problem.From("billing", note)},
			{Name: "shop", Dir: "/w/shop", Problems: append(fail, fail...)},
		},
		Notes: []string{"tests ran without -race: cgo is off; the delivery pipeline will run them with -race"},
	}
	var out bytes.Buffer
	require.NoError(t, r.WriteText(&out))
	assert.Equal(t, `ok  billing
  wrote rpc/server_gen.go
  warning: pages/x.ts:3: duplicate key
  surface 2 (2 entry points, 1 effect)
  note: billing: deps/mail.go:9: E-DATA-001: a secret reaches mail
    fix: send an id instead
    docs: https://aicoded.dev/docs/errors/E-DATA-001
FAIL shop
  shop: main.go:4: E-CHK-002: undefined: x
    fix: fix the Go code at this line
    docs: https://aicoded.dev/docs/errors/E-CHK-002
  shop: main.go:4: E-CHK-002: undefined: x
    fix: fix the Go code at this line
    docs: https://aicoded.dev/docs/errors/E-CHK-002
tests ran without -race: cgo is off; the delivery pipeline will run them with -race
aicoded check: 2 problems in 1 app
`, out.String())

	r = Report{Frozen: true, Apps: []App{{Name: "billing", Changed: []string{"rpc/server_gen.go"}}}}
	out.Reset()
	require.NoError(t, r.WriteText(&out))
	assert.Equal(t, "ok  billing\n  out of date rpc/server_gen.go\naicoded check: ok\n", out.String())

	r = Report{NoTests: true, Apps: []App{{Name: "billing"}}}
	out.Reset()
	require.NoError(t, r.WriteText(&out))
	assert.Equal(t, "ok  billing\naicoded check: ok\ntests did not run (--no-tests)\n", out.String())
}

// ledger copies the one-page app testdata/shop into root/name, with sqldb in its permission list,
// draft as its draft, and a test that writes and reads a row of the table the draft makes and may
// not change the schema. The test fails rather than skips when LEDGER_NEEDS_DB is set.
func ledger(t *testing.T, root, name, draft string) string {
	dir := pagesApp(t, root, name)
	withDraft(t, dir, draft)
	gomod := filepath.Join(dir, "go.mod")
	write(t, gomod, read(t, gomod)+"\nrequire (\n\tfilippo.io/edwards25519 v1.2.0 // indirect\n\tgithub.com/go-sql-driver/mysql v1.10.1 // indirect\n)\n")
	write(t, filepath.Join(dir, "ledger", "ledger.go"), "// Package ledger keeps entries.\npackage ledger\n")
	write(t, filepath.Join(dir, "ledger", "ledger_test.go"), `package ledger

import (
	"os"
	"strings"
	"testing"

	"aicoded.dev/framework/sqldb/sqltest"
)

func TestEntries(t *testing.T) {
	if os.Getenv("LEDGER_NEEDS_DB") != "" && os.Getenv(sqltest.EnvDB) == "" {
		t.Fatal("no test database")
	}
	db := sqltest.Open(t)
	if _, err := db.ExecContext(t.Context(), "INSERT INTO entries (amount) VALUES (?)", 5); err != nil {
		t.Fatal(err)
	}
	var sum int
	if err := db.QueryRowContext(t.Context(), "SELECT SUM(amount) FROM entries").Scan(&sum); err != nil || sum != 5 {
		t.Fatalf("sum %d, %v", sum, err)
	}
	var name string
	if err := db.QueryRowContext(t.Context(), "SELECT DATABASE()").Scan(&name); err != nil || !strings.HasPrefix(name, "ac-test-") {
		t.Fatalf("database %q, %v", name, err)
	}
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE more (x INT)"); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Fatalf("the tests changed the schema: %v", err)
	}
}
`)
	return dir
}

// leftovers returns the databases and users of app that aicoded check made for its tests and left.
func leftovers(t *testing.T, app string) []string {
	rows, err := testmysql.Admin(t).QueryContext(t.Context(),
		"SELECT schema_name FROM information_schema.schemata WHERE schema_name LIKE ? UNION ALL SELECT user FROM mysql.user WHERE user LIKE ? OR user LIKE ?",
		"ac-test-%-"+app, "ac-test-%-"+app, "ao-test-%-"+app)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		out = append(out, s)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestCheckTestDatabase(t *testing.T) {
	requireGo(t)
	t.Setenv("LEDGER_NEEDS_DB", "1")
	root, app := tempRoot(t), "ledger-"+strings.ToLower(rand.Text()[:6])
	dir := ledger(t, root, app, "CREATE TABLE entries (id BIGINT AUTO_INCREMENT PRIMARY KEY, amount INT NOT NULL);\n")
	r, err := Run(t.Context(), root, Options{MySQL: mysqlDSN(t), FrameworkDir: checkout(t)})
	require.NoError(t, err)
	require.True(t, r.OK(), "%+v", r.Apps)
	assert.Empty(t, leftovers(t, app), "the test database and its users are dropped")
	assert.FileExists(t, filepath.Join(dir, ".aicoded", "migration.sql"), "the draft stays")

	write(t, filepath.Join(dir, ".aicoded", "migration.sql"), "CREATE TABLE entries (id BIGINT AUTO_INCREMENT PRIMARY KEY, amount NOSUCHTYPE);\n")
	r, err = Run(t.Context(), root, Options{MySQL: mysqlDSN(t), FrameworkDir: checkout(t)})
	require.NoError(t, err)
	require.Len(t, r.Apps[0].Problems, 1)
	assert.Equal(t, "E-MIG-005", r.Apps[0].Problems[0].Code)
	assert.Contains(t, r.Apps[0].Problems[0].Message, "step draft#1 failed: MySQL error 1064")
	assert.Empty(t, leftovers(t, app), "a test database whose steps failed is dropped too")
}

// Without a MySQL server, the tests find AICODED_TEST_DB empty, whatever the environment holds,
// and skip what needs it.
func TestCheckNoTestDatabase(t *testing.T) {
	requireGo(t)
	assert.Equal(t, sqltest.EnvDB, EnvTestDB)
	t.Setenv(EnvTestDB, "not a DSN")
	root := tempRoot(t)
	ledger(t, root, "ledger", "CREATE TABLE entries (id BIGINT AUTO_INCREMENT PRIMARY KEY, amount INT NOT NULL);\n")
	r, err := Run(t.Context(), root, Options{FrameworkDir: checkout(t)})
	require.NoError(t, err)
	assert.True(t, r.OK(), "%+v", r.Apps)
}

// mysqlDSN returns Options.MySQL for the test MySQL.
func mysqlDSN(t *testing.T) func() (string, error) {
	dsn := testmysql.DSN(t)
	return func() (string, error) { return dsn, nil }
}

// dev.yaml is read only for the tests of an app that declares sqldb, and its problems, such as a
// DSN that is not valid, stop the whole check rather than fail the app.
func TestCheckReadsTheMySQLOnlyWhenNeeded(t *testing.T) {
	requireGo(t)
	broken := func() (string, error) {
		return "", errs.New("E-DEV-001", "dev.yaml can be read by other users", "run: chmod 600")
	}
	root := tempRoot(t)
	calc(t, root, "calc", false)
	r, err := Run(t.Context(), root, Options{MySQL: broken})
	require.NoError(t, err)
	assert.True(t, r.OK(), "no app needs a database")

	ledger(t, root, "ledger", "CREATE TABLE entries (id BIGINT AUTO_INCREMENT PRIMARY KEY, amount INT NOT NULL);\n")
	_, err = Run(t.Context(), root, Options{MySQL: broken, FrameworkDir: checkout(t)})
	assert.Equal(t, "E-DEV-001", errs.Code(err))
	_, err = Run(t.Context(), root, Options{FrameworkDir: checkout(t),
		MySQL: func() (string, error) { return "root:s3cret@tcp(10.0.0.5:3306)/", nil }})
	assert.Equal(t, "E-DEV-007", errs.Code(err), "a DSN that is not valid is a problem of dev.yaml")
	assert.NotContains(t, err.Error(), "s3cret")
}

func TestCheckManifestOutsideTheApp(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := calc(t, root, "calc", false)
	yaml := filepath.Join(dir, "aicoded.yaml")
	outside := filepath.Join(root, "outside.yaml")
	write(t, outside, read(t, yaml))
	require.NoError(t, os.Remove(yaml))
	require.NoError(t, os.Symlink(outside, yaml))
	r, err := Run(t.Context(), root, Options{NoTests: true, App: "calc"})
	require.NoError(t, err)
	require.Len(t, r.Apps, 1)
	assert.False(t, r.OK())
	assert.Equal(t, []brief{{"calc", "", ""}}, briefs(r.Apps[0].Problems), "the app is refused, not the whole check")
}

// Each app of a workspace asks for the migrations it published with the sign-in of the
// organisation its own organisation file names.
func TestCheckUsesFileOrg(t *testing.T) {
	requireGo(t)
	dsn := mysqlDSN(t)
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	root := tempRoot(t)
	for _, org := range []string{"acme", "beta"} {
		app := "ledger-" + org + "-" + strings.ToLower(rand.Text()[:6])
		dir := ledger(t, root, app, "CREATE TABLE entries (id BIGINT AUTO_INCREMENT PRIMARY KEY, amount INT NOT NULL);\n")
		require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: p.URL, Org: org}))
		p.AddApp(app, platformtest.Email)
	}
	p.SignInOrg(t, "acme")
	p.SignInOrg(t, "beta")
	r, err := Run(t.Context(), root, Options{MySQL: dsn, Platform: dev.PlatformFor, FrameworkDir: checkout(t)})
	require.NoError(t, err)
	require.True(t, r.OK(), "%+v", r.Apps)
	for _, a := range r.Apps {
		assert.Empty(t, a.Warnings, a.Name)
	}
	assert.ElementsMatch(t, []string{"acme", "beta"}, p.Orgs("/v1/apps/migrations"))
}

// pinned writes an app with the store snapshots into root/calc, with a pin file that pins
// a file into store, and returns its folder.
func pinned(t *testing.T, root, store string) string {
	dir := calc(t, root, "calc", false)
	yaml := filepath.Join(dir, "aicoded.yaml")
	write(t, yaml, read(t, yaml)+"data:\n  - source: filestore:snapshots\n")
	write(t, filepath.Join(dir, ".aicoded", "files.json"), `{"version": 1, "files": [{"store": "`+store+
		`", "name": "cells.bin", "size": 1, "sha256": "`+strings.Repeat("0", 64)+`"}]}`)
	return dir
}

func TestCheckPinsValid(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	pinned(t, root, "snapshots")
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	assert.True(t, r.OK(), "%+v", r.Apps)
}

func TestCheckPinsUndeclaredStore(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	pinned(t, root, "photos")
	ran := record(t)
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	require.Equal(t, []brief{{"calc", "E-FILE-004", ".aicoded/files.json:1"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, `files[0]: the store "photos" is not declared in aicoded.yaml`, r.Apps[0].Problems[0].Message)
	assert.Equal(t, "pin files with `aicoded files put` and remove them with `aicoded files rm`", r.Apps[0].Problems[0].Fix)
	assert.Equal(t, []string{"precheck calc"}, *ran, "nothing builds")
}

func TestCheckNoPinsFile(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pinned(t, root, "snapshots")
	require.NoError(t, os.Remove(filepath.Join(dir, ".aicoded", "files.json")))
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	assert.True(t, r.OK(), "%+v", r.Apps)
}

func TestCheckPinsOutsideTheApp(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pinned(t, root, "snapshots")
	pins := filepath.Join(dir, ".aicoded", "files.json")
	outside := filepath.Join(t.TempDir(), "files.json")
	require.NoError(t, os.Rename(pins, outside))
	require.NoError(t, os.Symlink(outside, pins))
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	require.Equal(t, []brief{{"calc", "E-FILE-004", ".aicoded/files.json:1"}}, briefs(r.Apps[0].Problems), "the app is refused, not the whole check")
	assert.Equal(t, "the file is not a regular file", r.Apps[0].Problems[0].Message)
}

func TestCheckPinsFolder(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pinned(t, root, "snapshots")
	pins := filepath.Join(dir, ".aicoded", "files.json")
	require.NoError(t, os.Remove(pins))
	require.NoError(t, os.Mkdir(pins, 0o750))
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	require.Equal(t, []brief{{"calc", "E-FILE-004", ".aicoded/files.json:1"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, "the file is not a regular file", r.Apps[0].Problems[0].Message)
	assert.Equal(t, "pin files with `aicoded files put` and remove them with `aicoded files rm`", r.Apps[0].Problems[0].Fix)
}

// A pin file one byte over the limit is refused, even when its last byte is a space.
func TestCheckPinsTooLarge(t *testing.T) {
	requireGo(t)
	root := tempRoot(t)
	dir := pinned(t, root, "snapshots")
	pins := filepath.Join(dir, ".aicoded", "files.json")
	data := read(t, pins)
	write(t, pins, data+strings.Repeat(" ", manifest.MaxPinsBytes+1-len(data)))
	r, err := Run(t.Context(), root, Options{NoTests: true})
	require.NoError(t, err)
	require.Equal(t, []brief{{"calc", "E-FILE-004", ".aicoded/files.json:1"}}, briefs(r.Apps[0].Problems))
	assert.Equal(t, "the file is more than 256 KiB", r.Apps[0].Problems[0].Message)
}
