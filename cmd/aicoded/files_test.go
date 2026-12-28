package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/dev"
	"aicoded.dev/framework/cmd/aicoded/internal/pins"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/manifest"
)

// filesApp makes a new folder the current one and the app demo, which declares the file store
// snapshots, and returns the folder.
func filesApp(t *testing.T) string {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aicoded.yaml"),
		[]byte("app: demo\naudience: {internal: [everyone]}\ndata:\n  - source: filestore:snapshots\n"), 0o600))
	t.Chdir(dir)
	return dir
}

// signedInFiles is signedIn with the app demo, which the person owns, in the current folder.
func signedInFiles(t *testing.T) (*platformtest.Platform, string, func(args ...string) (int, string, string)) {
	p, aicoded := signedIn(t)
	wait := resumeWait
	resumeWait = time.Millisecond
	t.Cleanup(func() { resumeWait = wait })
	p.AddApp("demo", platformtest.Email)
	return p, filesApp(t), aicoded
}

// dataFile writes size random bytes into a new file and returns its path and bytes.
func dataFile(t *testing.T, size int) (string, []byte) {
	data := make([]byte, size)
	_, _ = rand.Read(data)
	path := filepath.Join(t.TempDir(), "data.bin")
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path, data
}

func hexSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// devFile returns the path of name in the store snapshots of demo in the aicoded dev of dir.
func devFile(t *testing.T, dir, name string) string {
	state, err := dev.StatePath(dir)
	require.NoError(t, err)
	return filepath.Join(state, "files", "demo", "snapshots", filepath.FromSlash(name))
}

func pinned(t *testing.T, dir string) []manifest.Pin {
	p, err := pins.Load(dir, []string{"snapshots"})
	require.NoError(t, err)
	return p.Files
}

func TestPutUploadsAndPins(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	path, data := dataFile(t, 20<<20)
	sha := hexSHA(data)

	code, out, errOut := aicoded("files", "put", "snapshots", path, "2026/cells.bin")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Data file 2026/cells.bin (20.0 MiB, sha256 "+sha+") is in the uploads of demo.\n"+
		"Copied it into the aicoded dev store and pinned it in .aicoded/files.json. Commit the file and publish: "+
		"the preview, then the release, copies it into the store snapshots.\n", out)
	assert.Equal(t, []int{0, 1, 2}, p.PartRequests())
	assert.Equal(t, data, p.UploadedData("demo", sha))
	assert.Equal(t, []manifest.Pin{{Store: "snapshots", Name: "2026/cells.bin", Size: 20 << 20, SHA256: sha}}, pinned(t, dir))
	got, err := os.ReadFile(devFile(t, dir, "2026/cells.bin"))
	require.NoError(t, err)
	assert.Equal(t, data, got)
}

func TestPutResumesInOneRun(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	path, data := dataFile(t, 20<<20)
	p.DropPart(1, 1)

	code, _, errOut := aicoded("files", "put", "snapshots", path, "cells.bin")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, []int{0, 1, 1, 2}, p.PartRequests(), "the run starts again from the first part the platform does not hold")
	assert.Equal(t, data, p.UploadedData("demo", hexSHA(data)), "each part stored once")
	assert.Len(t, pinned(t, dir), 1)
}

func TestPutResumesAfterKill(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	path, data := dataFile(t, 20<<20)
	p.DropPart(1, 5)

	code, _, errOut := aicoded("files", "put", "snapshots", path, "cells.bin")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "run aicoded files put again: it continues from the first part the platform does not hold\n")
	assert.Equal(t, []int{0, 1, 1, 1, 1, 1}, p.PartRequests(), "at most 5 tries in a run")
	assert.NoFileExists(t, filepath.Join(dir, manifest.PinsFile))

	code, _, errOut = aicoded("files", "put", "snapshots", path, "cells.bin")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, []int{1, 2}, p.PartRequests()[6:], "the second run sends parts 2 and 3 only")
	assert.Equal(t, data, p.UploadedData("demo", hexSHA(data)))
	assert.Len(t, pinned(t, dir), 1)
}

