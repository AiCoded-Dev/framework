package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/internal/identity"
	"aicoded.dev/framework/runnerproto"
)

// seenRoute is a fakeRoute whose Data records the viewer, viewer token and form token it sees.
type seenRoute struct {
	fakeRoute
	viewer      auth.Identity
	token, csrf string
}

func (s *seenRoute) NewState() RouteState {
	return &seenState{fakeState: fakeState{route: &s.fakeRoute}, seen: s}
}

type seenState struct {
	fakeState
	seen *seenRoute
}

func (s *seenState) Data(ctx context.Context, r *Request, w ResponseWriter) error {
	s.seen.viewer, s.seen.token, s.seen.csrf = auth.Viewer(ctx), identity.Token(ctx), r.CSRFToken()
	return s.fakeState.Data(ctx, r, w)
}

// publicSite serves / (a public layout), /book (public), /about (no rule) and /admin (admin only).
func publicSite() (*site, *seenRoute) {
	log := &callLog{}
	root := &seenRoute{fakeRoute: fakeRoute{name: "root", access: Access{Public: true}, log: log, children: "/book", layout: true}}
	routes := map[string]Route{
		"/":      root,
		"/book":  &fakeRoute{name: "book", access: Access{Public: true}, log: log},
		"/about": &fakeRoute{name: "about", log: log},
		"/admin": &fakeRoute{name: "admin", access: Access{Roles: []string{"admin"}}, log: log},
	}
	return &site{log: log, h: New(routes, Options{})}, root
}

// withToken adds a viewer token to r's context, as the viewer check does.
func withToken(r *http.Request) *http.Request {
	return r.WithContext(identity.WithToken(r.Context(), "v1.alice"))
}

func TestPublicServedAnonymous(t *testing.T) {
	s, _ := publicSite()
	w := s.serve(request(http.MethodGet, "/book", "", nil))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "<root><book></book></root>", w.Body.String())

	w = s.serve(request(http.MethodGet, "/", "", nil))
	assert.Equal(t, http.StatusFound, w.Code)
	assert.Equal(t, "/book", w.Header().Get("Location"))
}

func TestNonPublicNeeds401(t *testing.T) {
	s, _ := publicSite()
	for _, p := range []string{"/admin", "/about"} {
		assert.Equal(t, http.StatusUnauthorized, s.serve(request(http.MethodGet, p, "", nil)).Code, p)
	}
	assert.Equal(t, http.StatusUnauthorized, s.serve(request(http.MethodPost, "/admin", "", url.Values{})).Code)
	assert.Empty(t, s.log.all())
}

func TestUnknownPathIs404(t *testing.T) {
	s, _ := publicSite()
	for _, p := range []string{"/nowhere", "/book/x", "/nowhere/__ws"} {
		assert.Equal(t, http.StatusNotFound, s.serve(request(http.MethodGet, p, "", nil)).Code, "anonymous at %s", p)
		assert.Equal(t, http.StatusNotFound, s.serve(request(http.MethodGet, p, "alice", nil)).Code, "signed in at %s", p)
	}
	assert.Equal(t, http.StatusNotFound, s.serve(request(http.MethodPost, "/nowhere", "", url.Values{})).Code)
	assert.Empty(t, s.log.all())
}

// A page with no rule under a public layout is open to every signed-in viewer, as "*" is.
func TestPageWithoutRuleUnderPublicLayout(t *testing.T) {
	s, _ := publicSite()
	assert.Equal(t, http.StatusOK, s.serve(request(http.MethodGet, "/about", "alice", nil)).Code)
	assert.Equal(t, http.StatusForbidden, s.serve(request(http.MethodGet, "/admin", "alice", nil)).Code)
}

func TestPublicDropsIdentity(t *testing.T) {
	s, root := publicSite()
	w := s.serve(withToken(request(http.MethodGet, "/book", "alice", nil, "admin")))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, auth.Identity{}, root.viewer)
	assert.Empty(t, root.token)
	assert.Empty(t, root.csrf, "a public page has no form token")
}

func TestPublicLayoutOnAdminPath(t *testing.T) {
	s, root := publicSite()
	w := s.serve(withToken(request(http.MethodGet, "/admin", "alice", nil, "admin")))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "alice", root.viewer.Subject)
	assert.Equal(t, "v1.alice", root.token)
	assert.NotEmpty(t, root.csrf)
}

