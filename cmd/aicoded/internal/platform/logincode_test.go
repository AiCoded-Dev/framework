package platform_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/platform"
	"aicoded.dev/framework/cmd/aicoded/internal/platform/platformtest"
	"aicoded.dev/framework/cmd/aicoded/internal/testhome"
	"aicoded.dev/framework/internal/errs"
)

// codeClient returns a fake platform and a client of it, in a home of its own.
func codeClient(t *testing.T) (*platformtest.Platform, *platform.Client) {
	testhome.Set(t)
	p := platformtest.New(t)
	return p, platform.New(p.URL, &bytes.Buffer{})
}

// begin runs Begin for p and the organisation acme at now and returns the challenge.
func begin(t *testing.T, p *platformtest.Platform, now time.Time) string {
	challenge, err := platform.Begin(p.URL, "acme", now)
	require.NoError(t, err)
	return challenge
}

// verifierFile returns the verifier file and whether it exists.
func verifierFile(t *testing.T) (os.FileInfo, bool) {
	path, err := platform.VerifierPath()
	require.NoError(t, err)
	fi, err := os.Stat(path)
	if os.IsNotExist(err) {
		return nil, false
	}
	require.NoError(t, err)
	return fi, true
}

func TestLoginCode(t *testing.T) {
	p, c := codeClient(t)
	challenge := begin(t, p, time.Now())
	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, challenge)
	fi, ok := verifierFile(t)
	require.True(t, ok)
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())

	cr, err := c.LoginCode(t.Context(), strings.ToUpper(p.LoginCode(challenge, "acme", time.Minute)))
	require.NoError(t, err)
	assert.Equal(t, "acme", cr.Org)
	stored, err := platform.Load(p.URL, "acme")
	require.NoError(t, err)
	assert.Equal(t, cr, stored)
	_, ok = verifierFile(t)
	assert.False(t, ok, "the verifier is gone")
	assert.Equal(t, []string{"acme"}, p.LoginCodeOrgs(), "the request names the organisation")
}

func TestBeginRefusesAnInvalidOrg(t *testing.T) {
	p, _ := codeClient(t)
	for _, org := range []string{"", "Acme Corp"} {
		_, err := platform.Begin(p.URL, org, time.Now())
		assert.Equal(t, "E-CLI-014", errs.Code(err), org)
	}
	_, ok := verifierFile(t)
	assert.False(t, ok, "no verifier is kept")
}

func TestLoginCodeRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		code func(t *testing.T, p *platformtest.Platform, c *platform.Client) string
		sent bool
	}{
		"expired": {sent: true, code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			return p.LoginCode(begin(t, p, time.Now()), "acme", -time.Second)
		}},
		"used": {sent: true, code: func(t *testing.T, p *platformtest.Platform, c *platform.Client) string {
			code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
			path, err := platform.VerifierPath()
			require.NoError(t, err)
			kept, err := os.ReadFile(path)
			require.NoError(t, err)
			_, err = c.LoginCode(t.Context(), code)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(path, kept, 0o600))
			return code
		}},
		"unknown": {sent: true, code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			begin(t, p, time.Now())
			return "abcdefghijklmnopqrstuvwxyz"
		}},
		"wrong verifier": {sent: true, code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			other := begin(t, p, time.Now())
			begin(t, p, time.Now())
			return p.LoginCode(other, "acme", time.Minute)
		}},
		"code for another organisation": {sent: true, code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			return p.LoginCode(begin(t, p, time.Now()), "beta", time.Minute)
		}},
		"verifier without an organisation": {code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
			rewriteVerifier(t, "org", nil)
			return code
		}},
		"verifier with an invalid organisation": {code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
			rewriteVerifier(t, "org", "Acme Corp")
			return code
		}},
		"no begin": {code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			return p.LoginCode(strings.Repeat("a", 43), "acme", time.Minute)
		}},
		"verifier older than 10 minutes": {code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			return p.LoginCode(begin(t, p, time.Now().Add(-10*time.Minute-time.Second)), "acme", time.Minute)
		}},
		"verifier of another platform": {code: func(t *testing.T, p *platformtest.Platform, _ *platform.Client) string {
			challenge, err := platform.Begin("https://api.other.example", "acme", time.Now())
			require.NoError(t, err)
			return p.LoginCode(challenge, "acme", time.Minute)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			p, c := codeClient(t)
			code := tc.code(t, p, c)
			before := p.TokenRequests()
			_, err := c.LoginCode(t.Context(), code)
			assert.Equal(t, "E-CLI-013", errs.Code(err), err)
			require.ErrorContains(t, err, "E-CLI-013: the sign-in code is not valid\n")
			assert.Equal(t, tc.sent, p.TokenRequests() > before, "a request was sent")
			_, ok := verifierFile(t)
			assert.False(t, ok, "the verifier is gone")
			cr, err := platform.Load(p.URL, "acme")
			require.NoError(t, err)
			if name != "used" {
				assert.Empty(t, cr.RefreshToken, "no sign-in was stored")
			}
		})
	}
}

