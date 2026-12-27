package manifest_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"aicoded.dev/framework/internal/routecases"
	"aicoded.dev/framework/manifest"
)

var allCases = slices.Concat(routecases.Cases, routecases.VisitorCases)

// matchers are the two ways to match a path against the keys of an access section.
var matchers = map[string]func(map[string]manifest.Access, string) string{
	"MatchRoute":   manifest.MatchRoute,
	"Routes.Match": func(a map[string]manifest.Access, path string) string { return manifest.NewRoutes(a).Match(path) },
}

func TestMatchRoute(t *testing.T) {
	for name, match := range matchers {
		t.Run(name, func(t *testing.T) { testMatch(t, match) })
	}
}

func testMatch(t *testing.T, match func(map[string]manifest.Access, string) string) {
	for _, c := range allCases {
		got := match(accessKeys(c.Keys...), c.Path)
		if c.Want != "" {
			assert.Equal(t, c.Want, got, "%v at %s", c.Keys, c.Path)
		} else if got != manifest.TargetOther {
			assert.Contains(t, c.Keys, got, "%v at %s", c.Keys, c.Path)
		}
	}
	notes := accessKeys("/", "/notes", "/notes/{id}")
	for path, want := range map[string]string{
		"/notes/12/__ws":        "/notes/{id}",
		"/notes/__ws":           "/notes",
		"/__ws":                 "/",
		"/notes/12?q=s":         "/notes/{id}",
		"/notes/12/__ws?q=s":    "/notes/{id}",
		"/_aicoded/assets/x.js": manifest.TargetAssets,
		"/_aicoded/assets/":     manifest.TargetAssets,
		"/_aicoded/x.js":        manifest.TargetOther,
		"/robots.txt":           manifest.TargetAssets,
		"/favicon.ico":          manifest.TargetAssets,
		"/robots.txt?x=1":       manifest.TargetAssets,
		"/robots%2Etxt":         manifest.TargetAssets,
		"/robots.txt/":          manifest.TargetOther,
		"//robots.txt":          manifest.TargetOther,
		"/robots.txt/__ws":      manifest.TargetOther,
		"/Robots.txt":           manifest.TargetOther,
		"/x/robots.txt":         manifest.TargetOther,
		"/security.txt":         manifest.TargetOther,
		"/nowhere":              manifest.TargetOther,
		"/notes/12/x":           manifest.TargetOther,
		"/notes/12/__ws/__ws":   manifest.TargetOther,
		"/notes//12":            manifest.TargetOther,
		"/notes/%zz":            manifest.TargetOther,
		"notes":                 manifest.TargetOther,
		"":                      manifest.TargetOther,
	} {
		assert.Equal(t, want, match(notes, path), path)
	}
	assert.Equal(t, manifest.TargetOther, match(nil, "/"))
	lang := map[string]manifest.Access{"/{lang}": {Public: true}}
	assert.Equal(t, manifest.TargetAssets, match(lang, "/robots.txt"))
	assert.Equal(t, "/{lang}", match(lang, "/security.txt"))
	assert.False(t, manifest.NewRoutes(lang).Public("/robots.txt"), "as any asset")
}

func TestPublicPathsAgree(t *testing.T) {
	for _, c := range allCases {
		routes := manifest.NewRoutes(caseAccess(c))
		got := routes.Public(c.Path)
		switch {
		case c.Public:
			assert.True(t, got, "%v at %s", c.Keys, c.Path)
		case c.Want != "" || !strings.Contains(routes.Match(c.Path), "{"):
			// Keys do not say whether a parameter takes only numbers, so only a key with one may
			// call public a path where the pages handler serves no page.
			assert.False(t, got, "%v at %s", c.Keys, c.Path)
		}
	}
	routes := manifest.NewRoutes(map[string]manifest.Access{"/": {Public: true}, "/_aicoded/assets/x.js": {Public: true}})
	assert.True(t, routes.Public("/__ws"))
	for _, path := range []string{"/_aicoded/assets/x.js", "/nowhere", "/%zz", ""} {
		assert.False(t, routes.Public(path), path)
	}
}

func TestUnknown(t *testing.T) {
	routes := manifest.NewRoutes(map[string]manifest.Access{
		"/book": {Public: true}, "/{lang}/parishes/{place}": {Public: true},
		"/admin/users": {Require: []string{"staff"}}, "/mixed/open": {Public: true}, "/mixed/staff": {Require: []string{"staff"}},
	})
	for path, want := range map[string]bool{
		"/book/more": true, "/book/more/__ws": true, "/en/parishes": true, "/en": true, "/en/parishes/": true,
		"/admin/x": true, "/admin/../book": true, "/admin%2F..%2Fbook": true, "/%zz": true, "/_aicoded/x.js": true,
		"/book": false, "/book/__ws": false, "/en/parishes/lisboa": false, "/admin/users": false,
		"/": false, "/__ws": false, "/admin": false, "//admin": false, "/admin/__ws": false, "/mixed": false,
		"/_aicoded/assets/x.js": false, "/robots.txt": false, "/favicon.ico": false, "/robots.txt?x=1": false, "/robots%2Etxt": false,
		"/robots.txt/": true, "//robots.txt": true, "/robots.txt/__ws": true, "/Robots.txt": true, "/x/robots.txt": true, "/security.txt": true,
	} {
		assert.Equal(t, want, routes.Unknown(path), path)
	}
	assert.True(t, manifest.NewRoutes(map[string]manifest.Access{"/book": {Public: true}}).Unknown("/"), "only public pages below")
}

