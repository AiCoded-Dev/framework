package manifest_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"aicoded.dev/framework/internal/routecases"
	"aicoded.dev/framework/manifest"
)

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
	for _, c := range routecases.Cases {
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
}

func accessKeys(keys ...string) map[string]manifest.Access {
	m := map[string]manifest.Access{}
	for _, k := range keys {
		m[k] = manifest.Access{Require: []string{"*"}}
	}
	return m
}