func TestLoginCodeMalformed(t *testing.T) {
	p, c := codeClient(t)
	begin(t, p, time.Now())
	for _, code := range []string{"", "abcdefghijklmnopqrstuvwxy", "abcdefghijklmnopqrstuvwxy1", "abcdefghijklmnopqrstuvwxyza"} {
		_, err := c.LoginCode(t.Context(), code)
		assert.Equal(t, "E-CLI-013", errs.Code(err), code)
	}
	assert.Zero(t, p.TokenRequests())
	_, ok := verifierFile(t)
	assert.True(t, ok, "the verifier is kept for the right code")
}

func TestLoginCodeRevokesReplaced(t *testing.T) {
	p, c := codeClient(t)
	p.SignInOrg(t, "acme")
	old, err := platform.Load(p.URL, "acme")
	require.NoError(t, err)
	_, err = c.LoginCode(t.Context(), p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute))
	require.NoError(t, err)
	assert.Equal(t, []string{old.RefreshToken}, p.Revoked())
}

func TestLoginCodeKeepsOtherOrgs(t *testing.T) {
	p, c := codeClient(t)
	p.SignInOrg(t, "beta")
	beta, err := platform.Load(p.URL, "beta")
	require.NoError(t, err)
	acme, err := c.LoginCode(t.Context(), p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute))
	require.NoError(t, err)
	all, err := platform.LoadAll(p.URL)
	require.NoError(t, err)
	assert.Equal(t, []platform.Credentials{acme, beta}, all)
	assert.Empty(t, p.Revoked())
}

func TestLoginCodeFreesTheLockWhileThePlatformAnswers(t *testing.T) {
	p, c := codeClient(t)
	platform.SetLockWait(t, 200*time.Millisecond)
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	beta := platform.Credentials{Org: "beta", AccessToken: "aicoded_at_beta", RefreshToken: "aicoded_rt_beta",
		Expires: time.Now().Add(time.Hour).UTC().Round(0)}
	var saved error
	p.CodeAnswer(func(map[string]any) int {
		saved = platform.Save(p.URL, beta)
		return http.StatusOK
	})
	acme, err := c.LoginCode(t.Context(), code)
	require.NoError(t, err)
	require.NoError(t, saved, "another aicoded keeps its sign-in meanwhile")
	all, err := platform.LoadAll(p.URL)
	require.NoError(t, err)
	assert.Equal(t, []platform.Credentials{acme, beta}, all)
}

func TestLoginCodeKeepsANewerVerifier(t *testing.T) {
	p, c := codeClient(t)
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	var began error
	p.CodeAnswer(func(map[string]any) int {
		_, began = platform.Begin(p.URL, "acme", time.Now())
		return http.StatusOK
	})
	_, err := c.LoginCode(t.Context(), code)
	require.NoError(t, err)
	require.NoError(t, began)
	_, ok := verifierFile(t)
	assert.True(t, ok, "the verifier of the later begin is kept")
}

