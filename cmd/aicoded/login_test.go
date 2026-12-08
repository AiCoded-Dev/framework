package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
	"aicoded.dev/framework/docs"
)

// fakePlatform starts a fake platform for aicoded, in a home of its own, and returns a function
// that runs aicoded with args and returns its exit code, output and errors. A browser signs in at
// each address of a sign-in that aicoded prints. No token may appear in the output.
func fakePlatform(t *testing.T) (*platformtest.Platform, func(args ...string) (int, string, string)) {
	testhome.Set(t)
	p := platformtest.New(t)
	t.Setenv("AICODED_PLATFORM", p.URL)
	browse, _ := platformtest.Browser()
	return p, func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := run(args, platformtest.Watch(&out, browse), &errOut)
		assert.NotRegexp(t, `aicoded_(at|rt|ac|dc)_`, out.String()+errOut.String(), "a token was printed")
		return code, out.String(), errOut.String()
	}
}

func TestRunLoginWhoamiLogout(t *testing.T) {
	p, aicoded := fakePlatform(t)

	code, out, _ := aicoded("login", "--org", "acme")
	require.Equal(t, 0, code)
	assert.Contains(t, out, "\n    "+p.URL+"/oauth/authorize?")
	assert.Contains(t, out, "\nSigned in to acme as ana@acme.example.\n")

	code, out, _ = aicoded("whoami")
	assert.Equal(t, 0, code)
	assert.Equal(t, "acme  ana@acme.example  app:create\n", out)
	code, out, _ = aicoded("whoami", "--json")
	assert.Equal(t, 0, code)
	assert.JSONEq(t, `[{"org": "acme", "email": "ana@acme.example", "scopes": ["app:create"]}]`, out)

	code, out, _ = aicoded("logout", "--org", "acme")
	assert.Equal(t, 0, code)
	assert.Equal(t, "Signed out of acme at "+p.URL+".\n", out)
	assert.Len(t, p.Revoked(), 1)
	code, _, errOut := aicoded("whoami")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-CLI-004: not signed in to the platform at "+p.URL)
	code, out, _ = aicoded("logout", "--org", "acme")
	assert.Equal(t, 0, code)
	assert.Equal(t, "Not signed in to acme at "+p.URL+".\n", out)
}

func TestWhoamiLists(t *testing.T) {
	p, aicoded := fakePlatform(t)
	p.SignInOrg(t, "beta")
	p.SignInOrg(t, "acme")
	code, out, _ := aicoded("whoami")
	assert.Equal(t, 0, code)
	assert.Equal(t, "acme  ana@acme.example  app:create\nbeta  ana@acme.example  app:create\n", out)
}

func TestWhoamiListsEndedSignIns(t *testing.T) {
	p, aicoded := fakePlatform(t)
	p.SignInOrg(t, "acme")
	require.NoError(t, platform.Save(p.URL, platform.Credentials{Org: "beta", AccessToken: "aicoded_at_revoked",
		RefreshToken: "aicoded_rt_revoked", Expires: time.Now().Add(time.Hour)}))
	ended := "E-CLI-004: beta at the platform at " + p.URL + " no longer accepts your sign-in"
	fix := "run aicoded login --org <your organisation>"

	code, out, _ := aicoded("whoami")
	assert.Equal(t, 0, code)
	assert.Equal(t, "acme  ana@acme.example  app:create\nbeta  "+ended+"; fix: "+fix+"\n", out)
	code, out, _ = aicoded("whoami", "--json")
	assert.Equal(t, 0, code)
	assert.JSONEq(t, `[{"org": "acme", "email": "ana@acme.example", "scopes": ["app:create"]},
		{"org": "beta", "error": "`+ended+`", "fix": "`+fix+`"}]`, out)

	code, _, _ = aicoded("logout", "--org", "acme")
	require.Equal(t, 0, code)
	code, out, errOut := aicoded("whoami")
	assert.Equal(t, 1, code)
	assert.Equal(t, "beta  "+ended+"; fix: "+fix+"\n", out)
	assert.Equal(t, ended+"\n  fix: "+fix+"\n  docs: https://aicoded.dev/docs/errors/E-CLI-004\n", errOut)
}

