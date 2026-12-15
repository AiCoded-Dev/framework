package web

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/runner"
	"aicoded.dev/framework/runnerproto"
)

// writeRoute is a fakeRoute that logs when its template is written.
type writeRoute struct{ *fakeRoute }

func (r writeRoute) NewState() RouteState { return &writeState{fakeState{route: r.fakeRoute}} }

type writeState struct{ fakeState }

func (s *writeState) Write(w io.Writer) error {
	s.route.log.add(s.route.name + ".write")
	return s.fakeState.Write(w)
}

// cachedSite serves / (a public layout), /book (public) and /admin (signed-in viewers) as the
// release version. The Data of /book and /admin sets the headers h.
func cachedSite(version string, h http.Header) *site {
	log := &callLog{}
	rs := map[string]*fakeRoute{
		"/":      {name: "root", access: Access{Public: true}, log: log, layout: true, children: "/book"},
		"/book":  {name: "book", access: Access{Public: true}, log: log, headers: h},
		"/admin": {name: "admin", access: Access{Roles: []string{"*"}}, log: log, headers: h},
	}
	routes := map[string]Route{}
	for p, r := range rs {
		routes[p] = writeRoute{r}
	}
	session := *testSession
	session.Version = version
	pages := New(routes, Options{})
	return &site{log: log, routes: rs, h: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages.ServeHTTP(w, r.WithContext(runner.With(r.Context(), &session)))
	})}
}

// book requests /book with the given If-None-Match headers.
func (s *site) book(ifNoneMatch ...string) *httptest.ResponseRecorder {
	r := request(http.MethodGet, "/book", "", nil)
	r.Header["If-None-Match"] = ifNoneMatch
	return s.serve(r)
}

func assertUncached(t *testing.T, h http.Header, msg string) {
	t.Helper()
	assert.Equal(t, []string{"no-store"}, h.Values("Cache-Control"), msg)
	for _, name := range []string{"ETag", "Last-Modified", "Expires"} {
		assert.Empty(t, h.Values(name), "%s: %s", msg, name)
	}
}

func TestCacheable(t *testing.T) {
	for name, c := range map[string]struct {
		set     http.Header
		control string
		tagged  bool
	}{
		"nothing":           {nil, "no-store", false},
		"ETag":              {http.Header{"Etag": {"v1"}}, "no-cache", true},
		"empty ETag":        {http.Header{"Etag": {""}}, "no-store", false},
		"Cache-Control":     {http.Header{"Cache-Control": {"public, max-age=300"}}, "public, max-age=300", false},
		"both":              {http.Header{"Etag": {"v1"}, "Cache-Control": {"public, max-age=31536000"}}, "public, max-age=31536000", true},
		"own no-store":      {http.Header{"Etag": {"v1"}, "Cache-Control": {"no-store"}}, "no-store", true},
		"Expires alone":     {http.Header{"Expires": {"Thu, 31 Dec 2099 00:00:00 GMT"}}, "no-store", false},
		"with a Set-Cookie": {http.Header{"Etag": {"v1"}, "Cache-Control": {"public"}, "Set-Cookie": {"__Host-a=1; Path=/; Secure"}}, "no-store", false},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			w := cachedSite("rel_1", c.set).serve(request(method, "/book", "", nil))
			h := w.Header()
			assert.Equal(t, http.StatusOK, w.Code, "%s %s", method, name)
			assert.Equal(t, c.control, h.Get("Cache-Control"), "%s %s", method, name)
			assert.Empty(t, h.Values("Expires"), "%s %s", method, name)
			if c.tagged {
				assert.Regexp(t, `^W/"[0-9a-f]{16}"$`, h.Get("ETag"), "%s %s", method, name)
			} else {
				assert.Empty(t, h.Values("ETag"), "%s %s", method, name)
			}
		}
	}
}

func TestLaterHookWins(t *testing.T) {
	s := cachedSite("rel_1", http.Header{"Cache-Control": {"max-age=2"}})
	s.routes["/"].headers = http.Header{"Cache-Control": {"max-age=1"}}
	assert.Equal(t, []string{"max-age=2"}, s.book().Header().Values("Cache-Control"))
}

func TestPrivatePagesAreNeverCached(t *testing.T) {
	s := cachedSite("rel_1", http.Header{"Etag": {"v1"}, "Cache-Control": {"public"}})
	for _, match := range []string{"", s.book().Header().Get("ETag"), "*"} {
		r := request(http.MethodGet, "/admin", "alice", nil)
		r.Header.Set("If-None-Match", match)
		w := s.serve(r)
		assert.Equal(t, http.StatusOK, w.Code, match)
		assertUncached(t, w.Header(), match)
	}
}