func TestLoginCodeRevokesAnAnswerItCannotKeep(t *testing.T) {
	p, c := codeClient(t)
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	var issued any
	p.CodeAnswer(func(a map[string]any) int {
		issued, a["org"] = a["refresh_token"], "Acme Corp"
		return http.StatusOK
	})
	_, err := c.LoginCode(t.Context(), code)
	require.Error(t, err)
	assert.Equal(t, []string{issued.(string)}, p.Revoked())
	all, err := platform.LoadAll(p.URL)
	require.NoError(t, err)
	assert.Empty(t, all, "nothing was kept")
}

func TestLoginCodeRefusesAnAnswerForAnotherOrg(t *testing.T) {
	p, c := codeClient(t)
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	var issued any
	p.CodeAnswer(func(a map[string]any) int {
		issued, a["org"] = a["refresh_token"], "beta"
		return http.StatusOK
	})
	_, err := c.LoginCode(t.Context(), code)
	assert.Equal(t, "E-CLI-013", errs.Code(err), err)
	require.ErrorContains(t, err, "E-CLI-013: the sign-in code was given for another organisation\n")
	require.NotErrorIs(t, err, platform.ErrNotRevoked)
	assert.Equal(t, []string{issued.(string)}, p.Revoked())
	all, err := platform.LoadAll(p.URL)
	require.NoError(t, err)
	assert.Empty(t, all, "nothing was kept")
	_, ok := verifierFile(t)
	assert.False(t, ok, "the verifier is gone")
}

func TestLoginCodeRevokesAnAnswerWithTokensItRefuses(t *testing.T) {
	p, c := codeClient(t)
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	refresh := "aicoded_rt_\x01bad"
	p.CodeAnswer(func(a map[string]any) int {
		a["refresh_token"] = refresh
		return http.StatusOK
	})
	_, err := c.LoginCode(t.Context(), code)
	require.ErrorContains(t, err, "the platform's tokens are not valid")
	require.NotErrorIs(t, err, platform.ErrNotRevoked)
	assert.Equal(t, []string{refresh}, p.Revoked())
}

func TestLoginCodeReportsAnAnswerTooLongToRevoke(t *testing.T) {
	p, c := codeClient(t)
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	p.CodeAnswer(func(a map[string]any) int {
		a["refresh_token"] = strings.Repeat("a", 4097)
		return http.StatusOK
	})
	_, err := c.LoginCode(t.Context(), code)
	require.ErrorIs(t, err, platform.ErrNotRevoked)
	assert.Empty(t, p.Revoked(), "nothing was sent to revoke")
}

// noRevoke fails every request to the platform's revocation endpoint.
type noRevoke struct{ next http.RoundTripper }

func (n noRevoke) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path == "/oauth/revoke" {
		return nil, errors.New("no route to the platform")
	}
	return n.next.RoundTrip(r)
}

func TestLoginCodeSaysAnUnrevokedAnswerStaysValid(t *testing.T) {
	p, c := codeClient(t)
	c.HTTP.Transport = noRevoke{c.HTTP.Transport}
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	p.CodeAnswer(func(a map[string]any) int {
		a["org"] = "Acme Corp"
		return http.StatusOK
	})
	_, err := c.LoginCode(t.Context(), code)
	require.ErrorIs(t, err, platform.ErrNotRevoked)
	require.ErrorContains(t, err, "the platform's answer to the sign-in with a code is not valid\n")
	require.ErrorContains(t, err, "it stays valid there until it expires, within 30 days")
}

