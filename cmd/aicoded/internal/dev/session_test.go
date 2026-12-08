package dev

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/migrations"
	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
	"aicoded.dev/framework/migrate"
)

// counted is a platform that counts the questions it answers.
type counted struct{ n atomic.Int32 }

func (c *counted) Migrations(context.Context, string) ([]migrate.Step, error) {
	c.n.Add(1)
	return nil, nil
}

func TestSession(t *testing.T) {
	p := &counted{}
	var dirs []string
	s := newSession(func(dir string) migrations.Platform {
		dirs = append(dirs, dir)
		return p
	})
	now := time.Now()
	s.now = func() time.Time { return now }
	ask := func(app string) error {
		_, err := s.forDir("/work/"+app).Migrations(t.Context(), app)
		return err
	}

	require.NoError(t, ask("notes"))
	require.ErrorIs(t, ask("notes"), migrations.ErrUseCache, "a rebuild takes the cache")
	require.NoError(t, ask("tags"), "each app is asked once")
	s.refresh("notes")
	require.ErrorIs(t, ask("notes"), migrations.ErrUseCache, "a restart within a minute takes the cache")
	now = now.Add(time.Minute)
	s.refresh("notes")
	require.NoError(t, ask("notes"), "a restart a minute later asks again")
	require.ErrorIs(t, ask("notes"), migrations.ErrUseCache)
	assert.Equal(t, int32(3), p.n.Load())
	assert.Equal(t, []string{"/work/notes", "/work/tags", "/work/notes"}, dirs, "each app's own folder")
}

// A builder who never signed in, with a configuration folder that others can open, gets one line
// that says so, not a refusal of the folder.
func TestPlatformWithoutASignIn(t *testing.T) {
	home := testhome.Set(t)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".config", "aicoded"), 0o755))
	t.Setenv("AICODED_PLATFORM", "http://127.0.0.1:1")
	dir := t.TempDir()
	steps, warning := migrations.Published(t.Context(), dir, "notes", PlatformFor(dir))
	assert.Empty(t, steps)
	assert.Equal(t, "E-CLI-004: not signed in to the platform at http://127.0.0.1:1; only the draft is applied", warning)
}

func TestPlatformForUsesFileOrg(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.AddApp("notes", platformtest.Email)
	p.SignInOrg(t, "acme")
	p.SignInOrg(t, "beta")
	for _, org := range []string{"acme", "beta"} {
		dir := t.TempDir()
		require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: p.URL, Org: org}))
		_, err := PlatformFor(dir).Migrations(t.Context(), "notes")
		require.NoError(t, err, org)
	}
	assert.Equal(t, []string{"acme", "beta"}, p.Orgs("/v1/apps/migrations"))
}

// Without a sign-in it can use, the app gets the migrations of its cache, and the warning names
// the reason's code.
func TestPlatformForRefuses(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	p.SignInOrg(t, "acme")
	p.SignInOrg(t, "beta")
	cached := migrations.Append(nil, "pub_aaaaaaaaaaaaaaaaaaaaaaaaaa", []string{"CREATE TABLE notes (v TEXT)"})
	for code, file := range map[string]*platform.AppFile{
		"E-PUB-023": {Platform: p.URL, Org: "gamma"},
		"E-PUB-026": {Platform: "https://evil.example", Org: "acme"},
		"E-PUB-024": nil,
	} {
		dir := t.TempDir()
		_, _ = migrations.Published(t.Context(), dir, "notes", platformAnswers{steps: cached})
		if file != nil {
			require.NoError(t, platform.WriteAppFile(dir, *file))
		}
		steps, warning := migrations.Published(t.Context(), dir, "notes", PlatformFor(dir))
		assert.Equal(t, cached, steps, code)
		assert.Contains(t, warning, code+": ", code)
		assert.Contains(t, warning, "the ones cached in .aicoded/migrations.json are applied", code)
	}
	assert.Empty(t, p.CLIVersions(), "the platform got no request")
}
