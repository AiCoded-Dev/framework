package platform_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
	"aicoded.dev/framework/internal/errs"
)

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"":                              "https://api.aicoded.cloud",
		"https://api.acme.example/":     "https://api.acme.example",
		"https://API.acme.example":      "https://api.acme.example",
		"http://127.0.0.1:8080":         "http://127.0.0.1:8080",
		"https://api.acme.example:443":  "https://api.acme.example",
		"https://API.acme.example:443/": "https://api.acme.example",
		"https://api.acme.example:8443": "https://api.acme.example:8443",
		"https://[2001:db8::1]:443":     "https://[2001:db8::1]",
	} {
		t.Setenv("AICODED_PLATFORM", in)
		got, err := platform.Address()
		require.NoError(t, err, in)
		assert.Equal(t, want, got)
	}
}

func TestAddressRefused(t *testing.T) {
	for _, in := range []string{"http://api.acme.example", "http://localhost:8080", "http://127.0.0.1", "http://127.0.0.1:0",
		"http://127.0.0.1:080", "https://ana:secret@api.acme.example", "https://api.acme.example/v1", "https://api.acme.example?a=b",
		"https://api.acme.example#a", "https://api.acme.example:", "https://api.acme.example:0443", "ftp://api.acme.example", "api.acme.example", "https:secret"} {
		t.Setenv("AICODED_PLATFORM", in)
		_, err := platform.Address()
		assert.Equal(t, "E-CLI-005", errs.Code(err), in)
		assert.NotContains(t, err.Error(), "secret", "the value may hold a password")
	}
}

func TestCredentials(t *testing.T) {
	home := testhome.Set(t)
	cr, err := platform.Load("https://a.example", "acme")
	require.NoError(t, err)
	assert.Equal(t, platform.Credentials{}, cr, "signed out")

	require.NoError(t, platform.Save("https://a.example", acme))
	require.NoError(t, platform.Save("http://127.0.0.1:8080", beta))
	cr, err = platform.Load("https://a.example", "acme")
	require.NoError(t, err)
	assert.Equal(t, acme, cr)

	path := filepath.Join(home, ".config", "aicoded", "credentials.json")
	assertMode(t, 0o600, path)
	assertMode(t, 0o700, filepath.Dir(path))
	assertMode(t, 0o600, filepath.Join(filepath.Dir(path), "credentials.lock"))

	require.NoError(t, platform.Delete("https://a.example", "acme"))
	cr, err = platform.Load("https://a.example", "acme")
	require.NoError(t, err)
	assert.Equal(t, platform.Credentials{}, cr)
	cr, err = platform.Load("http://127.0.0.1:8080", "beta")
	require.NoError(t, err)
	assert.Equal(t, beta, cr, "each platform has its own")
	require.NoError(t, platform.Delete("http://127.0.0.1:8080", "beta"))
	assert.NoFileExists(t, path)
	require.NoError(t, platform.Delete("http://127.0.0.1:8080", "beta"))
}

var (
	at   = time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)
	acme = platform.Credentials{Org: "acme", AccessToken: "aicoded_at_a", RefreshToken: "aicoded_rt_a", Expires: at}
	beta = platform.Credentials{Org: "beta", AccessToken: "aicoded_at_b", RefreshToken: "aicoded_rt_b", Expires: at}
)

// rawFile is the credentials file as aicoded keeps it.
type rawFile struct {
	Platforms map[string]platform.Credentials            `json:"platforms"`
	SignIns   map[string]map[string]platform.Credentials `json:"sign_ins,omitempty"`
}

func readRaw(t *testing.T) rawFile {
	var f rawFile
	require.NoError(t, json.Unmarshal(credentialsFile(t), &f))
	return f
}

// writeRaw writes the credentials file as an older aicoded does.
func writeRaw(t *testing.T, f rawFile) {
	b, err := json.Marshal(f)
	require.NoError(t, err)
	dir, err := os.UserConfigDir()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "aicoded"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aicoded", "credentials.json"), b, 0o600))
}

func TestCredentialsPerOrg(t *testing.T) {
	home := testhome.Set(t)
	require.NoError(t, platform.Save("https://a.example", acme))
	require.NoError(t, platform.Save("https://a.example", beta))

	for _, want := range []platform.Credentials{acme, beta} {
		cr, err := platform.Load("https://a.example", want.Org)
		require.NoError(t, err)
		assert.Equal(t, want, cr)
	}
	all, err := platform.LoadAll("https://a.example")
	require.NoError(t, err)
	assert.Equal(t, []platform.Credentials{acme, beta}, all)
	assertMode(t, 0o600, filepath.Join(home, ".config", "aicoded", "credentials.json"))
	assert.Equal(t, beta, readRaw(t).Platforms["https://a.example"], "older versions of aicoded read the last one saved")
}

