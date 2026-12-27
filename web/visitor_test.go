package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/internal/identity"
	"aicoded.dev/framework/runnerproto"
)

// withVisitor puts a signed-in visitor and their token in ctx, as the viewer check does.
func withVisitor(ctx context.Context, id string, roles ...string) context.Context {
	return identity.WithToken(identity.WithVisitor(ctx, identity.Visitor{ID: id, Name: "Zoë", Roles: roles}), "v1."+id)
}

func visitorToken(id string) string {
	return mintCSRF(testSession.CSRFKey, visitorForms, testSession.App, id, time.Now())
}

// seen is whom a hook sees.
type seen struct{ viewer, visitor, token string }

func see(ctx context.Context) seen {
	return seen{auth.Viewer(ctx).Subject, auth.Visitor(ctx).ID, identity.Token(ctx)}
}

var (
	noOne    = seen{}
	visitorA = seen{visitor: "vis_a", token: "v1.vis_a"}
)

// visitorSite is a site whose pages record whom their Data sees.
type visitorSite struct {
	h    http.Handler
	log  *callLog
	root *fakeRoute
	saw  map[string]seen
}

func newVisitorSite(opts Options) *visitorSite {
	s := &visitorSite{log: &callLog{}, saw: map[string]seen{}}
	routes := map[string]Route{}
	for path, a := range map[string]Access{
		"/":            {Public: true},
		"/plain":       {Public: true},
		"/open":        {Public: true, VisitorOptional: true},
		"/mine":        {Visitor: true},
		"/mine/list":   {},
		"/mine/public": {Public: true},
		"/mine/staff":  {Roles: []string{"*"}},
		"/ab":          {Visitor: true, VisitorRoles: []string{"a", "b"}},
		"/ab/c":        {Visitor: true, VisitorRoles: []string{"c"}},
		"/staff":       {Roles: []string{"premium"}},
		"/staff/mine":  {Visitor: true},
	} {
		r := &fakeRoute{name: path, access: a, log: s.log, children: "/none", look: func(ctx context.Context, _ *Request) { s.saw[path] = see(ctx) }}
		r.layout = slices.Contains([]string{"/", "/mine", "/ab"}, path)
		routes[path] = r
		if path == "/" {
			s.root = r
		}
	}
	s.h = New(routes, opts)
	return s
}

// as serves r to the visitor id, with visitor roles.
func (s *visitorSite) as(id string, r *http.Request, roles ...string) *httptest.ResponseRecorder {
	return answer(s.h, r.WithContext(withVisitor(r.Context(), id, roles...)))
}

// staff returns a request of an employee with every employees' role of the site.
func staff(method, target, subject string, form url.Values) *http.Request {
	return withToken(request(method, target, subject, form, "premium"))
}

func TestVisitorPage(t *testing.T) {
	s := newVisitorSite(Options{})
	w := s.as("vis_a", get("/mine/list"))
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, visitorA, s.saw["/mine/list"])

	before := len(s.log.all())
	for who, r := range map[string]*http.Request{"no one": get("/mine/list"), "an employee": staff(http.MethodGet, "/mine/list", "alice", nil)} {
		w := answer(s.h, r)
		assert.Equal(t, http.StatusUnauthorized, w.Code, who)
		assert.Contains(t, w.Body.String(), "Sign in to this site.", who)
	}
	assert.Len(t, s.log.all(), before, "refused before any hook")
}

func TestVisitorNeverOpensEmployeesPage(t *testing.T) {
	s := newVisitorSite(Options{})
	w := s.as("vis_a", get("/staff"), "premium")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Contains(t, w.Body.String(), "company login")
	assert.Empty(t, s.log.all())
}

func TestVisitorClearedElsewhere(t *testing.T) {
	var saw []seen
	record := func(ctx context.Context) { saw = append(saw, see(ctx)) }
	s := newVisitorSite(Options{
		ErrorPage: &fakeErrorPage{data: func(ctx context.Context, _ *Request) error { record(ctx); return nil }},
		Sitemap: func(ctx context.Context, r *Request, _ ResponseWriter) ([]SitemapURL, error) {
			record(ctx)
			record(r.Context())
			return nil, nil
		},
	})
	for path, status := range map[string]int{"/sitemap.xml": 200, "/nope": 404, "/staff": 401} {
		assert.Equal(t, status, s.as("vis_a", get(path)).Code, path)
	}
	assert.Equal(t, []seen{noOne, noOne, noOne, noOne}, saw)
}

