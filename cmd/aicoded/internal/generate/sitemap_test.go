package generate

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

const sitemapMethod = "func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error) {\n\treturn nil, nil\n}"

// provider returns a Go file of the package pkg whose line 9 is method.
func provider(pkg, method string) string {
	return "package " + pkg + "\n\nimport (\n\t\"context\"\n\n\t\"aicoded.dev/framework/web\"\n)\n\n" + method + "\n"
}

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	require.NoError(t, err)
	return string(data)
}

func TestSitemap(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not in PATH")
	}
	dir := copyApp(t, "app")
	write(t, dir, "pages/sitemap.go", provider("pages", "// Sitemap lists no page.\n"+sitemapMethod))
	write(t, dir, "aicoded.yaml", "app: app\naudience: {internal: [everyone], public: true}\n")
	write(t, dir, "pages/index.html", strings.Replace(readFile(t, dir, "pages/index.html"), `role="*"`, `role="public"`, 1))

	res, err := Run(dir, Options{})
	require.NoError(t, err)
	golden(t, []byte(readFile(t, dir, "pages/handler_gen.go")), "handler_sitemap_gen.go.golden")
	assert.Contains(t, readFile(t, dir, "aicoded.yaml"), "  \"/sitemap.xml\":\n    public: true\n")
	assert.Contains(t, res.Routes, RouteInfo{Path: manifest.SitemapPath, Params: noParams, Require: []string{}, Public: true, VisitorRoles: noRoles, Calls: noCalls, Forms: noForms})
	goVet(t, dir)
}

func TestWithoutSitemap(t *testing.T) {
	dir := copyApp(t, "app")
	res, err := Run(dir, Options{})
	require.NoError(t, err)
	golden(t, []byte(readFile(t, dir, "pages/handler_gen.go")), "handler_gen.go.golden")
	golden(t, []byte(readFile(t, dir, "aicoded.yaml")), "aicoded.yaml.golden")
	for _, r := range res.Routes {
		assert.NotEqual(t, manifest.SitemapPath, r.Path)
	}
}

func TestSitemapNamesAreFree(t *testing.T) {
	app := newApp(t, map[string]string{
		"pages/index.html": `<ssr:access role="public"/>`,
		"pages/dp.go":      provider("pages", "func (*DP) Sitemap(context.Context, *web.Request, web.ResponseWriter) ([]web.SitemapURL, error) {\n\treturn nil, nil\n}"),
		"pages/other.go":   provider("pages", "func (s *Store) Sitemap() {}"),
	})
	rs, err := discover(app, noImages)
	require.NoError(t, err)
	at, d, err := findSitemap(app, rs)
	require.NoError(t, err)
	assert.Empty(t, d)
	assert.Equal(t, "pages/dp.go:9", at)
}

func TestSitemapRefused(t *testing.T) {
	const (
		root      = `<ssr:access role="public"/><ssr:content/>`
		signature = "write func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error)"
		move      = "move it to pages/dataprovider.go"
	)
	for name, c := range map[string]struct {
		files    map[string]string
		pos, fix string
	}{
		"result type": {map[string]string{"pages/index.html": root,
			"pages/dataprovider.go": provider("pages", "func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]string, error)")},
			"pages/dataprovider.go:9", signature},
		"value receiver": {map[string]string{"pages/index.html": root,
			"pages/dataprovider.go": provider("pages", "func (p DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error)")},
			"pages/dataprovider.go:9", signature},
		"extra parameter": {map[string]string{"pages/index.html": root,
			"pages/dataprovider.go": provider("pages", "func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter, n int) ([]web.SitemapURL, error)")},
			"pages/dataprovider.go:9", signature},
		"alias": {map[string]string{"pages/index.html": root,
			"pages/dataprovider.go": "package pages\n\nimport (\n\t\"context\"\n\n\tw2 \"aicoded.dev/framework/web\"\n)\n\n" +
				"func (p *DP) Sitemap(ctx context.Context, r *w2.Request, w w2.ResponseWriter) ([]w2.SitemapURL, error)\n"},
			"pages/dataprovider.go:9", "import the packages under their own names"},
		"another web": {map[string]string{"pages/index.html": root,
			"pages/dataprovider.go": "package pages\n\nimport (\n\t\"context\"\n\n\tweb \"example.com/site/web\"\n)\n\n" + sitemapMethod + "\n"},
			"pages/dataprovider.go:9", "import the packages under their own names"},
		"another context": {map[string]string{"pages/index.html": root,
			"pages/dataprovider.go": "package pages\n\nimport (\n\tcontext \"example.com/site/ctx\"\n\n\t\"aicoded.dev/framework/web\"\n)\n\n" + sitemapMethod + "\n"},
			"pages/dataprovider.go:9", "import the packages under their own names"},
		"generic receiver": {map[string]string{"pages/index.html": root,
			"pages/dataprovider.go": provider("pages", "func (p *DP[T]) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error)")},
			"pages/dataprovider.go:9", signature},
		"parenthesised receiver": {map[string]string{"pages/index.html": root,
			"pages/dataprovider.go": provider("pages", "func (p (*DP)) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error)")},
			"pages/dataprovider.go:9", signature},
		"another page": {map[string]string{"pages/index.html": root, "pages/s_lang/index.html": `<ssr:access role="public"/>`,
			"pages/s_lang/dataprovider.go": provider("s_lang", sitemapMethod)},
			"pages/s_lang/dataprovider.go:9", move},
		"error page": {map[string]string{"pages/index.html": root,
			"errorpage/index.html":      `<!doctype html><html><body><p>{{ failure.Message }}</p></body></html>`,
			"errorpage/dataprovider.go": provider("errorpage", sitemapMethod)},
			"errorpage/dataprovider.go:9", move},
		"no root page": {map[string]string{"pages/a/index.html": `<ssr:access role="*"/>`,
			"pages/dataprovider.go": provider("pages", sitemapMethod)},
			"pages/dataprovider.go:9", "add pages/index.html"},
	} {
		_, err := Run(newApp(t, c.files).Dir, Options{})
		var d Diagnostics
		require.ErrorAs(t, err, &d, name)
		require.Len(t, d, 1, name)
		assert.Equal(t, []string{c.pos, "E-GEN-060", c.fix}, []string{d[0].Pos, d[0].Code, d[0].Fix}, name)
	}
}

func TestSitemapWithoutPublicAudience(t *testing.T) {
	app := newApp(t, map[string]string{
		"aicoded.yaml":          "app: site\naudience: {internal: [everyone]}\n",
		"pages/index.html":      `<!doctype html><html><head><ssr:access role="*"/></head><body></body></html>`,
		"pages/dataprovider.go": provider("pages", sitemapMethod),
	})
	_, err := Run(app.Dir, Options{})
	var e *errs.Error
	require.ErrorAs(t, err, &e)
	assert.Equal(t, []string{"pages/dataprovider.go:9", "E-MAN-028"}, []string{e.Pos, e.Code})
}
