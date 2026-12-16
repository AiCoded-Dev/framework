package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/errs"
)

const (
	icoStart   = "\x00\x00\x01\x00"
	robotsCopy = "pages/assets_gen/root/robots.txt"
	iconCopy   = "pages/assets_gen/root/favicon.ico"
)

// plainApp writes an app with one page and no assets, and returns its folder.
func plainApp(t *testing.T) string {
	return newApp(t, map[string]string{"pages/index.html": doc(`<ssr:access role="*"/><p>Hello</p>`)}).Dir
}

func TestRootFiles(t *testing.T) {
	robots, icon := strings.Repeat("#", 500<<10), icoStart+strings.Repeat("x", 1<<20-len(icoStart))
	for name, c := range map[string]struct {
		dir     string
		changed []string
	}{
		"an app with no other asset": {plainApp(t), []string{"pages/assets_gen.go", iconCopy, robotsCopy}},
		"an app with assets":         {copyApp(t, "app"), []string{iconCopy, robotsCopy}},
	} {
		require.NoError(t, Generate(c.dir), name)
		write(t, c.dir, "pages/robots.txt", robots)
		write(t, c.dir, "pages/icons/site.ico", icon)
		require.NoError(t, os.Symlink(filepath.Join("icons", "site.ico"), filepath.Join(c.dir, "pages", "favicon.ico")))

		res, err := Run(c.dir, Options{})
		require.NoError(t, err, name)
		assert.Equal(t, c.changed, res.Changed, name)
		assert.Subset(t, res.Files, []string{iconCopy, robotsCopy}, name)
		assert.Equal(t, robots, read(t, c.dir, robotsCopy), name)
		assert.Equal(t, icon, read(t, c.dir, iconCopy), name)
	}
}

func TestRootFilesRefused(t *testing.T) {
	outside := t.TempDir()
	write(t, outside, "robots.txt", "User-agent: *\n")
	robots := func(content string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { write(t, dir, "pages/robots.txt", content) }
	}
	icon := func(content string) func(*testing.T, string) {
		return func(t *testing.T, dir string) { write(t, dir, "pages/favicon.ico", content) }
	}
	link := func(target string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			write(t, dir, "deps/x.txt", "User-agent: *\n")
			require.NoError(t, os.Symlink(target, filepath.Join(dir, "pages", "robots.txt")))
		}
	}
	for name, c := range map[string]struct {
		setup func(t *testing.T, dir string)
		want  []string
	}{
		"a folder named robots.txt":  {func(t *testing.T, dir string) { write(t, dir, "pages/robots.txt/x", "x") }, []string{"pages/robots.txt:1"}},
		"a folder named favicon.ico": {func(t *testing.T, dir string) { write(t, dir, "pages/favicon.ico/x", "x") }, []string{"pages/favicon.ico:1"}},
		"a link out of the app":      {link(filepath.Join(outside, "robots.txt")), []string{"pages/robots.txt:1"}},
		"a link to deps":             {link("../deps/x.txt"), []string{"pages/robots.txt:1"}},
		"a link to nothing":          {link("nowhere.txt"), []string{"pages/robots.txt:1"}},
		"not UTF-8":                  {robots("\xff"), []string{"pages/robots.txt:1"}},
		"a large robots.txt":         {robots(strings.Repeat("#", 500<<10+1)), []string{"pages/robots.txt:1"}},
		"a PNG":                      {icon("\x89PNG\r\n\x1a\n"), []string{"pages/favicon.ico:1"}},
		"an empty icon":              {icon(""), []string{"pages/favicon.ico:1"}},
		"a large icon":               {icon(icoStart + strings.Repeat("x", 1<<20+1-len(icoStart))), []string{"pages/favicon.ico:1"}},
		"both": {func(t *testing.T, dir string) { robots("\xff")(t, dir); icon("")(t, dir) },
			[]string{"pages/favicon.ico:1", "pages/robots.txt:1"}},
	} {
		dir := plainApp(t)
		c.setup(t, dir)
		_, err := Run(dir, Options{})
		var d Diagnostics
		require.ErrorAs(t, err, &d, name)
		var got []string
		for _, e := range d {
			assert.Equal(t, "E-GEN-058", errs.Code(e), name)
			got = append(got, e.Pos)
		}
		assert.Equal(t, c.want, got, name)
		assert.NoDirExists(t, filepath.Join(dir, "pages", "assets_gen"), name)
	}
}

func TestRootFileTooLarge(t *testing.T) {
	dir := plainApp(t)
	write(t, dir, "pages/robots.txt", strings.Repeat("#", 500<<10+1))
	write(t, dir, "pages/favicon.ico", icoStart+strings.Repeat("x", 1<<20))
	err := Generate(dir)
	require.ErrorContains(t, err, "pages/robots.txt is larger than 500 KiB")
	require.ErrorContains(t, err, "pages/favicon.ico is larger than 1 MiB")
}

func TestRootFileGone(t *testing.T) {
	dir := plainApp(t)
	write(t, dir, "pages/robots.txt", "User-agent: *\n")
	require.NoError(t, Generate(dir))
	require.NoError(t, os.Remove(filepath.Join(dir, "pages", "robots.txt")))

	_, err := Run(dir, Options{Frozen: true})
	require.ErrorContains(t, err, robotsCopy+" should not exist")
	require.NoError(t, Generate(dir))
	assert.NoFileExists(t, filepath.Join(dir, filepath.FromSlash(robotsCopy)))
}
