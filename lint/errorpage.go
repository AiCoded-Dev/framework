package lint

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

// errorPageFile is the generated file that makes the app's package errorpage its error page.
const errorPageFile = "errorpage/route_gen.go"

// forErrorPage are the framework's packages that the error page may reach: those for its own code,
// and the one its generated file imports.
var forErrorPage = setOf(prefixed(Framework+"/", []string{"auth", "telemetry", "web", "web/render"}))

// errorPage reports, with E-LINT-015, every import in the app's error page of a package that gives
// it the app's data, or of a package of the app that reaches one. A package errorpage without the
// generated errorPageFile is none.
func (a *app) errorPage(pkgs []*packages.Package) {
	if !a.generated[errorPageFile] {
		return
	}
	for _, p := range pkgs {
		if p.Module == nil || p.PkgPath != p.Module.Path+"/errorpage" {
			continue
		}
		for _, f := range p.Syntax {
			for _, spec := range f.Imports {
				path, _ := strconv.Unquote(spec.Path.Value)
				msg := fmt.Sprintf("the error page may not import %q", path)
				if !givesData(path) {
					reached := a.dataReached(p.Imports[path])
					if reached == "" {
						continue
					}
					msg += fmt.Sprintf(", which reaches %q", reached)
				}
				file, line, column := a.position(p.Fset, spec.Pos())
				a.report(file, line, column, "E-LINT-015", msg)
			}
		}
	}
}

// givesData reports whether path is a package the error page may not reach: database/sql, its
// driver package, or one of the framework's outside forErrorPage.
func givesData(path string) bool {
	return path == "database/sql" || path == "database/sql/driver" ||
		strings.HasPrefix(path, Framework+"/") && !forErrorPage[path]
}

// dataReached returns the nearest package of givesData that p, a package of the app, imports
// itself or through other packages of the app, or "" when there is none or p is not the app's.
func (a *app) dataReached(p *packages.Package) string {
	seen := map[*packages.Package]bool{}
	for next := []*packages.Package{p}; len(next) > 0; next = next[1:] {
		p := next[0]
		if p == nil || seen[p] || !a.own[p.PkgPath] {
			continue
		}
		seen[p] = true
		for _, path := range slices.Sorted(maps.Keys(p.Imports)) {
			if givesData(path) {
				return path
			}
			next = append(next, p.Imports[path])
		}
	}
	return ""
}
