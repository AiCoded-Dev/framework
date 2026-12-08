package platform_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/internal/errs"
)

const here = "https://api.acme.example"

func TestChoose(t *testing.T) {
	acme := platform.AppFile{Platform: here, Org: "acme"}
	for name, c := range map[string]struct {
		file    *platform.AppFile
		flag    string
		stored  []string
		org     string
		code    string
		message string
	}{
		"file":                {file: &acme, stored: []string{"acme"}, org: "acme"},
		"file not signed in":  {file: &acme, stored: []string{"beta"}, code: "E-PUB-023", message: "sign in to acme: ask your assistant for a code, or run aicoded login --org acme"},
		"one sign-in":         {stored: []string{"acme"}, org: "acme"},
		"several sign-ins":    {stored: []string{"acme", "beta"}, code: "E-PUB-024"},
		"flag":                {flag: "beta", stored: []string{"acme", "beta"}, org: "beta"},
		"flag differs":        {file: &acme, flag: "beta", stored: []string{"acme", "beta"}, code: "E-PUB-025"},
		"flag same as file":   {file: &acme, flag: "acme", stored: []string{"acme", "beta"}, org: "acme"},
		"another platform":    {file: &platform.AppFile{Platform: "https://evil.example", Org: "acme"}, stored: []string{"acme"}, code: "E-PUB-026"},
		"nothing stored":      {code: "E-CLI-004"},
		"flag not signed in":  {flag: "beta", code: "E-PUB-023"},
		"another platform+fl": {file: &platform.AppFile{Platform: "https://evil.example", Org: "acme"}, flag: "beta", code: "E-PUB-026"},
	} {
		var f platform.AppFile
		if c.file != nil {
			f = *c.file
		}
		org, err := platform.Choose(here, f, c.file != nil, c.flag, c.stored)
		if c.code == "" {
			require.NoError(t, err, name)
			assert.Equal(t, c.org, org, name)
			continue
		}
		assert.Equal(t, c.code, errs.Code(err), name)
		assert.Contains(t, err.Error(), c.message, name)
		assert.Empty(t, org, name)
	}
}

func TestAppFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	_, ok, err := platform.ReadAppFile(dir)
	require.NoError(t, err)
	assert.False(t, ok, "no file")

	require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: here, Org: "acme"}))
	path := filepath.Join(dir, ".aicoded", "platform.json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.JSONEq(t, `{"platform": "`+here+`", "org": "acme"}`, string(data))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())

	f, ok, err := platform.ReadAppFile(dir)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, platform.AppFile{Platform: here, Org: "acme"}, f)

	require.Error(t, platform.WriteAppFile(dir, platform.AppFile{Platform: here, Org: "Bad_Slug"}))
	require.Error(t, platform.WriteAppFile(dir, platform.AppFile{Org: "acme"}))
}

func TestReadAppFile(t *testing.T) {
	write := func(t *testing.T, content string) string {
		dir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(dir, ".aicoded"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".aicoded", "platform.json"), []byte(content), 0o644))
		return dir
	}
	for name, content := range map[string]string{
		"5 KiB":       `{"platform": "` + here + `", "org": "acme", "x": "` + strings.Repeat("a", 5<<10) + `"}`,
		"not JSON":    `platform: acme`,
		"bad org":     `{"platform": "` + here + `", "org": "Bad_Slug"}`,
		"no platform": `{"org": "acme"}`,
		"two values":  `{"platform": "` + here + `", "org": "acme"} {}`,
	} {
		_, _, err := platform.ReadAppFile(write(t, content))
		require.Error(t, err, name)
		assert.Equal(t, "E-PUB-027", errs.Code(err), name)
		assert.NotContains(t, err.Error(), "Bad_Slug", "the file's content is not quoted")
	}

	outside := write(t, `{"platform": "`+here+`", "org": "acme"}`)
	for name, target := range map[string]string{
		"symlink inside":  "real.json",
		"symlink outside": filepath.Join(outside, ".aicoded", "platform.json"),
	} {
		dir := write(t, `{"platform": "`+here+`", "org": "acme"}`)
		require.NoError(t, os.Rename(filepath.Join(dir, ".aicoded", "platform.json"), filepath.Join(dir, ".aicoded", "real.json")))
		require.NoError(t, os.Symlink(target, filepath.Join(dir, ".aicoded", "platform.json")))
		_, _, err := platform.ReadAppFile(dir)
		assert.Equal(t, "E-PUB-027", errs.Code(err), name)
	}
}

func TestWriteAppFileReplacesSymlink(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "keep.json")
	require.NoError(t, os.WriteFile(outside, []byte("{}"), 0o644))
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".aicoded"), 0o755))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, ".aicoded", "platform.json")))

	require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: here, Org: "acme"}))
	data, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, "{}", string(data))
	f, ok, err := platform.ReadAppFile(dir)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, "acme", f.Org)
}

func TestChoosePagesAgreeWithTheirFixes(t *testing.T) {
	acme := platform.AppFile{Platform: here, Org: "acme"}
	evil := platform.AppFile{Platform: "https://evil.example", Org: "acme"}
	_, several := platform.Choose(here, platform.AppFile{}, false, "", []string{"acme", "beta"})
	_, differs := platform.Choose(here, acme, true, "beta", nil)
	_, foreign := platform.Choose(here, evil, true, "", nil)
	dir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".aicoded"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, ".aicoded", "platform.json"), []byte("{}"), 0o644))
	_, _, bad := platform.ReadAppFile(dir)
	for _, err := range []error{several, differs, foreign, bad} {
		var e *errs.Error
		require.ErrorAs(t, err, &e)
		assert.Equal(t, e.Fix, strings.ReplaceAll(platform.Fix(e.Code), "`", ""), e.Code)
	}
}
