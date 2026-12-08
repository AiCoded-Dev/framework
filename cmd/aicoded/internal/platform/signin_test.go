package platform_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
	"aicoded.dev/framework/internal/errs"
)

func TestSignedIn(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	p.SignInOrg(t, "acme")
	p.SignInOrg(t, "beta")
	dir := t.TempDir()
	org := func(flag string) string {
		c, err := platform.SignedIn(p.URL, dir, flag, io.Discard)
		require.NoError(t, err)
		who, err := c.Whoami(t.Context())
		require.NoError(t, err)
		return who.Org
	}

	_, err := platform.SignedIn(p.URL, dir, "", io.Discard)
	assert.Equal(t, "E-PUB-024", errs.Code(err))
	assert.Equal(t, "beta", org("beta"))

	require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: p.URL, Org: "acme"}))
	assert.Equal(t, "acme", org(""))
	_, err = platform.SignedIn(p.URL, dir, "beta", io.Discard)
	assert.Equal(t, "E-PUB-025", errs.Code(err))

	require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: p.URL, Org: "gamma"}))
	_, err = platform.SignedIn(p.URL, dir, "", io.Discard)
	assert.Equal(t, "E-PUB-023", errs.Code(err))
}

// A file that names another platform is refused before the credentials file is read: here it
// could not be, since others can read it (E-CLI-007).
func TestSignedInRefusesAForeignFileFirst(t *testing.T) {
	home := testhome.Set(t)
	creds := filepath.Join(home, ".config", "aicoded", "credentials.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(creds), 0o700))
	require.NoError(t, os.WriteFile(creds, []byte("{}"), 0o644))
	dir := t.TempDir()
	require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: "https://evil.example", Org: "acme"}))

	for _, flag := range []string{"", "acme"} {
		_, err := platform.SignedIn(here, dir, flag, io.Discard)
		assert.Equal(t, "E-PUB-026", errs.Code(err), flag)
	}
	_, err := platform.SignedIn(here, t.TempDir(), "", io.Discard)
	assert.Equal(t, "E-CLI-007", errs.Code(err), "without the file, the credentials file is read")
}

func TestFolderOrg(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{dir, filepath.Join(dir, "missing")} {
		_, ok, err := platform.FolderOrg(here, d)
		require.NoError(t, err, d)
		assert.False(t, ok, d)
	}

	require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: here, Org: "acme"}))
	org, ok, err := platform.FolderOrg(here, dir)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "acme", org)

	require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: "https://evil.example", Org: "acme"}))
	org, _, err = platform.FolderOrg(here, dir)
	assert.Equal(t, "E-PUB-026", errs.Code(err))
	assert.Empty(t, org)
}