func TestPutChangedWhileSent(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	path, _ := dataFile(t, 20<<20)
	p.OnPart(func(n int) {
		if n == 0 {
			require.NoError(t, os.Truncate(path, 10<<20))
		}
	})

	code, _, errOut := aicoded("files", "put", "snapshots", path, "cells.bin")
	assert.Equal(t, 1, code)
	assert.Equal(t, path+" changed while it was read\n", errOut)
	assert.Equal(t, []int{0}, p.PartRequests())
	assert.NoFileExists(t, filepath.Join(dir, manifest.PinsFile))
}

func TestPutKeepsPinsWrittenMeanwhile(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	path, data := dataFile(t, 1000)
	other := manifest.Pin{Store: "snapshots", Name: "other.bin", Size: 1, SHA256: strings.Repeat("0", 64)}
	p.OnPart(func(int) { require.NoError(t, pins.Save(dir, manifest.Pins{Version: 1, Files: []manifest.Pin{other}})) })

	code, _, errOut := aicoded("files", "put", "snapshots", path, "cells.bin")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, []manifest.Pin{{Store: "snapshots", Name: "cells.bin", Size: 1000, SHA256: hexSHA(data)}, other}, pinned(t, dir))

	path, _ = dataFile(t, 1000)
	clash := manifest.Pin{Store: "snapshots", Name: "new.bin", Size: 1000, SHA256: strings.Repeat("1", 64)}
	p.OnPart(func(int) { require.NoError(t, pins.Save(dir, manifest.Pins{Version: 1, Files: []manifest.Pin{clash}})) })
	code, _, errOut = aicoded("files", "put", "snapshots", path, "new.bin")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-FILE-005: \"new.bin\" in the store \"snapshots\" is pinned with other content")
	assert.Equal(t, []manifest.Pin{clash}, pinned(t, dir))
}

func TestPutDevStoreLinkReplaced(t *testing.T) {
	_, aicoded := fakePlatform(t)
	dir := filesApp(t)
	path, data := dataFile(t, 10)
	outside := filepath.Join(t.TempDir(), "outside.bin")
	require.NoError(t, os.WriteFile(outside, []byte("kept"), 0o600))
	target := devFile(t, dir, "cells.bin")
	require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o700))
	require.NoError(t, os.Symlink(outside, target))

	code, _, errOut := aicoded("files", "put", "--local", "snapshots", path, "cells.bin")
	require.Equal(t, 0, code, errOut)
	got, err := os.ReadFile(outside)
	require.NoError(t, err)
	assert.Equal(t, "kept", string(got), "the link's target is untouched")
	info, err := os.Lstat(target)
	require.NoError(t, err)
	assert.True(t, info.Mode().IsRegular())
	got, err = os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, data, got)
}

func TestPutDevStoreFolderLinkRefused(t *testing.T) {
	_, aicoded := fakePlatform(t)
	dir := filesApp(t)
	path, _ := dataFile(t, 10)
	outside := t.TempDir()
	link := filepath.Dir(devFile(t, dir, "sub/cells.bin"))
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
	require.NoError(t, os.Symlink(outside, link))

	code, _, _ := aicoded("files", "put", "--local", "snapshots", path, "sub/cells.bin")
	assert.Equal(t, 1, code)
	entries, err := os.ReadDir(outside)
	require.NoError(t, err)
	assert.Empty(t, entries, "nothing is written outside the store")
	assert.NoFileExists(t, filepath.Join(dir, manifest.PinsFile))
}

func TestPutSkipsFinishedUpload(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	path, data := dataFile(t, 1000)
	p.AddFileUpload("demo", data, 1)

	code, out, errOut := aicoded("files", "put", "snapshots", path, "cells.bin")
	require.Equal(t, 0, code, errOut)
	assert.Contains(t, out, "is in the uploads of demo")
	assert.Empty(t, p.PartRequests())
	assert.Len(t, pinned(t, dir), 1)
}

