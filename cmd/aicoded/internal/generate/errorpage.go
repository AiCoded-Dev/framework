package generate

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"aicoded.dev/framework/cmd/aicoded/internal/generate/gobuf"
	"aicoded.dev/framework/cmd/aicoded/internal/generate/template"
	"aicoded.dev/framework/internal/errs"
)

// errorPath is the folder of the app's error page, relative to the app, and its Route.Path. The
// path of a page starts with "/", so no page has this one.
const errorPath = "errorpage"

// failureVar is the name of the web.Failure in the template of the error page.
const failureVar = "failure"

// errorHook is the one method of the error page's RouteDataProvider.
var errorHook = hook{
	sig: "Data(ctx context.Context, r *web.Request, f web.Failure, data *RouteData) error",
	doc: "Data fills the variables the template declares; the template reads f itself as " + failureVar + ". It has\n" +
		"2 seconds: after an error or more time the built-in error page shows instead.",
	stub: "return nil",
}

// discoverErrorPage returns the app's error page, or nil when it has none or its template does not
// parse, and every problem of its folder.
func discoverErrorPage(app App, image func(routeDir, src string) (string, error)) (*Route, Diagnostics, error) {
	dir := filepath.Join(app.Dir, errorPath)
	st, err := os.Lstat(dir)
	switch {
	case err == nil && st.Mode()&fs.ModeSymlink != 0:
		return nil, Diagnostics{errs.At(errorPath, "E-GEN-059", errorPath+" is a symbolic link, which the generator does not follow",
			"make "+errorPath+" a folder of the app, not a symbolic link")}, nil
	case err != nil || !st.IsDir():
		return nil, nil, nil
	}
	r, err := parseRoute(errorPath, dir, image)
	var e *errs.Error
	switch {
	case errors.As(err, &e):
		return nil, Diagnostics{e}, nil
	case err != nil || r == nil:
		return nil, nil, err
	}
	diags := append(onlyOnPages(r.Template), placement(r)...)
	if !hasDocument(r.Template) {
		diags = append(diags, errs.At(templatePos(errorPath), "E-GEN-052",
			"the error page renders without <html>: no layout is around it",
			"wrap "+templateFile(errorPath)+" in <!doctype html><html>…</html>"))
	}
	guards, err := guardMethods(r)
	if err != nil {
		return nil, nil, err
	}
	for _, pos := range guards {
		diags = append(diags, errs.At(pos, "E-GEN-059", "Guard is never called on the error page",
			"remove the Guard method: everyone who was refused sees the error page, so it can refuse no one"))
	}
	return r, diags, nil
}

// onlyOnPages refuses what the error page's template t has and only a page can have, and a
// variable with the name of the failure.
func onlyOnPages(t *template.Template) Diagnostics {
	var out Diagnostics
	refuse := func(line int, code, format string, args ...any) {
		out = append(out, diag(at(templateFile(errorPath), line), code, format, args...))
	}
	if a := t.Access(); a != nil {
		refuse(a.Line, "E-GEN-059", "<ssr:access> on the error page, which shows to everyone who gets an error")
	}
	if c := t.GetContentNode(); c != nil {
		refuse(c.Line, "E-GEN-059", "<ssr:content/> on the error page, which has no pages below it")
	}
	for _, f := range t.GetForms() {
		refuse(f.Node.Line, "E-GEN-059", "<ssr:form name=%q> on the error page, which takes no forms", f.Name)
	}
	for _, c := range t.Calls() {
		refuse(c.Line, "E-GEN-059", "<ssr:call name=%q> on the error page, which takes no calls", c.Name)
	}
	for _, ref := range t.GetSsrBindRefs() {
		refuse(ref.Line, "E-GEN-059", "ssr:bind on the error page, which has no live values")
	}
	for _, v := range t.GetVariables() {
		if v.Reactive || v.ClientWritable {
			refuse(v.Line, "E-GEN-059", "<ssr:var name=%q> is reactive or client-writable on the error page, which has no live values", v.Name)
		}
		if v.Name == failureVar {
			refuse(v.Line, "E-GEN-042", "<ssr:var name=%q>: %s is the error that the error page shows", v.Name, v.Name)
		}
	}
	return out
}

