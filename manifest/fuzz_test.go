package manifest_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

func FuzzParse(f *testing.F) {
	full, err := os.ReadFile(filepath.Join("testdata", "full.yaml"))
	require.NoError(f, err)
	for _, seed := range []string{
		string(full),
		visitors,
		"",
		"app: [\n",
		"app: a1\ncolour: red\negress: [localhost]\nschedule: [{cron: '0 25 * * *', job: Daily}]\nttl: 6m\n",
		"app: a1\nsettings: &a [x]\nsecrets: *a\nemail:\n  <<: {from: a@acme.example}\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := manifest.Parse(manifest.FileName, data)
		if err != nil {
			assert.NotEmpty(t, errs.Code(err), "every problem is coded")
			return
		}
		again, err := manifest.Parse(manifest.FileName, data)
		require.NoError(t, err)
		assert.Equal(t, m, again)
		assert.Nil(t, manifest.Diff(m, m))
	})
}

func FuzzMatchRoute(f *testing.F) {
	access := accessKeys()
	for _, c := range allCases {
		f.Add(c.Path)
		maps.Copy(access, caseAccess(c))
	}
	f.Add("/_aicoded/assets/x.js")
	f.Add("/notes/12/__ws?q=s")
	routes := manifest.NewRoutes(access)
	f.Fuzz(func(t *testing.T, path string) {
		got := manifest.MatchRoute(access, path)
		if got != manifest.TargetAssets && got != manifest.TargetOther {
			assert.Contains(t, access, got, path)
		}
		assert.Equal(t, got, routes.Match(path), path)
		assert.Equal(t, got != manifest.TargetAssets && access[got].Public, routes.Public(path), path)
		want := manifest.NoPage
		if a, ok := access[got]; ok {
			want = a.Kind()
		}
		assert.Equal(t, want, routes.Kind(path), path)
		if got != manifest.TargetOther {
			assert.False(t, routes.Unknown(path), path)
		}
	})
}
