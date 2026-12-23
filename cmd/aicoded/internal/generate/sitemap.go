package generate

import (
	"errors"
	"fmt"
	"go/ast"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"

	"aicoded.dev/framework/internal/errs"
)

// The parameter and result types of the Sitemap method of the root page's data provider, as Go
// prints them.
var (
	sitemapParams  = []string{"context.Context", "*web.Request", "web.ResponseWriter"}
	sitemapResults = []string{"[]web.SitemapURL", "error"}
)

// The fixes of E-GEN-060, one for each case.
const (
	fixSitemapSignature = "write func (p *DP) Sitemap(ctx context.Context, r *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error)"
	fixSitemapImports   = "import the packages under their own names"
	fixSitemapMove      = "move it to pages/dataprovider.go"
	fixSitemapRoot      = "add pages/index.html"
)

// findSitemap returns the file:line of the Sitemap method of the root page's data provider, a
// method of *DP in a Go file of pages/, or "" when it has none. It refuses one with another
// signature, one when the app has no root page, and a Sitemap method of the data provider of any
// other folder of pages/ or of errorpage/, which nothing would call. A file with syntax errors is
// checked as far as it parses; the Go build reports the errors.
func findSitemap(app App, routes []*Route) (string, Diagnostics, error) {
	root := slices.ContainsFunc(routes, func(r *Route) bool { return r.Path == "/" })
	var (
		at    string
		diags Diagnostics
	)
	err := forEachFolder(app, func(rel string) error {
		files, fset, err := goFiles(filepath.Join(app.Dir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		for _, f := range files {
			for _, decl := range f.file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 || fn.Name.Name != "Sitemap" || typeName(fn.Recv.List[0].Type) != "DP" {
					continue
				}
				pos := fmt.Sprintf("%s:%d", path.Join(rel, f.name), fset.Position(fn.Pos()).Line)
				switch {
				case rel != "pages":
					diags = append(diags, errs.At(pos, "E-GEN-060",
						fmt.Sprintf("Sitemap of the data provider of %s is never called: only the root page's lists the pages for search engines", rel),
						fixSitemapMove))
				case !root:
					diags = append(diags, errs.At(pos, "E-GEN-060",
						"Sitemap of the data provider of pages is never called: the app has no root page, pages/index.html", fixSitemapRoot))
				case !ownImports(f.file):
					diags = append(diags, errs.At(pos, "E-GEN-060",
						"Sitemap of the root page's data provider names the packages context and web under other names", fixSitemapImports))
				case !sitemapSignature(fn):
					diags = append(diags, errs.At(pos, "E-GEN-060",
						"Sitemap of the root page's data provider has another signature", fixSitemapSignature))
				default:
					at = pos
				}
			}
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	if len(diags) > 0 {
		return "", diags, nil
	}
	return at, nil, nil
}

// forEachFolder calls fn with every folder of the app's pages/ and errorpage/ that the generator
// reads, relative to the app, slash-separated.
func forEachFolder(app App, fn func(rel string) error) error {
	pages := filepath.Join(app.Dir, "pages")
	err := filepath.WalkDir(pages, func(dir string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case !d.IsDir():
			return nil
		case dir != pages && (reservedFolders[d.Name()] || d.Name() == assetsDir || skippedByGo(d.Name())):
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(app.Dir, dir)
		if err != nil {
			return err
		}
		return fn(filepath.ToSlash(rel))
	})
	if err != nil {
		return err
	}
	st, err := os.Lstat(filepath.Join(app.Dir, errorPath))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !st.IsDir():
		return nil
	}
	return fn(errorPath)
}

// ownImports reports whether the file f names the packages context and web by their own names
// only: no import gives either another name, and neither name stands for another package.
func ownImports(f *ast.File) bool {
	own := map[string]string{"context": "context", webPkg: "web"}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return false
		}
		name := path.Base(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if want, ok := own[p]; ok && name != want {
			return false
		}
		if _, ok := own[p]; !ok && (name == "context" || name == "web") {
			return false
		}
	}
	return true
}

// sitemapSignature reports whether fn is func (p *DP) Sitemap(ctx context.Context, r
// *web.Request, w web.ResponseWriter) ([]web.SitemapURL, error), with any parameter names.
func sitemapSignature(fn *ast.FuncDecl) bool {
	recv, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	if id, ok := recv.X.(*ast.Ident); !ok || id.Name != "DP" {
		return false
	}
	return fn.Type.TypeParams == nil && slices.Equal(printed(fn.Type.Params), sitemapParams) &&
		slices.Equal(printed(fn.Type.Results), sitemapResults)
}

// printed returns the type of each parameter or result of fields, as Go prints it.
func printed(fields *ast.FieldList) []string {
	if fields == nil {
		return nil
	}
	var out []string
	for _, f := range fields.List {
		t := types.ExprString(f.Type)
		for range max(1, len(f.Names)) {
			out = append(out, t)
		}
	}
	return out
}
