package platform_test

import (
	"bytes"
	"runtime/debug"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
	"aicoded.dev/framework/internal/errs"
)

const install = "install it with go install aicoded.dev/framework/cmd/aicoded@v0.19.0"

func TestVersionOf(t *testing.T) {
	for version, want := range map[string]string{
		"v0.18.0":                                     "v0.18.0",
		"v0.18.1-0.20261208120000-abcdef123456":       "v0.18.1-0.20261208120000-abcdef123456",
		"v0.18.1-0.20261208120000-abcdef123456+dirty": "(devel)",
		"(devel)": "(devel)",
		"":        "(devel)",
	} {
		info := &debug.BuildInfo{Main: debug.Module{Path: "aicoded.dev/framework/cmd/aicoded", Version: version}}
		assert.Equal(t, want, platform.VersionOf(info, true), version)
	}
	assert.Equal(t, "(devel)", platform.VersionOf(nil, false))
}

func TestVersionHeaderSent(t *testing.T) {
	p := platformtest.New(t)
	p.AddApp("demo", platformtest.Email)
	id := p.AddPublish("demo")
	c, _, pages := newClient(t, p)
	signIn(t, c, pages)
	_, err := c.Whoami(t.Context())
	require.NoError(t, err)
	_, err = c.Publish(t.Context(), id)
	require.NoError(t, err)
	_, _, err = c.Logout(t.Context())
	require.NoError(t, err)
	assert.Equal(t, slices.Repeat([]string{platform.Version()}, 5), p.CLIVersions(),
		"the code's exchange, the sign-in's whoami, Whoami, the publish and the revocation")
}

func TestOldCLIRefused(t *testing.T) {
	p, c := signedIn(t)
	p.RefuseCLI(install)
	_, err := c.Publish(t.Context(), p.AddPublish("demo"))
	assert.Equal(t, "E-CLI-011", errs.Code(err))
	require.ErrorContains(t, err, "E-CLI-011: "+install+"\n")

	_, err = c.Login(t.Context(), "acme", true)
	assert.Equal(t, "E-CLI-011", errs.Code(err), "a sign-in with a code")
	require.ErrorContains(t, err, "E-CLI-011: "+install+"\n")
}

func TestOldCLIKeepsSignIn(t *testing.T) {
	testhome.Set(t)
	p := platformtest.New(t)
	c := platform.New(p.URL, &bytes.Buffer{})
	before := saveExpired(t, p.URL)
	p.RefuseCLI(install)
	_, err := c.Token(t.Context())
	assert.Equal(t, "E-CLI-011", errs.Code(err))
	require.ErrorContains(t, err, install)
	assert.Equal(t, string(before), string(credentialsFile(t)), "the sign-in is kept")
}
