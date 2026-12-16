package generate

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/surface"
	"aicoded.dev/framework/manifest"
)

const errorRoute = "errorpage/route_gen.go"

// errorSite writes an app with the error page of testdata/app and the pages /, /closed, which is
// always closed, and /errorpage. Its module is inside the framework's, so that its tests can hold
// a runner session.
func errorSite(t *testing.T, deps bool) string {
	t.Helper()
	dir := copyApp(t, "app")
	write(t, dir, "go.mod", strings.Replace(read(t, dir, "go.mod"), "module example.com/app", "module aicoded.dev/framework/site", 1))
	arg := "nil"
	if !deps {
		arg = ""
		require.NoError(t, os.RemoveAll(filepath.Join(dir, "deps")))
	}
	require.NoError(t, os.RemoveAll(filepath.Join(dir, "pages")))
	require.NoError(t, os.Remove(filepath.Join(dir, "main.go")))
	require.NoError(t, os.CopyFS(filepath.Join(dir, "pages"), os.DirFS(filepath.Join("testdata", "errorpage"))))
	write(t, dir, "pages/open_test.go", "package pages\n\nimport \"net/http\"\n\nfunc open() http.Handler { return NewHandler("+arg+") }\n")
	write(t, dir, manifest.FileName, "app: site\naudience: {internal: [everyone], public: true}\n")
	write(t, dir, "pages/index.html", doc(`<ssr:access role="public"/>`))
	write(t, dir, "pages/errorpage/index.html", doc(`<ssr:access role="public"/><p>An ordinary page</p>`))
	write(t, dir, "pages/closed/index.html", doc(`<ssr:access role="public"/>`))
	write(t, dir, "pages/closed/dataprovider.go", `package closed

import (
	"context"

	"aicoded.dev/framework/web"
)

type DP struct{}

func NewDP(...any) *DP { return &DP{} }

func (*DP) Data(context.Context, *web.Request, web.ResponseWriter, *RouteData) error {
	return web.Error(503, "Open 9 < 17 & later")
}
`)
	return dir
}

func TestErrorPageBuilds(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not in PATH")
	}
	for _, deps := range []bool{true, false} {
		dir := errorSite(t, deps)
		res, err := Run(dir, Options{})
		require.NoError(t, err)
		assert.True(t, res.ErrorPage)
		assert.Contains(t, read(t, dir, "errorpage/dataprovider.go"),
			"Data(ctx context.Context, r *web.Request, f web.Failure, data *RouteData) error {\n\treturn nil\n}")
		assert.Contains(t, read(t, dir, "errorpage/dataprovider.go"), "type DP struct{}\n")
		assert.Contains(t, read(t, dir, "errorpage/dataprovider.go"), "func NewDP() *DP ")
		assert.Contains(t, read(t, dir, "pages/handler_gen.go"), "ErrorPage: errorpage.NewRoute(errorpage.NewDP())")
		goTool(t, dir, "build")
		assert.Contains(t, goTool(t, dir, "test"), "ok  \taicoded.dev/framework/site/pages")
	}
}

func TestErrorPageCode(t *testing.T) {
	dir := copyApp(t, "app")
	require.NoError(t, Generate(dir))
	golden(t, []byte(read(t, dir, errorRoute)), "errorpage_route_gen.go.golden")
}

func TestErrorPageRefused(t *testing.T) {
	var guard string // the fix of the Guard method
	problems := func(files map[string]string) []string {
		files["pages/index.html"] = doc(`<ssr:access role="*"/>`)
		_, err := Run(newApp(t, files).Dir, Options{})
		var d Diagnostics
		require.ErrorAs(t, err, &d)
		var out []string
		for _, e := range d {
			out = append(out, e.Pos+" "+e.Code)
			if strings.HasPrefix(e.Pos, "errorpage/dataprovider.go:") {
				guard = e.Fix
			}
		}
		return out
	}
	assert.Equal(t, []string{
		"errorpage/dataprovider.go:6 E-GEN-059",
		"errorpage/index.html:10 E-GEN-059",
		"errorpage/index.html:11 E-GEN-051",
		"errorpage/index.html:2 E-GEN-059",
		"errorpage/index.html:3 E-GEN-059",
		"errorpage/index.html:4 E-GEN-059",
		"errorpage/index.html:5 E-GEN-059",
		"errorpage/index.html:6 E-GEN-059",
		"errorpage/index.html:7 E-GEN-059",
		"errorpage/index.html:8 E-GEN-042",
		"pages/broken/index.html:1 E-GEN-023",
	}, problems(map[string]string{
		"errorpage/index.html": `<!doctype html><html>
<ssr:access role="*"/>
<ssr:content/>
<ssr:form name="search"></ssr:form>
<ssr:call name="find" in="string" out="string"/>
<ssr:var name="live" type="string" reactive="true"/>
<ssr:var name="open" type="string" client-writable="true"/>
<ssr:var name="failure" type="string"/>
<ssr:var name="plain" type="string"/>
<input ssr:bind="plain">
<p ssr:if="failure.Status == 404"><ssr:assets/></p>
</html>`,
		"errorpage/dataprovider.go": `package errorpage

type DP struct{}

// Guard is never called.
func (*DP) Guard() {}
`,
		"pages/broken/index.html": `<p style="x"></p>`,
	}))
	assert.Equal(t, "remove the Guard method: everyone who was refused sees the error page, so it can refuse no one", guard)
	assert.Equal(t, []string{"errorpage/index.html:1 E-GEN-050"}, problems(map[string]string{
		"errorpage/index.html": doc(`<p>x</p>`),
		"errorpage/index.css":  `p { color: red; }`,
	}))
	assert.Equal(t, []string{"errorpage/index.html:1 E-GEN-052"}, problems(map[string]string{"errorpage/index.html": `<p>x</p>`}))
	assert.Equal(t, []string{"errorpage/index.html:1 E-GEN-035"}, problems(map[string]string{"errorpage/index.html": doc(`<img src="../go.mod" alt="">`)}))
}