func TestVisitorOnErrorPage(t *testing.T) {
	var saw seen
	s := newVisitorSite(Options{ErrorPage: &fakeErrorPage{data: func(ctx context.Context, _ *Request) error { saw = see(ctx); return nil }}})
	assert.Equal(t, http.StatusForbidden, s.as("vis_a", get("/ab/c")).Code)
	assert.Equal(t, visitorA, saw)
}

func TestVisitorLayout(t *testing.T) {
	s := newVisitorSite(Options{})
	s.as("vis_a", get("/mine/list"))
	assert.Equal(t, visitorA, s.saw["/"])
	assert.Equal(t, visitorA, s.saw["/mine"])
}

func TestVisitorRoles(t *testing.T) {
	for _, c := range []struct {
		roles []string
		want  int
	}{
		{[]string{"b", "c"}, http.StatusOK},
		{[]string{"b"}, http.StatusForbidden},
		{[]string{"c"}, http.StatusForbidden},
		{nil, http.StatusForbidden},
	} {
		assert.Equal(t, c.want, newVisitorSite(Options{}).as("vis_a", get("/ab/c"), c.roles...).Code, c.roles)
	}
}

// A page without a rule, or with a public one, below a visitors' layout is a visitors' page.
func TestVisitorRuleInherited(t *testing.T) {
	s := newVisitorSite(Options{})
	for _, path := range []string{"/mine/list", "/mine/public"} {
		assert.Equal(t, http.StatusUnauthorized, answer(s.h, get(path)).Code, path)
		assert.Equal(t, http.StatusOK, s.as("vis_a", get(path)).Code, path)
	}
}

func TestMixedPathRefused(t *testing.T) {
	s := newVisitorSite(Options{})
	for _, path := range []string{"/mine/staff", "/staff/mine"} {
		assert.Equal(t, http.StatusForbidden, answer(s.h, staff(http.MethodGet, path, "alice", nil)).Code, path)
		assert.Equal(t, http.StatusUnauthorized, s.as("vis_a", get(path), "premium").Code, path)
		assert.Equal(t, http.StatusUnauthorized, answer(s.h, get(path)).Code, path)
	}
	assert.Empty(t, s.log.all())
}

// A rule with employees' roles, or with visitor roles but without Visitor, is an employees' one,
// also when it is public, on the page and above it.
func TestMisplacedRolesAreClosed(t *testing.T) {
	for _, c := range []struct {
		rule Access
		want int
	}{
		{Access{Public: true, Roles: []string{"premium"}}, http.StatusOK},
		{Access{Public: true, Roles: []string{"other"}}, http.StatusForbidden},
		{Access{Public: true, VisitorRoles: []string{"premium"}}, http.StatusForbidden},
		{Access{Public: true, VisitorOptional: true, VisitorRoles: []string{"premium"}}, http.StatusForbidden},
		{Access{VisitorRoles: []string{"premium"}}, http.StatusForbidden},
	} {
		h := New(map[string]Route{
			"/a":   &fakeRoute{name: "/a", access: c.rule, log: &callLog{}},
			"/a/b": &fakeRoute{name: "/a/b", access: Access{Public: true}, log: &callLog{}},
		}, Options{})
		for _, path := range []string{"/a", "/a/b"} {
			visitor := get(path)
			visitor = visitor.WithContext(withVisitor(visitor.Context(), "vis_a", "premium"))
			assert.Equal(t, http.StatusUnauthorized, answer(h, get(path)).Code, "%s as no one: %+v", path, c.rule)
			assert.Equal(t, http.StatusUnauthorized, answer(h, visitor).Code, "%s as a visitor: %+v", path, c.rule)
			assert.Equal(t, c.want, answer(h, staff(http.MethodGet, path, "alice", nil)).Code, "%s as an employee: %+v", path, c.rule)
		}
	}
}