func TestNotModified(t *testing.T) {
	s := cachedSite("rel_1", http.Header{"Etag": {"v1"}, "Cache-Control": {"public, max-age=300"}})
	etag := s.book().Header().Get("ETag")
	require.NotEmpty(t, etag)
	strong := etag[len("W/"):]
	for _, match := range [][]string{{etag}, {strong}, {`"x", ` + etag}, {`"x"`, etag}, {"*"}} {
		before := len(s.log.all())
		w := s.book(match...)
		h := w.Header()
		assert.Equal(t, http.StatusNotModified, w.Code, match)
		assert.Empty(t, w.Body.String(), match)
		assert.Equal(t, etag, h.Get("ETag"), match)
		assert.Equal(t, "public, max-age=300", h.Get("Cache-Control"), match)
		assert.Equal(t, csp, h.Get("Content-Security-Policy"), match)
		assert.Empty(t, h.Values("Content-Type"), match)
		assert.Equal(t, []string{"root.guard", "book.guard", "root.init", "book.init", "root.data", "book.data"}, s.log.all()[before:], match)
	}
	for _, match := range []string{`"x"`, `""`} {
		assert.Equal(t, http.StatusOK, s.book(match).Code, match)
	}
	assert.Contains(t, s.log.all(), "book.write")

	untagged := cachedSite("rel_1", http.Header{"Cache-Control": {"public"}})
	assert.Equal(t, http.StatusOK, untagged.book("*").Code)
}

func TestNeverNotModified(t *testing.T) {
	s := cachedSite("rel_1", http.Header{"Etag": {"v1"}})
	etag := s.book().Header().Get("ETag")
	require.NotEmpty(t, etag)

	r := request(http.MethodPost, "/book", "", url.Values{FormField: {"book.form"}})
	r.Header.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
	r.Header.Set("If-None-Match", etag)
	w := s.serve(r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEmpty(t, w.Body.String())
	assertUncached(t, w.Header(), "a POST")

	s.routes["/book"].headers = http.Header{"Etag": {"v1"}, "Set-Cookie": {"__Host-a=1; Path=/; Secure"}}
	w = s.book(etag)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEmpty(t, w.Body.String())
	assertUncached(t, w.Header(), "a page that sets a cookie")
}

func TestETagHoldsRelease(t *testing.T) {
	tag := func(version string) string {
		return cachedSite(version, http.Header{"Etag": {"v1"}}).book().Header().Get("ETag")
	}
	rel1 := tag("rel_1")
	assert.Equal(t, `W/"405c6dbd09664efb"`, rel1, "sha256 of the release, a zero byte and the app's value")
	assert.Equal(t, rel1, tag("rel_1"))
	assert.NotEqual(t, rel1, tag("rel_2"))
	assert.Equal(t, http.StatusOK, cachedSite("rel_2", http.Header{"Etag": {"v1"}}).book(rel1).Code)
	dev := tag("dev")
	assert.NotEqual(t, dev, tag("dev"), "each start of aicoded dev has its own")
}

func TestErrorsDropCaching(t *testing.T) {
	cached := http.Header{
		"Etag": {"v1"}, "Last-Modified": {"Thu, 01 Jan 2026 00:00:00 GMT"},
		"Expires": {"Thu, 31 Dec 2099 00:00:00 GMT"}, "Cache-Control": {"public"},
	}
	for status, err := range map[int]error{
		http.StatusNotFound:            NotFound(),
		http.StatusSeeOther:            Redirect("/"),
		http.StatusInternalServerError: errors.New("x"),
	} {
		s := cachedSite("rel_1", cached)
		s.routes["/book"].data = err
		w := s.book()
		assert.Equal(t, status, w.Code)
		assertUncached(t, w.Header(), err.Error())
	}

	s := cachedSite("rel_1", cached)
	s.routes["/book"].name = "broken"
	w := s.book()
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assertUncached(t, w.Header(), "a template that fails")

	s = cachedSite("rel_1", cached)
	s.routes["/book"].invalid = true
	r := request(http.MethodPost, "/book", "", url.Values{FormField: {"book.form"}})
	r.Header.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
	w = s.serve(r)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, s.log.all(), "book.invalid")
	assertUncached(t, w.Header(), "a form with an error")
}

func TestTemplateCannotMakePageCacheable(t *testing.T) {
	s := cachedSite("rel_1", nil)
	s.routes["/admin"].late = http.Header{"Etag": {"v1"}, "Cache-Control": {"public"}}
	w := s.serve(request(http.MethodGet, "/admin", "alice", nil))
	assert.Equal(t, http.StatusOK, w.Code)
	assertUncached(t, w.Header(), "a page behind sign-in")

	s = cachedSite("rel_1", http.Header{"Etag": {"v1"}})
	s.routes["/book"].late = http.Header{"Set-Cookie": {"__Host-a=1; Path=/; Secure"}}
	w = s.book()
	assert.Equal(t, http.StatusOK, w.Code)
	assertUncached(t, w.Header(), "a public page that sets a cookie")
}