func TestLoginCodeSaysAnUnrevokedAnswerForAnotherOrgStaysValid(t *testing.T) {
	p, c := codeClient(t)
	c.HTTP.Transport = noRevoke{c.HTTP.Transport}
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	p.CodeAnswer(func(a map[string]any) int {
		a["org"] = "beta"
		return http.StatusOK
	})
	_, err := c.LoginCode(t.Context(), code)
	assert.Equal(t, "E-CLI-013", errs.Code(err), err)
	require.ErrorIs(t, err, platform.ErrNotRevoked)
	require.ErrorContains(t, err, "it stays valid there until it expires, within 30 days")
}

func TestLoginCodeOldCLI(t *testing.T) {
	p, c := codeClient(t)
	code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
	p.RefuseCLI(install)
	_, err := c.LoginCode(t.Context(), code)
	assert.Equal(t, "E-CLI-011", errs.Code(err))
	assert.Equal(t, []string{platform.Version()}, p.CLIVersions())
}

// rewriteVerifier sets the field key of the kept verifier to value, or deletes it when value is
// nil.
func rewriteVerifier(t *testing.T, key string, value any) {
	path, err := platform.VerifierPath()
	require.NoError(t, err)
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	var v map[string]any
	require.NoError(t, json.Unmarshal(b, &v))
	v[key] = value
	if value == nil {
		delete(v, key)
	}
	b, err = json.Marshal(v)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, b, 0o600))
}

func TestLoginCodeFails(t *testing.T) {
	answer := func(edit func(map[string]any)) func(map[string]any) int {
		return func(a map[string]any) int { edit(a); return http.StatusOK }
	}
	for name, tc := range map[string]struct {
		prepare func(t *testing.T, p *platformtest.Platform)
		code    string // the error's code, "" for an error without one
		sent    bool   // a request reached the platform
		kept    bool   // the verifier is kept
	}{
		"verifier others can read": {code: "E-CLI-013", prepare: func(t *testing.T, _ *platformtest.Platform) {
			path, err := platform.VerifierPath()
			require.NoError(t, err)
			require.NoError(t, os.Chmod(path, 0o640))
		}},
		"verifier not a file": {code: "E-CLI-013", prepare: func(t *testing.T, _ *platformtest.Platform) {
			path, err := platform.VerifierPath()
			require.NoError(t, err)
			require.NoError(t, os.Remove(path))
			require.NoError(t, os.Mkdir(path, 0o700))
		}},
		"verifier expires more than 10 minutes ahead": {code: "E-CLI-013", prepare: func(t *testing.T, _ *platformtest.Platform) {
			rewriteVerifier(t, "expires", time.Now().Add(time.Hour))
		}},
		"no answer": {kept: true, prepare: func(_ *testing.T, p *platformtest.Platform) { p.Close() }},
		"answer without org": {sent: true, prepare: func(_ *testing.T, p *platformtest.Platform) {
			p.CodeAnswer(answer(func(a map[string]any) { delete(a, "org") }))
		}},
		"answer with an invalid org": {sent: true, prepare: func(_ *testing.T, p *platformtest.Platform) {
			p.CodeAnswer(answer(func(a map[string]any) { a["org"] = "Acme Corp" }))
		}},
		"other refusal": {code: "E-CLI-006", sent: true, prepare: func(_ *testing.T, p *platformtest.Platform) {
			p.CodeAnswer(func(a map[string]any) int {
				clear(a)
				a["error"], a["error_description"] = "access_denied", "not in the builder group"
				return http.StatusBadRequest
			})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			p, c := codeClient(t)
			code := p.LoginCode(begin(t, p, time.Now()), "acme", time.Minute)
			tc.prepare(t, p)
			_, err := c.LoginCode(t.Context(), code)
			require.Error(t, err)
			assert.Equal(t, tc.code, errs.Code(err), err)
			assert.Equal(t, tc.sent, p.TokenRequests() > 0, "a request was sent")
			_, ok := verifierFile(t)
			assert.Equal(t, tc.kept, ok, "the verifier is kept")
			all, err := platform.LoadAll(p.URL)
			require.NoError(t, err)
			assert.Empty(t, all, "no sign-in was stored")
		})
	}
}