func TestOptionalPage(t *testing.T) {
	for _, c := range []struct {
		path, visitor string
		r             *http.Request
		want          seen
	}{
		{"/open", "vis_a", get("/open"), visitorA},
		{"/open", "", get("/open"), noOne},
		{"/open", "", staff(http.MethodGet, "/open", "alice", nil), noOne},
		{"/plain", "vis_a", get("/plain"), noOne},
	} {
		s := newVisitorSite(Options{})
		if c.visitor != "" {
			c.r = c.r.WithContext(withVisitor(c.r.Context(), c.visitor))
		}
		require.Equal(t, http.StatusOK, answer(s.h, c.r).Code, c.path)
		assert.Equal(t, map[string]seen{"/": c.want, c.path: c.want}, s.saw, "%s as %q", c.path, c.visitor)
	}
}

// A request that names both a viewer and a visitor, which no token does, is served as no one.
func TestTwoIdentitiesAreNone(t *testing.T) {
	s := newVisitorSite(Options{})
	for path, status := range map[string]int{"/staff": 401, "/mine/list": 401, "/open": 200} {
		assert.Equal(t, status, s.as("vis_a", staff(http.MethodGet, path, "alice", nil)).Code, path)
	}
	assert.Equal(t, noOne, s.saw["/open"])
}

func TestOptionalNeverCachedOrCompressedCrossSite(t *testing.T) {
	s := newVisitorSite(Options{})
	s.root.headers = http.Header{"Cache-Control": {"public, max-age=60"}, "Etag": {"v1"}}
	s.root.assets = []string{strings.Repeat("x", minGzip)}
	ask := func(path, visitor string) http.Header {
		r := get(path)
		r.Header.Set("Accept-Encoding", "gzip")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
		if visitor != "" {
			r = r.WithContext(withVisitor(r.Context(), visitor))
		}
		w := answer(s.h, r)
		require.Equal(t, http.StatusOK, w.Code, path)
		return w.Header()
	}
	for _, c := range []struct{ path, visitor string }{{"/open", ""}, {"/open", "vis_a"}, {"/mine/list", "vis_a"}} {
		h := ask(c.path, c.visitor)
		assertUncached(t, h, c.path+" as "+c.visitor)
		assert.Empty(t, h.Get("Content-Encoding"), "%s as %q", c.path, c.visitor)
	}
	h := ask("/plain", "")
	assert.Equal(t, "public, max-age=60", h.Get("Cache-Control"))
	assert.NotEmpty(t, h.Get("ETag"))
	assert.Equal(t, "gzip", h.Get("Content-Encoding"))
}

func TestOptionalPageIgnoresIfNoneMatch(t *testing.T) {
	s := newVisitorSite(Options{})
	s.root.headers = http.Header{"Cache-Control": {"public, max-age=60"}, "Etag": {"v1"}}
	for _, visitor := range []string{"", "vis_a"} {
		r := get("/open")
		r.Header.Set("If-None-Match", "*")
		if visitor != "" {
			r = r.WithContext(withVisitor(r.Context(), visitor))
		}
		w := answer(s.h, r)
		assert.Equal(t, http.StatusOK, w.Code, "as %q", visitor)
		assert.NotEmpty(t, w.Body.String(), "as %q", visitor)
		assertUncached(t, w.Header(), "as "+visitor)
	}
}

// visitorPost posts the form of path with the form token, marked same-origin when mark is set.
func visitorPost(path, token string, mark bool) *http.Request {
	r := request(http.MethodPost, path, "", url.Values{FormField: {path + ".form"}, CSRFField: {token}})
	if mark {
		r.Header.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
	}
	return r
}

func TestVisitorPost(t *testing.T) {
	for _, c := range []struct {
		path, visitor, token string
		mark                 bool
		want                 int
	}{
		{"/mine/list", "vis_a", visitorToken("vis_a"), false, http.StatusForbidden},
		{"/mine/list", "vis_a", "", true, http.StatusForbidden},
		{"/mine/list", "vis_a", visitorToken("vis_a"), true, http.StatusOK},
		{"/mine/list", "", "", true, http.StatusUnauthorized},
		{"/open", "", "", false, http.StatusForbidden},
		{"/open", "", "", true, http.StatusOK},
		{"/open", "vis_a", "", true, http.StatusForbidden},
		{"/open", "vis_a", visitorToken("vis_a"), false, http.StatusForbidden},
		{"/open", "vis_a", visitorToken("vis_a"), true, http.StatusOK},
	} {
		s := newVisitorSite(Options{})
		r := visitorPost(c.path, c.token, c.mark)
		if c.visitor != "" {
			r = r.WithContext(withVisitor(r.Context(), c.visitor))
		}
		assert.Equal(t, c.want, answer(s.h, r).Code, "%+v", c)
		assert.Equal(t, c.want == http.StatusOK, slices.Contains(s.log.all(), c.path+".process"), "%+v", c)
	}
}

