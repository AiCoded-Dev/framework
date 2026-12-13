package manifest_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/manifest"
)

const (
	helloSHA = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	cellsSHA = "57104c57fbe0d1c944620f06ca6f5f1e26fc87025ad368e9327743b8975e4d49"
)

var (
	stores    = []string{"docs", "snapshots"}
	validPins = []manifest.Pin{
		{Store: "docs", Name: "a.txt", Size: 5, SHA256: helloSHA},
		{Store: "snapshots", Name: "releases/1/cells.bin", Size: 537182208, SHA256: cellsSHA},
	}
)

func pin(store, name string, size int64) manifest.Pin {
	return manifest.Pin{Store: store, Name: name, Size: size, SHA256: helloSHA}
}

func encode(t *testing.T, version int, files ...manifest.Pin) []byte {
	t.Helper()
	data, err := json.Marshal(manifest.Pins{Version: version, Files: files})
	require.NoError(t, err)
	return data
}

func many(n int, size int64) []manifest.Pin {
	var files []manifest.Pin
	for i := range n {
		files = append(files, pin("docs", fmt.Sprintf("f%04d", i), size))
	}
	return files
}

func padded(t *testing.T, size int) []byte {
	data := encode(t, 1, validPins...)
	return append(data, bytes.Repeat([]byte(" "), size-len(data))...)
}

func TestReadPins(t *testing.T) {
	p, err := manifest.ReadPins(encode(t, 1, validPins...), stores)
	require.NoError(t, err)
	assert.Equal(t, manifest.Pins{Version: 1, Files: validPins}, p)
	_, err = manifest.ReadPins(padded(t, manifest.MaxPinsBytes), stores)
	require.NoError(t, err, "a file of exactly 256 KiB")
	p, err = manifest.ReadPins([]byte(`{"version":1,"files":[{"store":"docs","name":"\ud83d\ude00","size":1,"sha256":"`+helloSHA+`"}]}`), stores)
	require.NoError(t, err, "a surrogate pair")
	assert.Equal(t, "\U0001F600", p.Files[0].Name)
	p, err = manifest.ReadPins([]byte(`{"version":1,"files":[]}`), stores)
	require.NoError(t, err, "an empty list")
	assert.Empty(t, p.Files)

	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"unknown key":       {[]byte(`{"version":1,"files":[],"extra":1}`), `unknown key "extra"`},
		"unknown pin key":   {[]byte(`{"version":1,"files":[{"store":"docs","mode":1}]}`), `unknown key "mode"`},
		"key in other case": {[]byte(`{"Version":1,"files":[]}`), `unknown key "Version"`},
		"key twice":         {[]byte(`{"version":1,"version":1,"files":[]}`), `the key "version" twice`},
		"trailing data":     {[]byte(`{"version":1,"files":[]} {}`), "not valid JSON"},
		"invalid UTF-8":     {[]byte("{\"version\":1,\"files\":[{\"store\":\"docs\",\"name\":\"a\xff\"}]}"), "not valid UTF-8"},
		"lone surrogate":    {[]byte(`{"version":1,"files":[{"store":"docs","name":"a\udc00","size":1}]}`), "lone UTF-16 surrogate"},
		"half a pair":       {[]byte(`{"version":1,"files":[{"store":"docs","name":"a\ud83d\u0041","size":1}]}`), "lone UTF-16 surrogate"},
		"not an object":     {[]byte(`null`), "the file is not a JSON object"},
		"files missing":     {[]byte(`{"version":1}`), "files must be a list"},
		"files null":        {[]byte(`{"version":1,"files":null}`), "files must be a list"},
		"null entry":        {[]byte(`{"version":1,"files":[null]}`), "files[0] is not an object"},
		"version 2":         {encode(t, 2, validPins...), "the version is 2, not 1"},
		"size 0":            {encode(t, 1, pin("docs", "a", 0)), "files[0]: the size is 0"},
		"negative size":     {encode(t, 1, pin("docs", "a", -1)), "files[0]: the size is -1"},
		"size over 1 GiB":   {encode(t, 1, pin("docs", "a", 1<<30+1)), "files[0]: the size 1073741825 is over 1 GiB"},
		"over 10 GiB":       {encode(t, 1, many(11, 1<<30)...), "more than 10 GiB in all"},
		"1001 files":        {encode(t, 1, many(1001, 1)...), "more than 1000 files"},
		"over 256 KiB":      {padded(t, manifest.MaxPinsBytes+1), "more than 256 KiB"},
		"pinned twice":      {encode(t, 1, pin("docs", "a", 1), pin("docs", "a", 1)), `files[1]: the store "docs" and name "a" are pinned twice`},
		"unsorted names":    {encode(t, 1, pin("docs", "b", 1), pin("docs", "a", 1)), "files[1]: not sorted by store, then name"},
		"unsorted stores":   {encode(t, 1, pin("snapshots", "a", 1), pin("docs", "b", 1)), "files[1]: not sorted by store, then name"},
		"upper-case hex":    {encode(t, 1, manifest.Pin{Store: "docs", Name: "a", Size: 1, SHA256: strings.ToUpper(helloSHA)}), "files[0]: sha256 is not 64 lower-case hex digits"},
		"63 hex digits":     {encode(t, 1, manifest.Pin{Store: "docs", Name: "a", Size: 1, SHA256: helloSHA[:63]}), "files[0]: sha256 is not 64 lower-case hex digits"},
		"undeclared store":  {encode(t, 1, pin("x", "a", 1)), `files[0]: the store "x" is not declared in aicoded.yaml`},
		"name .":            {encode(t, 1, pin("docs", ".", 1)), `files[0]: the name "." is not valid: it is the store itself`},
		"name ..":           {encode(t, 1, pin("docs", "..", 1)), `files[0]: the name ".." is not valid`},
		"name a/../b":       {encode(t, 1, pin("docs", "a/../b", 1)), `files[0]: the name "a/../b" is not valid`},
		"temporary name":    {encode(t, 1, pin("docs", "x/.aicoded-tmp-y", 1)), "starts with .aicoded-tmp-"},
		"1025 bytes":        {encode(t, 1, pin("docs", strings.Repeat("a/", 512)+"a", 1)), "longer than 1024 bytes"},
		"element 256 bytes": {encode(t, 1, pin("docs", strings.Repeat("e", 256), 1)), "longer than 255 bytes"},
		"control character": {encode(t, 1, pin("docs", "a\tb", 1)), "control character"},
	} {
		_, err := manifest.ReadPins(tc.data, stores)
		require.ErrorContains(t, err, "E-FILE-004: ", name)
		assert.ErrorContains(t, err, tc.want, name)
	}
}