func TestPublicPostNeedsMark(t *testing.T) {
	sameOrigin := map[string]string{runnerproto.SameOriginHeader: runnerproto.SameOriginValue, "Origin": "http://site.test", "Sec-Fetch-Site": "same-origin"}
	for _, tc := range []struct {
		name    string
		subject string
		header  map[string]string
		noToken bool
		want    int
	}{
		{"marked", "", sameOrigin, false, http.StatusOK},
		{"marked, no form token", "", sameOrigin, true, http.StatusOK},
		{"no mark", "", map[string]string{"Origin": "http://site.test", "Sec-Fetch-Site": "same-origin"}, false, http.StatusForbidden},
		{"other mark", "", map[string]string{runnerproto.SameOriginHeader: "true", "Origin": "http://site.test"}, false, http.StatusForbidden},
		{"cross-site", "", map[string]string{runnerproto.SameOriginHeader: runnerproto.SameOriginValue, "Sec-Fetch-Site": "cross-site"}, false, http.StatusForbidden},
		{"opaque origin", "", map[string]string{runnerproto.SameOriginHeader: runnerproto.SameOriginValue, "Origin": "null"}, false, http.StatusForbidden},
		{"signed in, no mark", "alice", map[string]string{"Origin": "http://site.test"}, false, http.StatusForbidden},
	} {
		s, _ := publicSite()
		form := url.Values{FormField: {"book.form"}}
		if !tc.noToken {
			form.Set(CSRFField, token(tc.subject))
		}
		r := request(http.MethodPost, "/book", tc.subject, form)
		for k, v := range tc.header {
			r.Header.Set(k, v)
		}
		assert.Equal(t, tc.want, s.serve(r).Code, tc.name)
		assert.Equal(t, tc.want == http.StatusOK, slices.Contains(s.log.all(), "book.process"), tc.name)
	}
}

// watchedBody records whether anything read it.
type watchedBody struct{ read bool }

func (b *watchedBody) Read([]byte) (int, error) { b.read = true; return 0, io.EOF }
func (b *watchedBody) Close() error             { return nil }

func TestUnmarkedPublicPostIsNotRead(t *testing.T) {
	s, _ := publicSite()
	body := &watchedBody{}
	r := request(http.MethodPost, "/book", "", nil)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Body, r.ContentLength = body, maxBodyBytes*2
	assert.Equal(t, http.StatusForbidden, s.serve(r).Code)
	assert.False(t, body.read)
	assert.Empty(t, s.log.all(), "refused before any hook")
}

func TestNonPublicPostStillNeedsCSRF(t *testing.T) {
	s, _ := publicSite()
	r := request(http.MethodPost, "/admin", "alice", url.Values{FormField: {"admin.form"}}, "admin")
	r.Header.Set(runnerproto.SameOriginHeader, "1")
	assert.Equal(t, http.StatusForbidden, s.serve(r).Code)

	r = post("/admin", "alice", "admin.form", "admin")
	r.Header.Set(runnerproto.SameOriginHeader, "1")
	assert.Equal(t, http.StatusOK, s.serve(r).Code)
	assert.Contains(t, s.log.all(), "admin.process")
}

func TestPublicLiveAnonymous(t *testing.T) {
	log := &callLog{}
	tool := &callRoute{fakeRoute: fakeRoute{name: "tool", access: Access{Public: true}, log: log},
		handle: func(ctx context.Context, _ *Request, _ string, _ json.RawMessage) (any, error) {
			return auth.Viewer(ctx).Subject + "|" + identity.Token(ctx), nil
		}}
	srv := serveRoutes(t, map[string]Route{
		"/":           &fakeRoute{name: "root", access: Access{Public: true}, log: log, layout: true, children: "/live"},
		"/live":       &liveRoute{fakeRoute: fakeRoute{name: "live", access: Access{Public: true}, log: log}, key: "rk000001"},
		"/tool":       tool,
		"/admin/live": &liveRoute{fakeRoute: fakeRoute{name: "admin", access: Access{Roles: []string{"admin"}}, log: log}, key: "rk000003"},
	})

	marked := func() http.Header {
		return http.Header{runnerproto.SameOriginHeader: {runnerproto.SameOriginValue}, "Origin": {srv.URL}, "Sec-Fetch-Site": {"same-origin"}}
	}
	for range maxConnsPerViewer + 1 {
		c, _, err := dialLive(t, srv, "/live/__ws", "", marked())
		require.NoError(t, err, "anonymous connections are not capped per viewer")
		assert.Equal(t, "init", readFrame(t, c)["t"])
	}

	c, _, err := dialLive(t, srv, "/tool/__ws", "alice:admin", marked())
	require.NoError(t, err)
	readFrame(t, c)
	call(t, c, 1, "rk000002", "who", `null`)
	assert.Equal(t, "|", readFrame(t, c)["value"], "a call on a public page runs anonymous")

	opened := len(log.all())
	for _, tc := range []struct {
		path   string
		header http.Header
		want   int
	}{
		{"/live/__ws", http.Header{"Origin": {srv.URL}, "Sec-Fetch-Site": {"same-origin"}}, http.StatusForbidden},
		{"/live/__ws", http.Header{runnerproto.SameOriginHeader: {"true"}, "Origin": {srv.URL}}, http.StatusForbidden},
		{"/live/__ws", http.Header{runnerproto.SameOriginHeader: {runnerproto.SameOriginValue}, "Origin": {"https://evil.example"}}, http.StatusForbidden},
		{"/admin/live/__ws", marked(), http.StatusUnauthorized},
	} {
		_, status, err := dialLive(t, srv, tc.path, "", tc.header)
		require.Error(t, err, "%s %v", tc.path, tc.header)
		assert.Equal(t, tc.want, status, "%s %v", tc.path, tc.header)
	}
	assert.Len(t, log.all(), opened, "refused before any hook")
}