// A form from an opaque origin is refused even with the mark and the form token.
func TestVisitorPostFromOpaqueOrigin(t *testing.T) {
	for _, path := range []string{"/mine/list", "/open"} {
		r := visitorPost(path, visitorToken("vis_a"), true)
		r.Header.Set("Origin", "null")
		assert.Equal(t, http.StatusForbidden, newVisitorSite(Options{}).as("vis_a", r).Code, path)
	}
}

func TestVisitorFormBoundToVisitor(t *testing.T) {
	s := newVisitorSite(Options{})
	for _, path := range []string{"/mine/list", "/open"} {
		assert.Equal(t, http.StatusForbidden, s.as("vis_b", visitorPost(path, visitorToken("vis_a"), true)).Code, "another visitor's at %s", path)
		assert.Equal(t, http.StatusForbidden, s.as("vis_a", visitorPost(path, token("vis_a"), true)).Code, "an employee's at %s", path)
	}
	for tok, want := range map[string]int{visitorToken("vis_a"): http.StatusForbidden, token("vis_a"): http.StatusOK} {
		r := staff(http.MethodPost, "/staff", "vis_a", url.Values{FormField: {"/staff.form"}, CSRFField: {tok}})
		assert.Equal(t, want, answer(s.h, r).Code)
	}
}

func TestVisitorLive(t *testing.T) {
	tool := func(a Access) Route {
		return &callRoute{fakeRoute: fakeRoute{access: a, log: &callLog{}},
			handle: func(ctx context.Context, _ *Request, _ string, _ json.RawMessage) (any, error) {
				return auth.Visitor(ctx).ID + "|" + auth.Viewer(ctx).Subject, nil
			}}
	}
	srv := serveRoutes(t, map[string]Route{
		"/mine":  tool(Access{Visitor: true}),
		"/open":  tool(Access{Public: true, VisitorOptional: true}),
		"/staff": tool(Access{Roles: []string{"*"}}),
	})
	header := func(visitor string, mark bool) http.Header {
		h := http.Header{"Origin": {srv.URL}, "X-Test-Visitor": {visitor}}
		if mark {
			h.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
		}
		return h
	}
	refused := func(path, visitor string, mark bool, want int) {
		_, status, err := dialLive(t, srv, path, "", header(visitor, mark))
		require.Error(t, err)
		assert.Equal(t, want, status, "%s as %q", path, visitor)
	}
	refused("/mine/__ws", "vis_a", false, http.StatusForbidden)
	refused("/mine/__ws", "", true, http.StatusUnauthorized)
	refused("/open/__ws", "vis_a", false, http.StatusForbidden)
	refused("/staff/__ws", "vis_a", true, http.StatusUnauthorized)
	refused("/open/__ws", "", false, http.StatusForbidden)

	c, _, err := dialLive(t, srv, "/open/__ws", "", header("", true))
	require.NoError(t, err)
	readFrame(t, c)
	call(t, c, 1, "rk000002", "who", `null`)
	assert.Equal(t, "|", readFrame(t, c)["value"], "as no one")

	for i := range maxConnsPerViewer {
		path := []string{"/mine/__ws", "/open/__ws"}[i%2]
		c, _, err := dialLive(t, srv, path, "", header("vis_a", true))
		require.NoError(t, err)
		readFrame(t, c)
		call(t, c, 1, "rk000002", "who", `null`)
		assert.Equal(t, "vis_a|", readFrame(t, c)["value"], path)
	}
	refused("/mine/__ws", "vis_a", true, http.StatusTooManyRequests)
	_, _, err = dialLive(t, srv, "/mine/__ws", "", header("vis_b", true))
	require.NoError(t, err)
	_, _, err = dialLive(t, srv, "/staff/__ws", "vis_a", nil)
	require.NoError(t, err, "an employee with the visitor's id as subject")
}