// The generator never writes through a link, so a linked errorpage/ is refused as a whole.
func TestErrorPageLinked(t *testing.T) {
	dir := plainApp(t)
	write(t, dir, "_hidden/index.html", doc(`<p>x</p>`))
	write(t, dir, "_hidden/route_gen.go", header+"package errorpage\n")
	if err := os.Symlink("_hidden", filepath.Join(dir, errorPath)); err != nil {
		t.Skip("cannot create symbolic links:", err)
	}
	before := listTree(t, filepath.Join(dir, "_hidden"))

	err := Generate(dir)
	require.ErrorContains(t, err, "errorpage: E-GEN-059: errorpage is a symbolic link")
	require.ErrorContains(t, err, "fix: make errorpage a folder of the app, not a symbolic link")
	assert.NoFileExists(t, filepath.Join(dir, "pages", "handler_gen.go"))

	require.NoError(t, os.RemoveAll(filepath.Join(dir, "pages")))
	require.NoError(t, Generate(dir), "an app without pages has no error page")
	assert.Equal(t, before, listTree(t, filepath.Join(dir, "_hidden")), "nothing is written or removed through the link")
}

func TestErrorPageIsNoPage(t *testing.T) {
	dir := errorSite(t, false)
	require.NoError(t, os.Rename(filepath.Join(dir, "errorpage"), filepath.Join(dir, "later")))
	without, err := Run(dir, Options{})
	require.NoError(t, err)
	list := read(t, dir, manifest.FileName)
	size := func() surface.Surface {
		m, err := manifest.Load(filepath.Join(dir, manifest.FileName))
		require.NoError(t, err)
		return surface.Of(m, nil)
	}
	before := size()
	assert.Equal(t, 3, before.EntryPoints)

	require.NoError(t, os.Rename(filepath.Join(dir, "later"), filepath.Join(dir, "errorpage")))
	with, err := Run(dir, Options{})
	require.NoError(t, err)
	assert.Equal(t, without.Routes, with.Routes)
	assert.Equal(t, list, read(t, dir, manifest.FileName))
	assert.Equal(t, before, size())
	assert.Subset(t, with.Files, []string{errorRoute, "pages/errorpage/route_gen.go"})
}

func TestErrorPageGone(t *testing.T) {
	dir := plainApp(t)
	require.NoError(t, Generate(dir))
	handler := read(t, dir, "pages/handler_gen.go")
	write(t, dir, "errorpage/index.html", doc(`<p>{{ failure.Message }}</p>`))
	require.NoError(t, Generate(dir))
	assert.NotEqual(t, handler, read(t, dir, "pages/handler_gen.go"))
	require.NoError(t, os.Remove(filepath.Join(dir, "errorpage", "index.html")))

	left := []string{"errorpage/dataprovider.go:1: errorpage/index.html is gone, and errorpage/dataprovider.go does not build without it: " +
		"delete the folder errorpage, or put index.html back"}
	res, err := Run(dir, Options{Frozen: true})
	require.ErrorContains(t, err, errorRoute+" should not exist")
	assert.Equal(t, left, res.Warnings)
	res, err = Run(dir, Options{})
	require.NoError(t, err)
	assert.Equal(t, left, res.Warnings)
	assert.False(t, res.ErrorPage)
	assert.Equal(t, []string{errorRoute, "pages/handler_gen.go"}, res.Changed)
	_, err = os.Stat(filepath.Join(dir, filepath.FromSlash(errorRoute)))
	require.ErrorIs(t, err, fs.ErrNotExist)
	assert.Equal(t, handler, read(t, dir, "pages/handler_gen.go"))

	require.NoError(t, os.Remove(filepath.Join(dir, "errorpage", "dataprovider.go")))
	write(t, dir, errorRoute, "package errorpage\n")
	res, err = Run(dir, Options{})
	require.NoError(t, err)
	assert.Empty(t, res.Warnings)
	assert.Empty(t, res.Changed)
	assert.Equal(t, "package errorpage\n", read(t, dir, errorRoute), "a hand-written file stays")
}

// An app without pages has no error page.
func TestErrorPageWithoutPages(t *testing.T) {
	dir := newApp(t, map[string]string{"errorpage/index.html": doc(``), errorRoute: header + "package errorpage\n"}).Dir
	res, err := Run(dir, Options{})
	require.NoError(t, err)
	assert.False(t, res.ErrorPage)
	assert.Equal(t, []string{errorRoute}, res.Changed)
	assert.Equal(t, []string{"errorpage/index.html:1: the app has no pages/, and the error page needs it: delete the folder errorpage"}, res.Warnings)
}
