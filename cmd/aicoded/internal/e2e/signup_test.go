package e2e

import (
	"encoding/csv"
	"net/http"
	"net/url"
	"regexp"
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

// The organisers save the sign-ups as a file that a spreadsheet opens without running what a
// visitor typed, crawlers read /robots.txt, and an error shows on the app's own page.
func TestEventSignupFiles(t *testing.T) {
	s := *startExamples(t)
	s.app, s.onStop = "event-signup", nil

	_, page := s.get(t, "anonymous", "/signup")
	name := "=1+" + newLogin()
	resp, _ := s.post(t, "anonymous", "/signup", url.Values{"_aicoded_form": {field(t, page, "_aicoded_form")},
		"name": {name}, "email": {"+ann@example.com"}, "session": {"morning"}})
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)

	_, list := s.get(t, "erin", "/admin")
	link := regexp.MustCompile(`href="(/admin/[^"]+)"`).FindStringSubmatch(list)
	require.NotNil(t, link, "/admin links to the file")
	resp, file := s.get(t, "erin", link[1])
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "attachment; filename=signups.csv", resp.Header.Get("Content-Disposition"))
	assert.Equal(t, "text/csv; charset=utf-8", resp.Header.Get("Content-Type"))
	table, ok := strings.CutPrefix(file, "\ufeff")
	assert.True(t, ok, "the file starts with the byte-order mark")
	rows, err := csv.NewReader(strings.NewReader(table)).ReadAll()
	require.NoError(t, err)
	require.Greater(t, len(rows), 1)
	assert.Equal(t, []string{"Name", "Email address", "Session", "Signed up"}, rows[0])
	assert.Equal(t, []string{"'" + name, "'+ann@example.com", "Morning, 10:00 to 12:00"}, rows[1][:3])

	resp, robots := s.get(t, "anonymous", "/robots.txt")
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "User-agent: *\nDisallow: /admin\n\nSitemap: https://event-signup.acme.apps.aicoded.cloud/sitemap.xml\n", robots)

	resp, sitemap := s.get(t, "anonymous", "/sitemap.xml")
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "application/xml; charset=utf-8", resp.Header.Get("Content-Type"))
	assert.Regexp(t, `<url><loc>http://[^<]+/signup</loc></url>`, sitemap)
	assert.NotContains(t, sitemap, "/admin")

	for _, c := range []struct {
		persona, path string
		status        int
	}{{"carol", link[1], http.StatusForbidden}, {"anonymous", "/nowhere", http.StatusNotFound}} {
		resp, page := s.get(t, c.persona, c.path)
		assert.Equal(t, c.status, resp.StatusCode, c.path)
		assert.Contains(t, page, `<a href="/signup">`, c.path)
		assert.NotContains(t, page, name, c.path)
		style := regexp.MustCompile(`href="(/_aicoded/assets/[^"]+\.css)"`).FindStringSubmatch(page)
		require.NotNil(t, style, c.path)
		resp, _ = s.get(t, c.persona, style[1])
		assert.Equal(t, http.StatusOK, resp.StatusCode, "the style of "+c.path)
	}
}