func TestPutRefusedBeforeDevCopy(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	path, _ := dataFile(t, 1000)
	p.RefuseFileUpload(http.StatusConflict, "conflict", "E-PUB-033", `an earlier publish pinned other data as "cells.bin" in the store snapshots`)

	code, out, errOut := aicoded("files", "put", "snapshots", path, "cells.bin")
	assert.Equal(t, 1, code)
	assert.Empty(t, out)
	assert.Equal(t, "E-PUB-033: an earlier publish pinned other data as \"cells.bin\" in the store snapshots\n"+
		"  fix: pin the new data under a new name\n  docs: https://aicoded.dev/docs/errors/E-PUB-033\n", errOut)
	assert.NoFileExists(t, devFile(t, dir, "cells.bin"))
	assert.NoFileExists(t, filepath.Join(dir, manifest.PinsFile))
}

func TestPutLocal(t *testing.T) {
	p, aicoded := fakePlatform(t)
	dir := filesApp(t)
	path, data := dataFile(t, 1000)

	code, out, errOut := aicoded("files", "put", "--local", "snapshots", path, "cells.bin")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Data file cells.bin (1000 B, sha256 "+hexSHA(data)+") is only in the aicoded dev store: it is not uploaded.\n"+
		"Pinned it in .aicoded/files.json. Run aicoded files put without --local before you publish.\n", out)
	assert.Zero(t, p.Requests("/v1/apps/demo/uploads"))
	assert.Len(t, pinned(t, dir), 1)
	assert.FileExists(t, devFile(t, dir, "cells.bin"))

	code, out, errOut = aicoded("files", "ls")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Data files in .aicoded/files.json:\n  snapshots  cells.bin  1000 B  "+hexSHA(data)+"\n"+
		"Sign in to see whether each one is uploaded: aicoded login.\n", out)
}

func TestPutDevFolderAbove(t *testing.T) {
	_, aicoded := fakePlatform(t)
	dir := filesApp(t)
	workspace := filepath.Dir(dir)
	path, _ := dataFile(t, 1000)

	code, _, errOut := aicoded("files", "put", "--local", "--dev", "..", "snapshots", path, "cells.bin")
	require.Equal(t, 0, code, errOut)
	assert.FileExists(t, devFile(t, workspace, "cells.bin"))
	assert.NoFileExists(t, devFile(t, dir, "cells.bin"))
}

func TestPutDevFolderNotAbove(t *testing.T) {
	_, aicoded := fakePlatform(t)
	dir := filesApp(t)
	other := t.TempDir()
	path, _ := dataFile(t, 1000)

	code, _, errOut := aicoded("files", "put", "--local", "--dev", other, "snapshots", path, "cells.bin")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "is neither the app's folder nor a folder above it")
	assert.Empty(t, pinned(t, dir))
	assert.NoFileExists(t, devFile(t, other, "cells.bin"))
}

func TestPutPinnedWithOtherContent(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	path, _ := dataFile(t, 1000)
	other := manifest.Pin{Store: "snapshots", Name: "cells.bin", Size: 1000, SHA256: strings.Repeat("0", 64)}
	require.NoError(t, pins.Save(dir, manifest.Pins{Version: 1, Files: []manifest.Pin{other}}))

	code, _, errOut := aicoded("files", "put", "snapshots", path, "cells.bin")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-FILE-005: \"cells.bin\" in the store \"snapshots\" is pinned with other content in .aicoded/files.json\n")
	assert.Zero(t, p.Requests("/v1/apps/demo/uploads"))
	assert.Equal(t, []manifest.Pin{other}, pinned(t, dir))
}

// The data files of a new site may be pinned before aicoded generate has written its open pages,
// but not those of a site with no such page.
func TestFilesBeforeGenerate(t *testing.T) {
	_, aicoded := fakePlatform(t)
	dir := filesApp(t)
	write := func(rel, data string) { require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte(data), 0o600)) }
	write("aicoded.yaml", "app: demo\naudience: {public: true, internal: [everyone]}\ndata:\n  - source: filestore:snapshots\n")
	write("go.mod", "module demo\n\ngo 1.26.0\n")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "pages"), 0o750))
	path, _ := dataFile(t, 10)
	for role, want := range map[string]string{"public": "", "*": "E-MAN-029"} {
		write("pages/index.html", `<!doctype html><html><head><ssr:access role="`+role+`"/></head></html>`)
		for _, args := range [][]string{{"put", "--local", "snapshots", path, "a.bin"}, {"ls"}, {"rm", "snapshots", "a.bin"}} {
			code, _, errOut := aicoded(append([]string{"files"}, args...)...)
			if want == "" {
				assert.Equal(t, 0, code, errOut)
				continue
			}
			assert.Equal(t, 1, code, args)
			assert.Contains(t, errOut, want, args)
		}
	}
}