func TestRunLogoutSeveral(t *testing.T) {
	p, aicoded := fakePlatform(t)
	p.SignInOrg(t, "acme")
	p.SignInOrg(t, "beta")
	code, out, _ := aicoded("logout", "--org", "beta")
	assert.Equal(t, 0, code)
	assert.Equal(t, "Signed out of beta at "+p.URL+".\n", out)
	code, out, _ = aicoded("logout", "--org", "beta")
	assert.Equal(t, 0, code)
	assert.Equal(t, "Not signed in to beta at "+p.URL+".\n", out)

	p.SignInOrg(t, "beta")
	code, out, _ = aicoded("logout", "--all")
	assert.Equal(t, 0, code)
	assert.Equal(t, "Signed out of every organisation at "+p.URL+".\n", out)
	assert.Len(t, p.Revoked(), 3)
	all, err := platform.LoadAll(p.URL)
	require.NoError(t, err)
	assert.Empty(t, all)
}

func TestRunLoginWithACode(t *testing.T) {
	_, aicoded := fakePlatform(t)
	code, out, errOut := aicoded("login", "--device", "--org", "acme")
	require.Equal(t, 0, code, errOut)
	assert.Contains(t, out, "and enter the code BCDF-GHJK\n")
	assert.Contains(t, out, "\nSigned in to acme as ana@acme.example.\n")
}

func TestRunLoginWithAOneTimeCode(t *testing.T) {
	p, aicoded := fakePlatform(t)
	code, out, errOut := aicoded("login", "--begin", "--org", "beta")
	require.Equal(t, 0, code, errOut)
	challenge, _, _ := strings.Cut(strings.TrimPrefix(out, "challenge: "), "\n")
	require.Len(t, challenge, 43)
	assert.Contains(t, out, "\n\nNext: call cli_login of the aicoded.cloud MCP with organisation beta and this challenge, "+
		"then run aicoded login --code <code> with the code it gives, within a minute.\n")

	code, out, errOut = aicoded("login", "--code", p.LoginCode(challenge, "beta", time.Minute))
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Signed in to beta as ana@acme.example.\n", out)
	assert.Equal(t, []string{"beta"}, p.LoginCodeOrgs())

	code, _, errOut = aicoded("login", "--code", "")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-CLI-013")
	code, _, errOut = aicoded("login", "--code", "abcdefghijklmnopqrstuvwxyz")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-CLI-013: the sign-in code is not valid\n"+
		"  fix: run aicoded login --begin --org <organisation> again and ask your assistant for a new code\n")
	assert.Equal(t, "run aicoded login --begin --org <organisation> again and ask your assistant for a new code",
		strings.ReplaceAll(platform.Fix("E-CLI-013"), "`", ""), "the fix of the docs page")
}

func TestRunLoginWithACodeForAnotherOrg(t *testing.T) {
	p, aicoded := fakePlatform(t)
	code, out, errOut := aicoded("login", "--begin", "--org", "acme")
	require.Equal(t, 0, code, errOut)
	challenge, _, _ := strings.Cut(strings.TrimPrefix(out, "challenge: "), "\n")
	code, out, errOut = aicoded("login", "--code", p.LoginCode(challenge, "beta", time.Minute))
	assert.Equal(t, 1, code)
	assert.Empty(t, out)
	assert.Contains(t, errOut, "E-CLI-013: the sign-in code is not valid\n")
	assert.Equal(t, []string{"acme"}, p.LoginCodeOrgs())
	all, err := platform.LoadAll(p.URL)
	require.NoError(t, err)
	assert.Empty(t, all, "nothing was kept")
}

func TestRunLoginWithAnAnswerForAnotherOrg(t *testing.T) {
	p, aicoded := fakePlatform(t)
	code, out, errOut := aicoded("login", "--begin", "--org", "acme")
	require.Equal(t, 0, code, errOut)
	challenge, _, _ := strings.Cut(strings.TrimPrefix(out, "challenge: "), "\n")
	p.CodeAnswer(func(a map[string]any) int {
		a["org"] = "beta"
		return http.StatusOK
	})
	code, out, errOut = aicoded("login", "--code", p.LoginCode(challenge, "acme", time.Minute))
	assert.Equal(t, 1, code)
	assert.Empty(t, out)
	assert.Contains(t, errOut, "E-CLI-013: the sign-in code was given for another organisation\n"+
		"  fix: run aicoded login --begin --org <organisation> again and ask your assistant for a new code\n")
	assert.Len(t, p.Revoked(), 1, "the issued sign-in was revoked")
	all, err := platform.LoadAll(p.URL)
	require.NoError(t, err)
	assert.Empty(t, all, "nothing was kept")
}