// buildErrorPage generates the code of the app's error page.
func (g *gen) buildErrorPage() error {
	code, err := g.errorRoute()
	if err != nil {
		return err
	}
	stub, err := g.stub(g.errorPage, []hook{errorHook})
	if err != nil {
		return err
	}
	g.files[path.Join(errorPath, routeFile)] = code
	g.stubs[path.Join(errorPath, "dataprovider.go")] = stub
	return nil
}

// errorRoute returns the route_gen.go of the app's error page: its data type, its data provider
// interface and the answer's part as web.ErrorState.
func (g *gen) errorRoute() ([]byte, error) {
	t := g.errorPage.Template
	vars := t.GetVariables()

	b := gobuf.New()
	b.WriteString(header)
	b.WriteStringLn("package " + errorPath)
	b.WriteStringLn("")
	b.WriteStringLn("import (")
	b.WriteQuotedString("context", "\n")
	b.WriteQuotedString("io", "\n\n")
	b.WriteQuotedString(webPkg, "\n")
	if writesValues(t.GetNodes()...) {
		b.WriteQuotedString(renderPkg, "\n")
	}
	b.WriteStringLn(")")
	b.WriteStringLn("")
	writeRouteData(b, vars)
	writeDataProvider(b, []hook{errorHook})

	b.WriteStringLn("type route struct{ dp RouteDataProvider }")
	b.WriteStringLn("")
	b.WriteStringLn("// NewRoute returns the app's error page.")
	b.WriteStringLn("func NewRoute(dp RouteDataProvider) web.ErrorPage { return &route{dp: dp} }")
	b.WriteStringLn("")
	b.WriteStringLn("func (rt *route) NewState() web.ErrorState {")
	b.WriteStringLn("s := &state{dp: rt.dp}")
	b.WriteStringLn("s.SetAssets([]string{" + quoteAll(g.assetTags(errorPath)) + "})")
	b.WriteStringLn("return s")
	b.WriteStringLn("}")
	b.WriteStringLn("")
	b.WriteStringLn("type state struct {")
	b.WriteStringLn("web.Frame")
	b.WriteStringLn("dp RouteDataProvider")
	b.WriteStringLn("RouteData RouteData")
	b.WriteStringLn("failure web.Failure")
	b.WriteStringLn("}")
	b.WriteStringLn("")
	b.WriteStringLn("func (s *state) Data(ctx context.Context, r *web.Request, f web.Failure) error {")
	b.WriteStringLn("s.failure = f")
	b.WriteStringLn("return s.dp.Data(ctx, r, f, &s.RouteData)")
	b.WriteStringLn("}")
	b.WriteStringLn("")
	b.WriteStringLn("func (s *state) Write(w io.Writer) error {")
	b.WriteStringLn(failureVar + " := s.failure")
	b.WriteStringLn("_ = " + failureVar)
	writeBody(b, t)
	b.WriteConsts()

	code, err := b.Formatted()
	if err != nil {
		return nil, fmt.Errorf("generate %s: %w", errorPath, err)
	}
	return code, nil
}

// dropErrorPage makes the generated code of an error page that is gone stale, and warns of a
// template left without pages/ and of a data provider left without its template.
func (g *gen) dropErrorPage() {
	dir := filepath.Join(g.app.Dir, errorPath)
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, routeFile))
	if err == nil && bytes.HasPrefix(data, []byte(header)) {
		g.stale = append(g.stale, path.Join(errorPath, routeFile))
	}
	_, gone := os.Stat(filepath.Join(dir, "index.html"))
	_, left := os.Stat(filepath.Join(dir, "dataprovider.go"))
	switch {
	case gone == nil:
		g.warnings = append(g.warnings, templatePos(errorPath)+": the app has no pages/, and the error page needs it: delete the folder "+errorPath)
	case errors.Is(gone, fs.ErrNotExist) && left == nil:
		provider := path.Join(errorPath, "dataprovider.go")
		g.warnings = append(g.warnings, provider+":1: "+templateFile(errorPath)+" is gone, and "+provider+
			" does not build without it: delete the folder "+errorPath+", or put index.html back")
	}
}
