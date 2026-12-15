package e2e

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Anyone may sign up for the open day in event-signup, and the organisers are mailed; only
// organisers list the sign-ups, and the public pages show no one who is signed in.
func TestEventSignup(t *testing.T) {
	s := *startExamples(t)
	s.app, s.onStop = "event-signup", nil

	resp, page := s.get(t, "anonymous", "/signup")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	name := "Visitor " + newLogin()
	signup := url.Values{"_aicoded_form": {field(t, page, "_aicoded_form")}, "name": {name}, "email": {"ann@example.com"}, "session": {"morning"}}
	resp, _ = s.post(t, "anonymous", "/signup", signup)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	assert.Equal(t, "/signup?sent=1", resp.Header.Get("Location"))
	assert.Len(t, s.mail(t, "New sign-up for the open day", name), 1, "the organisers are mailed once")

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url("/signup"), strings.NewReader(signup.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://other.localhost:1")
	resp, _ = s.do(t, "anonymous", req)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "a post from another site is refused")

	for persona, want := range map[string]int{"anonymous": http.StatusUnauthorized, "carol": http.StatusForbidden, "erin": http.StatusOK} {
		resp, list := s.get(t, persona, "/admin")
		assert.Equal(t, want, resp.StatusCode, persona)
		assert.Equal(t, want == http.StatusOK, strings.Contains(list, name), persona)
	}
	_, page = s.get(t, "erin", "/signup")
	assert.NotContains(t, page, "erin", "a public page shows nothing of the viewer")
	assert.NotContains(t, page, name, "nor any sign-up")

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, s.url("/signup"), nil)
	require.NoError(t, err)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, _ = s.do(t, "anonymous", req)
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "gzip", resp.Header.Get("Content-Encoding"), "a public page goes out compressed")

	resp, _ = s.get(t, "erin", "/nowhere")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "an unknown path is 404 for anyone")
}