func TestOldCredentialsFile(t *testing.T) {
	testhome.Set(t)
	writeRaw(t, rawFile{Platforms: map[string]platform.Credentials{"https://a.example": acme}})
	cr, err := platform.Load("https://a.example", "acme")
	require.NoError(t, err)
	assert.Equal(t, acme, cr)
	all, err := platform.LoadAll("https://a.example")
	require.NoError(t, err)
	assert.Equal(t, []platform.Credentials{acme}, all)
}

func TestOldCLIRotatedToken(t *testing.T) {
	testhome.Set(t)
	require.NoError(t, platform.Save("https://a.example", acme))
	f := readRaw(t)
	rotated := platform.Credentials{Org: "acme", AccessToken: "aicoded_at_new", RefreshToken: "aicoded_rt_new", Expires: at}
	f.Platforms["https://a.example"] = rotated
	writeRaw(t, f)

	cr, err := platform.Load("https://a.example", "acme")
	require.NoError(t, err)
	assert.Equal(t, rotated, cr, "the older aicoded wrote last")
	require.NoError(t, platform.Save("https://a.example", beta))
	cr, err = platform.Load("https://a.example", "acme")
	require.NoError(t, err)
	assert.Equal(t, rotated, cr, "and it stays so once another sign-in is saved")
}

func TestOldCLIRewroteFile(t *testing.T) {
	testhome.Set(t)
	require.NoError(t, platform.Save("https://a.example", acme))
	require.NoError(t, platform.Save("https://a.example", beta))
	writeRaw(t, rawFile{Platforms: readRaw(t).Platforms})
	cr, err := platform.Load("https://a.example", "beta")
	require.NoError(t, err)
	assert.Equal(t, beta, cr)
}

func TestDelete(t *testing.T) {
	testhome.Set(t)
	require.NoError(t, platform.Save("https://a.example", acme))
	require.NoError(t, platform.Save("https://a.example", platform.Credentials{Org: "gamma"}))
	require.NoError(t, platform.Save("https://a.example", beta))

	require.NoError(t, platform.Delete("https://a.example", "beta"))
	assert.NotContains(t, readRaw(t).Platforms, "https://a.example", "it held beta")
	all, err := platform.LoadAll("https://a.example")
	require.NoError(t, err)
	assert.Equal(t, []platform.Credentials{acme}, all, "gamma has no refresh token")

	require.NoError(t, platform.Delete("https://a.example", "acme"))
	cr, err := platform.Load("https://a.example", "acme")
	require.NoError(t, err)
	assert.Empty(t, cr)
}

func TestCredentialsOthersCanRead(t *testing.T) {
	home := testhome.Set(t)
	cr := platform.Credentials{Org: "acme", AccessToken: "aicoded_at_a", RefreshToken: "aicoded_rt_a"}
	require.NoError(t, platform.Save("https://a.example", cr))
	path := filepath.Join(home, ".config", "aicoded", "credentials.json")

	require.NoError(t, os.Chmod(path, 0o644))
	_, err := platform.Load("https://a.example", "acme")
	assert.Equal(t, "E-CLI-007", errs.Code(err))
	assert.Contains(t, err.Error(), "fix: run chmod 600 "+path+", then aicoded logout --all and aicoded login --org <organisation> "+
		"for each organisation, since others may have read the sign-ins")
	assert.Equal(t, "E-CLI-007", errs.Code(platform.Save("https://a.example", cr)))
	assert.Equal(t, "E-CLI-007", errs.Code(platform.Delete("https://a.example", "acme")))

	require.NoError(t, os.Chmod(path, 0o600))
	require.NoError(t, os.Chmod(filepath.Dir(path), 0o755))
	err = platform.Save("https://a.example", cr)
	assert.Equal(t, "E-CLI-007", errs.Code(err), "a folder others can open")
	assert.Contains(t, err.Error(), "chmod 700 "+filepath.Dir(path))
}

func TestCredentialsDamaged(t *testing.T) {
	home := testhome.Set(t)
	dir := filepath.Join(home, ".config", "aicoded")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "credentials.json"), []byte(`{"platforms": [`), 0o600))
	_, err := platform.Load("https://a.example", "acme")
	require.ErrorContains(t, err, "is damaged: "+signInAgain)

	require.NoError(t, os.Remove(filepath.Join(dir, "credentials.json")))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "credentials.json"), 0o700))
	_, err = platform.Load("https://a.example", "acme")
	require.ErrorContains(t, err, "is not a file: "+signInAgain)
}

const signInAgain = "delete it, then sign in to each organisation again with aicoded login --org <organisation>, or with a code from your assistant"

func assertMode(t *testing.T, want os.FileMode, path string) {
	t.Helper()
	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, want, fi.Mode().Perm(), path)
}