func TestPutUndeclaredStore(t *testing.T) {
	p, _, aicoded := signedInFiles(t)
	path, _ := dataFile(t, 10)

	code, _, errOut := aicoded("files", "put", "photos", path, "a.jpg")
	assert.Equal(t, 1, code)
	assert.Equal(t, "E-MAN-011: the store \"photos\" is not declared in aicoded.yaml\n"+
		"  fix: add `- source: filestore:photos` to `data` in `aicoded.yaml`\n  docs: https://aicoded.dev/docs/errors/E-MAN-011\n", errOut)
	assert.Zero(t, p.Requests("/v1/apps/demo/uploads"))
}

func TestPutBadName(t *testing.T) {
	_, _, aicoded := signedInFiles(t)
	path, _ := dataFile(t, 10)

	code, _, errOut := aicoded("files", "put", "snapshots", path, "../cells.bin")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-FILE-001: \"../cells.bin\" is not a valid file name in a store")
}

func TestPutTooLarge(t *testing.T) {
	p, _, aicoded := signedInFiles(t)
	path := filepath.Join(t.TempDir(), "big.bin")
	f, err := os.Create(path)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(manifest.MaxPinSize+1))
	require.NoError(t, f.Close())

	code, _, errOut := aicoded("files", "put", "snapshots", path, "big.bin")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-FILE-002: "+path+" is 1073741825 bytes, over 1 GiB, the most a data file holds\n")
	assert.Zero(t, p.Requests("/v1/apps/demo/uploads"))
}

func TestLsStates(t *testing.T) {
	p, dir, aicoded := signedInFiles(t)
	uploaded, partly, missing := []byte("uploaded"), make([]byte, platformtest.PartSize+1), []byte("missing")
	p.AddFileUpload("demo", uploaded, 1)
	p.AddFileUpload("demo", partly, 1)
	pin := func(name string, data []byte) manifest.Pin {
		return manifest.Pin{Store: "snapshots", Name: name, Size: int64(len(data)), SHA256: hexSHA(data)}
	}
	require.NoError(t, pins.Save(dir, manifest.Pins{Version: 1, Files: []manifest.Pin{pin("a.bin", uploaded), pin("b.bin", partly), pin("c.bin", missing)}}))

	code, out, errOut := aicoded("files", "ls")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Data files in .aicoded/files.json:\n"+
		"  snapshots  a.bin  8 B  "+hexSHA(uploaded)+"  uploaded\n"+
		"  snapshots  b.bin  8.0 MiB  "+hexSHA(partly)+"  uploading (1 of 2 parts)\n"+
		"  snapshots  c.bin  7 B  "+hexSHA(missing)+"  missing\n", out)
}

func TestLsUploads(t *testing.T) {
	p, _, aicoded := signedInFiles(t)
	code, out, errOut := aicoded("files", "ls", "--uploads")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "The uploads of demo hold nothing.\n", out)

	kept, partly := []byte("kept"), make([]byte, platformtest.PartSize+1)
	p.AddFileUpload("demo", kept, 1, "live", "release rel_aaaaaaaaaaaaaaaaaaaaaaaaaa")
	p.AddFileUpload("demo", partly, 1)
	code, out, errOut = aicoded("files", "ls", "--uploads")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Uploads of demo:\n"+
		"  "+hexSHA(kept)+"  4 B  uploaded  kept by live, release rel_aaaaaaaaaaaaaaaaaaaaaaaaaa\n"+
		"  "+hexSHA(partly)+"  8.0 MiB  uploading (1 of 2 parts)  kept by nothing\n", out)
}