func TestKind(t *testing.T) {
	for _, c := range allCases {
		access := caseAccess(c)
		routes := manifest.NewRoutes(access)
		want := manifest.NoPage
		if a, ok := access[routes.Match(c.Path)]; ok {
			want = a.Kind()
		}
		got := routes.Kind(c.Path)
		assert.Equal(t, want, got, "%v at %s", c.Keys, c.Path)
		assert.Equal(t, got == manifest.PublicPage || got == manifest.OptionalPage, routes.Public(c.Path), "%v at %s", c.Keys, c.Path)
		switch {
		case c.Visitor:
			assert.Equal(t, manifest.VisitorsPage, got, "%v at %s", c.Keys, c.Path)
		case c.Want != "":
			assert.NotEqual(t, manifest.VisitorsPage, got, "%v at %s", c.Keys, c.Path)
		}
	}

	shop := manifest.NewRoutes(caseAccess(routecases.VisitorCases[0]))
	for path, want := range map[string]manifest.PageKind{
		"/":                     manifest.PublicPage,
		"/prices":               manifest.OptionalPage,
		"/prices?x=/account":    manifest.OptionalPage,
		"/account":              manifest.VisitorsPage,
		"/account/orders/12":    manifest.VisitorsPage,
		"/staff":                manifest.EmployeesPage,
		"/staff/__ws":           manifest.EmployeesPage,
		"/_aicoded/assets/x":    manifest.NoPage,
		"/robots.txt":           manifest.NoPage,
		"/nope":                 manifest.NoPage,
		"/account/nope":         manifest.NoPage,
		"/account/../staff":     manifest.NoPage,
		"/account%2F..%2Fstaff": manifest.NoPage,
		"/%zz":                  manifest.NoPage,
	} {
		assert.Equal(t, want, shop.Kind(path), path)
	}
}

func TestAccessKind(t *testing.T) {
	staff := []string{"staff"}
	for _, c := range []struct {
		access manifest.Access
		want   manifest.PageKind
	}{
		{manifest.Access{Require: staff}, manifest.EmployeesPage},
		{manifest.Access{Require: staff, Public: true}, manifest.EmployeesPage},
		{manifest.Access{Require: staff, Visitor: manifest.VisitorRequired}, manifest.EmployeesPage},
		{manifest.Access{Require: staff, Public: true, Visitor: manifest.VisitorOptional}, manifest.EmployeesPage},
		{manifest.Access{}, manifest.EmployeesPage},
		{manifest.Access{Visitor: manifest.VisitorRequired}, manifest.VisitorsPage},
		{manifest.Access{Public: true, Visitor: manifest.VisitorRequired}, manifest.VisitorsPage},
		{manifest.Access{Public: true, Visitor: manifest.VisitorOptional}, manifest.OptionalPage},
		{manifest.Access{Public: true}, manifest.PublicPage},
		{manifest.Access{Visitor: manifest.VisitorOptional}, manifest.EmployeesPage},
		{manifest.Access{Visitor: "maybe"}, manifest.EmployeesPage},
		{manifest.Access{Public: true, Visitor: "maybe"}, manifest.EmployeesPage},
		{manifest.Access{Public: true, Guard: true}, manifest.EmployeesPage},
		{manifest.Access{Public: true, Shared: true}, manifest.EmployeesPage},
		{manifest.Access{Public: true, VisitorRoles: []string{"premium"}}, manifest.EmployeesPage},
		{manifest.Access{Public: true, Visitor: manifest.VisitorOptional, Guard: true}, manifest.EmployeesPage},
		{manifest.Access{Public: true, Visitor: manifest.VisitorOptional, VisitorRoles: []string{"premium"}}, manifest.EmployeesPage},
	} {
		assert.Equal(t, c.want, c.access.Kind(), "%+v", c.access)
	}
}

func TestVisitorsOnlyApp(t *testing.T) {
	access := map[string]manifest.Access{"/a/b": {Visitor: manifest.VisitorRequired}}
	routes := manifest.NewRoutes(access)
	assert.True(t, routes.Unknown("/a"))
	assert.True(t, routes.Unknown("/x"))
	assert.False(t, routes.Unknown("/a/b"))
	assert.Equal(t, manifest.VisitorsPage, routes.Kind("/a/b"))
	assert.False(t, routes.Public("/a/b"))
	assert.Equal(t, manifest.TargetAssets, routes.Match("/robots.txt"))

	access["/a/c"] = manifest.Access{Require: []string{"staff"}}
	routes = manifest.NewRoutes(access)
	assert.False(t, routes.Unknown("/a"), "an employees' page is below")
	assert.Equal(t, manifest.NoPage, routes.Kind("/a"))
}

// caseAccess returns the access entries of the keys of c.
func caseAccess(c routecases.Case) map[string]manifest.Access {
	m := accessKeys(c.Keys...)
	for _, k := range c.PublicKeys {
		m[k] = manifest.Access{Public: true}
	}
	for _, k := range c.OptionalKeys {
		m[k] = manifest.Access{Public: true, Visitor: manifest.VisitorOptional}
	}
	for _, k := range c.VisitorKeys {
		m[k] = manifest.Access{Visitor: manifest.VisitorRequired}
	}
	return m
}

func accessKeys(keys ...string) map[string]manifest.Access {
	m := map[string]manifest.Access{}
	for _, k := range keys {
		m[k] = manifest.Access{Require: []string{"*"}}
	}
	return m
}
