package e2e

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/chromedp/chromedp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/testmysql"
)

// asVisitor is the value of the persona cookie for a browser with no persona where the test visitor
// id is signed in.
func asVisitor(id string) string { return "anonymous; aicoded_dev_visitor=" + id }

// A visitor of repair-requests sees only their own requests, and the priority page only once the
// workshop gave them the role. No visitor opens the workshop's page, and no employee a visitors'
// page.
func TestRepairRequests(t *testing.T) {
	s := *startExamples(t)
	s.app, s.onStop = "repair-requests", nil
	test, noEmail := asVisitor("vis_test"), asVisitor("vis_no-email")
	submit := func(who, path string, values url.Values) *response {
		_, page := s.get(t, who, path)
		values.Set("_aicoded_form", field(t, page, "_aicoded_form"))
		values.Set("_aicoded_csrf", field(t, page, "_aicoded_csrf"))
		resp, _ := s.post(t, who, path, values)
		return resp
	}
	status := func(who, path string, want int) {
		t.Helper()
		resp, _ := s.get(t, who, path)
		assert.Equal(t, want, resp.StatusCode, "%s as %s", path, who)
	}

	title := "Bicycle " + newLogin()
	resp := submit(test, "/requests/new", url.Values{"title": {title}, "details": {"The chain slips."}})
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	mine := resp.Header.Get("Location")
	require.Regexp(t, `^/requests/\d+$`, mine)
	_, page := s.get(t, test, mine)
	assert.Contains(t, page, title)
	_, list := s.get(t, test, "/requests")
	assert.Contains(t, list, `href="`+mine+`"`)

	status(noEmail, mine, http.StatusNotFound)
	status(noEmail, mine+"000", http.StatusNotFound)
	_, list = s.get(t, noEmail, "/requests")
	assert.Contains(t, list, `id="no-requests"`)
	assert.NotContains(t, list, title)

	for _, who := range []string{test, noEmail} {
		status(who, "/admin", http.StatusUnauthorized)
	}
	status("carol", "/admin", http.StatusForbidden)
	_, list = s.get(t, "frank", "/admin")
	assert.Contains(t, list, title)
	assert.Contains(t, list, "test@example.com")

	status(test, "/priority", http.StatusForbidden)
	resp = submit("frank", "/admin", url.Values{"visitor": {"vis_test"}, "priority": {"true"}})
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	status(test, "/priority", http.StatusOK)
	status(noEmail, "/priority", http.StatusForbidden)
	resp = submit("frank", "/admin", url.Values{"visitor": {"vis_test"}, "priority": {"false"}})
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	status(test, "/priority", http.StatusForbidden)

	const signIn, signOut = `href="/_aicoded/visitor/login?return=/requests"`, `action="/_aicoded/visitor/logout"`
	for who, want := range map[string]struct{ has, not string }{
		test: {signOut, signIn}, "anonymous": {signIn, signOut}, "frank": {signIn, "frank"},
	} {
		resp, home := s.get(t, who, "/")
		assert.Equal(t, http.StatusOK, resp.StatusCode, who)
		assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"), who)
		assert.Contains(t, home, want.has, who)
		assert.NotContains(t, home, want.not, who)
	}
	_, home := s.get(t, test, "/")
	assert.Contains(t, home, "Test visitor")

	resp, _ = s.get(t, "frank", "/requests")
	assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
	assert.Equal(t, "/_aicoded/visitor/login?return=%2Frequests", resp.Header.Get("Location"))
}

// The workshop's form says that a visitor whose account was deleted is gone.
func TestRepairRequestsDeletedVisitor(t *testing.T) {
	s := *startExamples(t)
	s.app, s.onStop = "repair-requests", nil
	_, err := testmysql.Admin(t).ExecContext(t.Context(), "INSERT INTO `ac-dev-repair-requests`.requests "+
		"(visitor, name, email, email_verified, title, details, created) VALUES ('vis_gone', 'Ana', '', FALSE, 'Lamp', 'It flickers.', UTC_TIMESTAMP())")
	require.NoError(t, err)
	_, page := s.get(t, "frank", "/admin")
	resp, page := s.post(t, "frank", "/admin", url.Values{
		"_aicoded_form": {field(t, page, "_aicoded_form")},
		"_aicoded_csrf": {field(t, page, "_aicoded_csrf")},
		"visitor":       {"vis_gone"},
		"priority":      {"true"},
	})
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, page, "This visitor&#39;s account no longer exists.")
}

// The link and the button of the home page sign a visitor in and out in Chrome.
func TestRepairRequestsSignIn(t *testing.T) {
	s := *startExamples(t)
	s.app, s.onStop = "repair-requests", nil
	ctx := browser(t)
	var signedIn, signedOut string
	require.NoError(t, chromedp.Run(ctx,
		chromedp.Navigate(s.url("/")),
		chromedp.Click(`a[href^="/_aicoded/visitor/login"]`),
		chromedp.Click(`input[value="vis_test"] + button`),
		chromedp.WaitVisible(`a[href="/requests/new"]`),
		chromedp.Location(&signedIn),
		chromedp.Click(`header a`),
		chromedp.Click(`form[action="/_aicoded/visitor/logout"] button`),
		chromedp.WaitVisible(`a[href^="/_aicoded/visitor/login"]`),
		chromedp.Location(&signedOut),
	))
	assert.Equal(t, s.url("/requests"), signedIn)
	assert.Equal(t, s.url("/"), signedOut)
	noViolations(t, ctx)
}