func TestRunLoginBeginUsesFile(t *testing.T) {
	p, aicoded := fakePlatform(t)
	inFolder(t, p.URL, "beta")
	code, out, errOut := aicoded("login", "--begin")
	require.Equal(t, 0, code, errOut)
	assert.Contains(t, out, " with organisation beta and this challenge,")
	challenge, _, _ := strings.Cut(strings.TrimPrefix(out, "challenge: "), "\n")
	code, out, errOut = aicoded("login", "--code", p.LoginCode(challenge, "beta", time.Minute))
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Signed in to beta as ana@acme.example.\n", out)
	assert.Equal(t, []string{"beta"}, p.LoginCodeOrgs())
}

func TestRunLoginBeginNoFile(t *testing.T) {
	p, aicoded := fakePlatform(t)
	inFolder(t, p.URL, "")
	code, out, errOut := aicoded("login", "--begin")
	assert.Equal(t, 1, code)
	assert.Empty(t, out)
	assert.Equal(t, "E-CLI-014: no organisation for this folder, which has no .aicoded/platform.json\n"+
		"  fix: run aicoded login --begin --org <your organisation>, or run it in an app folder whose .aicoded/platform.json names it\n"+
		"  docs: https://aicoded.dev/docs/errors/E-CLI-014\n", errOut)
	config, err := os.UserConfigDir()
	require.NoError(t, err)
	assert.NoFileExists(t, filepath.Join(config, "aicoded", "login-verifier.json"), "no verifier is kept")
	page, err := fs.ReadFile(docs.FS, "errors/E-CLI-014.md")
	require.NoError(t, err)
	assert.Contains(t, strings.Join(strings.Fields(strings.ReplaceAll(string(page), "`", "")), " "),
		"run aicoded login --begin --org <your organisation>", "the docs page names the fix of --begin")
}

func TestBeginPrintsNoVerifier(t *testing.T) {
	_, aicoded := fakePlatform(t)
	code, out, errOut := aicoded("login", "--begin", "--org", "acme")
	require.Equal(t, 0, code, errOut)
	config, err := os.UserConfigDir()
	require.NoError(t, err)
	b, err := os.ReadFile(filepath.Join(config, "aicoded", "login-verifier.json"))
	require.NoError(t, err)
	var kept struct{ Verifier, Org string }
	require.NoError(t, json.Unmarshal(b, &kept))
	require.Len(t, kept.Verifier, 43)
	assert.Equal(t, "acme", kept.Org)
	assert.NotContains(t, out+errOut, kept.Verifier)
	assert.Regexp(t, `^challenge: [A-Za-z0-9_-]{43}\n\n[^\n]*aicoded login --code <code>[^\n]*\n$`, out)
}

func TestRunLoginUsage(t *testing.T) {
	_, aicoded := fakePlatform(t)
	code, _, errOut := aicoded("login", "--org", "Acme Corp")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "aicoded login: --org must name an organisation: 2 to 39 lowercase letters, digits and dashes\n")
	code, _, _ = aicoded("login", "acme")
	assert.Equal(t, 2, code)
	code, _, errOut = aicoded("login", "--begin", "--org", "Acme Corp")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "aicoded login: --org must name an organisation: 2 to 39 lowercase letters, digits and dashes\n")
	code, _, errOut = aicoded("login", "--begin", "--org", "")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "aicoded login: --org must name an organisation: 2 to 39 lowercase letters, digits and dashes\n")
	for _, args := range [][]string{{"--begin", "--code", "x"}, {"--begin", "--device"}, {"--begin", "--device", "--org", "acme"},
		{"--code", "x", "--org", "acme"}, {"--code", "x", "--org", ""}, {"--code", "x", "--device"}} {
		code, _, errOut = aicoded(append([]string{"login"}, args...)...)
		assert.Equal(t, 2, code, args)
		assert.Contains(t, errOut, "aicoded login: --code excludes --begin, --org and --device, and --begin excludes --device\n", args)
	}
	code, _, _ = aicoded("whoami", "me")
	assert.Equal(t, 2, code)
	code, _, _ = aicoded("logout", "--all", "--org", "acme")
	assert.Equal(t, 2, code)
	code, _, errOut = aicoded("logout", "--org", "Acme Corp")
	assert.Equal(t, 2, code)
	assert.Contains(t, errOut, "aicoded logout: --org must name an organisation")
}