func TestRmOnlyUnpins(t *testing.T) {
	_, aicoded := fakePlatform(t)
	dir := filesApp(t)
	path, _ := dataFile(t, 10)
	code, _, errOut := aicoded("files", "put", "--local", "snapshots", path, "cells.bin")
	require.Equal(t, 0, code, errOut)

	code, out, errOut := aicoded("files", "rm", "snapshots", "cells.bin")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Unpinned cells.bin in the store snapshots in .aicoded/files.json; commit the file and publish. "+
		"The store keeps the data file until the app removes it with filestore.Remove.\n", out)
	assert.Empty(t, pinned(t, dir))
	assert.FileExists(t, devFile(t, dir, "cells.bin"), "the store keeps it")

	code, _, errOut = aicoded("files", "rm", "snapshots", "cells.bin")
	assert.Equal(t, 1, code)
	assert.Equal(t, "aicoded files rm: cells.bin in the store snapshots is not pinned in .aicoded/files.json\n", errOut)
	gone := manifest.Pin{Store: "gone", Name: "a.bin", Size: 1, SHA256: strings.Repeat("0", 64)}
	require.NoError(t, pins.Save(dir, manifest.Pins{Version: 1, Files: []manifest.Pin{gone, {Store: "old", Name: "b.bin", Size: 1, SHA256: gone.SHA256}}}))
	code, _, errOut = aicoded("files", "rm", "gone", "a.bin")
	require.Equal(t, 0, code, errOut, "a store no longer declared")
	p, err := pins.LoadAll(dir)
	require.NoError(t, err)
	assert.Equal(t, []manifest.Pin{{Store: "old", Name: "b.bin", Size: 1, SHA256: gone.SHA256}}, p.Files)
}

func TestDropInUse(t *testing.T) {
	p, _, aicoded := signedInFiles(t)
	kept, free := []byte("kept"), []byte("free")
	p.AddFileUpload("demo", kept, 1, "live")
	p.AddFileUpload("demo", free, 1)

	code, _, errOut := aicoded("files", "drop", hexSHA(kept))
	assert.Equal(t, 1, code)
	assert.Equal(t, "E-PUB-032: the upload is still in use: kept by live\n"+
		"  fix: drop an upload that nothing keeps instead, or wait: once nothing keeps this one, the platform deletes it by itself 30 days after it was last pinned\n"+
		"  docs: https://aicoded.dev/docs/errors/E-PUB-032\n", errOut)

	code, out, errOut := aicoded("files", "drop", hexSHA(free))
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Dropped the upload "+hexSHA(free)+" from the uploads of demo.\n", out)

	code, _, errOut = aicoded("files", "drop", "abc")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, `"abc" is not a sha256, which is 64 of 0-9 and a-f`)
}

func TestStatusShowsPreviewTrouble(t *testing.T) {
	p, aicoded := signedIn(t)
	p.AddApp("demo", platformtest.Email)
	id, other := p.AddPublish("demo"), p.AddPublish("demo")
	code, _, errOut := aicoded("preview", id)
	require.Equal(t, 0, code, errOut)
	p.PreviewTrouble("demo", "E-RUN-024: the store snapshots holds other content under cells.bin")

	code, out, errOut := aicoded("status", id)
	require.Equal(t, 0, code, errOut)
	assert.True(t, strings.HasSuffix(out, "Preview trouble: E-RUN-024: the store snapshots holds other content under cells.bin\n"), out)

	code, out, errOut = aicoded("status", "--json", id)
	require.Equal(t, 0, code, errOut)
	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	assert.Equal(t, "E-RUN-024: the store snapshots holds other content under cells.bin", got["preview_trouble"])
	assert.Equal(t, id, got["id"])

	code, out, errOut = aicoded("status", other)
	require.Equal(t, 0, code, errOut)
	assert.NotContains(t, out, "Preview trouble")
	code, out, errOut = aicoded("status", "--json", other)
	require.Equal(t, 0, code, errOut)
	assert.NotContains(t, out, "preview_trouble")
}
