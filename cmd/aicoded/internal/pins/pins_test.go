package pins_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/pins"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/manifest"
)

var stores = []string{"photos", "snapshots"}

func pin(store, name string, digit byte) manifest.Pin {
	return manifest.Pin{Store: store, Name: name, Size: 2, SHA256: strings.Repeat(string(digit), 64)}
}

func TestLoadMissing(t *testing.T) {
	p, err := pins.Load(t.TempDir(), stores)
	require.NoError(t, err)
	assert.Equal(t, pins.New(), p)
	assert.Equal(t, 1, p.Version)
}

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	p := pins.New()
	require.NoError(t, p.Put(pin("snapshots", "b.bin", '1')))
	require.NoError(t, p.Put(pin("photos", "a.jpg", '2')))
	require.NoError(t, pins.Save(dir, p.Pins))

	got, err := pins.Load(dir, stores)
	require.NoError(t, err)
	assert.Equal(t, []manifest.Pin{pin("photos", "a.jpg", '2'), pin("snapshots", "b.bin", '1')}, got.Files, "sorted")
	entries, err := os.ReadDir(filepath.Join(dir, ".aicoded"))
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temporary file is left")
}

func TestPut(t *testing.T) {
	p := pins.New()
	require.NoError(t, p.Put(pin("photos", "a.jpg", '1')))
	require.NoError(t, p.Put(pin("photos", "a.jpg", '1')), "the same content again")
	err := p.Put(pin("photos", "a.jpg", '2'))
	assert.Equal(t, "E-FILE-005", errs.Code(err))
	assert.Contains(t, err.Error(), `"a.jpg" in the store "photos" is pinned with other content`)
	assert.Len(t, p.Files, 1)
}

func TestRemove(t *testing.T) {
	p := pins.New()
	require.NoError(t, p.Put(pin("photos", "a.jpg", '1')))
	assert.False(t, p.Remove("snapshots", "a.jpg"))
	assert.True(t, p.Remove("photos", "a.jpg"))
	assert.Empty(t, p.Files)
}

func TestLoadRefusesALink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "files.json")
	require.NoError(t, os.WriteFile(outside, []byte(`{"version": 1, "files": []}`), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".aicoded"), 0o700))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, manifest.PinsFile)))

	_, err := pins.Load(dir, stores)
	assert.Equal(t, "E-FILE-004", errs.Code(err))
	assert.Contains(t, err.Error(), "the file is not a regular file")
}

func TestSaveReplacesALink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "files.json")
	require.NoError(t, os.WriteFile(outside, []byte("kept"), 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, ".aicoded"), 0o700))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, manifest.PinsFile)))

	require.NoError(t, pins.Save(dir, pins.New().Pins))
	data, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, "kept", string(data), "the link's target is untouched")
	info, err := os.Lstat(filepath.Join(dir, manifest.PinsFile))
	require.NoError(t, err)
	assert.True(t, info.Mode().IsRegular())
}

func TestLoadAll(t *testing.T) {
	dir := t.TempDir()
	p := pins.New()
	require.NoError(t, p.Put(pin("gone", "a.bin", '1')))
	require.NoError(t, pins.Save(dir, p.Pins))

	_, err := pins.Load(dir, stores)
	assert.Equal(t, "E-FILE-004", errs.Code(err))
	got, err := pins.LoadAll(dir)
	require.NoError(t, err)
	assert.Equal(t, p, got)
}