func TestPinsSHA256(t *testing.T) {
	const want = "59f3e4c864408171e23bc40b718bcb6104e87624c394038d466ae78820d1cffa"
	assert.Equal(t, want, manifest.PinsSHA256(validPins))
	assert.Equal(t, want, manifest.PinsSHA256([]manifest.Pin{validPins[1], validPins[0]}), "the order does not matter")
	assert.Empty(t, manifest.PinsSHA256(nil))
}

func TestCheckPinsSHA256(t *testing.T) {
	got, err := manifest.CheckPinsSHA256(validPins, stores)
	require.NoError(t, err)
	assert.Equal(t, manifest.PinsSHA256(validPins), got)
	got, err = manifest.CheckPinsSHA256(nil, stores)
	require.NoError(t, err)
	assert.Empty(t, got)

	// "a\tb" in docs would hash as the store "docs\ta", name "b".
	for name, files := range map[string][]manifest.Pin{
		"tab in a name":    {pin("docs", "a\tb", 1)},
		"newline in name":  {pin("docs", "a\n", 1)},
		"undeclared store": {pin("x", "a", 1)},
		"unsorted":         {pin("docs", "b", 1), pin("docs", "a", 1)},
		"duplicate":        {pin("docs", "a", 1), pin("docs", "a", 1)},
		"size 0":           {pin("docs", "a", 0)},
		"upper-case hex":   {{Store: "docs", Name: "a", Size: 1, SHA256: strings.ToUpper(helloSHA)}},
		"1001 files":       many(1001, 1),
		"over 10 GiB":      many(11, 1<<30),
	} {
		_, err := manifest.CheckPinsSHA256(files, stores)
		require.ErrorContains(t, err, "E-FILE-004: ", name)
	}
}

func TestMarshalPinsRoundTrip(t *testing.T) {
	in := manifest.Pins{Version: 1, Files: []manifest.Pin{validPins[1], validPins[0]}}
	data, err := manifest.MarshalPins(in)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(data), "{\n  \"version\": 1,\n  \"files\": [\n"), string(data))
	assert.True(t, strings.HasSuffix(string(data), "}\n"))
	p, err := manifest.ReadPins(data, stores)
	require.NoError(t, err)
	assert.Equal(t, validPins, p.Files)
	assert.Equal(t, validPins[1], in.Files[0], "the input is not changed")

	data, err = manifest.MarshalPins(manifest.Pins{Version: 1})
	require.NoError(t, err)
	assert.Contains(t, string(data), `"files": []`)
}

func TestCheckFileName(t *testing.T) {
	for _, name := range []string{"a", "a/b.txt", ".hidden", "a/.aicoded-tmp", strings.Repeat("e", 255), strings.Repeat("a/", 511) + "aa"} {
		require.NoError(t, manifest.CheckFileName(name), name)
	}
	for _, name := range []string{".", "../x", "/etc/passwd", "a/../../x", "", "a//b", "a/", ".aicoded-tmp-x", "a/.aicoded-tmp-y",
		"a/.aicoded-tmp-z/b", "a\x00b", "a\nb", "a/\x7f", strings.Repeat("a", 256), strings.Repeat("a/", 512) + "a"} {
		err := manifest.CheckFileName(name)
		require.Error(t, err, "%q", name)
		assert.True(t, strings.HasPrefix(err.Error(), "E-FILE-001: "), err.Error())
	}
}