func TestRunLogoutWithoutThePlatform(t *testing.T) {
	p, aicoded := fakePlatform(t)
	code, _, _ := aicoded("login", "--org", "acme")
	require.Equal(t, 0, code)
	p.Close()
	code, out, _ := aicoded("logout", "--org", "acme")
	assert.Equal(t, 0, code)
	assert.Equal(t, "Signed out of acme at "+p.URL+" on this computer, but the platform did not revoke the sign-in to acme: "+
		"it stays valid there until it expires, within 30 days.\n", out)
	code, _, errOut := aicoded("whoami")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-CLI-004")
}

func TestRunPlatformAddress(t *testing.T) {
	_, aicoded := fakePlatform(t)
	t.Setenv("AICODED_PLATFORM", "http://api.acme.example")
	for _, args := range [][]string{{"login", "--org", "acme"}, {"logout"}, {"whoami"}, {"publish"}, {"status", "pub_aaaaaaaaaaaaaaaaaaaaaaaaaa"}} {
		code, _, errOut := aicoded(args...)
		assert.Equal(t, 1, code, args)
		assert.Contains(t, errOut, "E-CLI-005", args)
	}
}

// inFolder makes the current folder, until the test ends, a new folder whose organisation file
// names org at the platform at address, or that has none when org is "".
func inFolder(t *testing.T, address, org string) string {
	dir := t.TempDir()
	if org != "" {
		require.NoError(t, platform.WriteAppFile(dir, platform.AppFile{Platform: address, Org: org}))
	}
	t.Chdir(dir)
	return dir
}

func TestBareLoginUsesFile(t *testing.T) {
	p, aicoded := fakePlatform(t)
	inFolder(t, p.URL, "beta")
	code, out, errOut := aicoded("login")
	require.Equal(t, 0, code, errOut)
	assert.Contains(t, out, "To sign in to beta, open this address")
	assert.Contains(t, out, "\nSigned in to beta as ana@acme.example.\n")
}

func TestBareLoginNoFile(t *testing.T) {
	p, aicoded := fakePlatform(t)
	inFolder(t, p.URL, "")
	code, _, errOut := aicoded("login")
	assert.Equal(t, 1, code)
	assert.Equal(t, "E-CLI-014: no organisation for this folder, which has no .aicoded/platform.json\n"+
		"  fix: run aicoded login --org <your organisation>, or run it in an app folder whose .aicoded/platform.json names it\n"+
		"  docs: https://aicoded.dev/docs/errors/E-CLI-014\n", errOut)
	assert.Empty(t, p.CLIVersions(), "nothing was sent")
	assert.Equal(t, loginFix, strings.ReplaceAll(platform.Fix("E-CLI-014"), "`", ""), "the fix of the docs page")
}

func TestBareLogoutUsesFile(t *testing.T) {
	p, aicoded := fakePlatform(t)
	p.SignInOrg(t, "acme")
	p.SignInOrg(t, "beta")
	inFolder(t, p.URL, "beta")
	code, out, errOut := aicoded("logout")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Signed out of beta at "+p.URL+".\n", out)
	all, err := platform.LoadAll(p.URL)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, "acme", all[0].Org)
}

func TestBareLogoutNoFile(t *testing.T) {
	p, aicoded := fakePlatform(t)
	p.SignInOrg(t, "acme")
	inFolder(t, p.URL, "")
	code, _, errOut := aicoded("logout")
	assert.Equal(t, 1, code)
	assert.Contains(t, errOut, "E-CLI-014: no organisation for this folder")
	assert.Contains(t, errOut, "fix: run aicoded logout --org <your organisation> or aicoded logout --all")

	code, out, errOut := aicoded("logout", "--all")
	require.Equal(t, 0, code, errOut)
	assert.Equal(t, "Signed out of every organisation at "+p.URL+".\n", out)
}
