package web

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sized is a page of exactly n bytes.
type sized struct {
	*fakeRoute
	n int
}

func (r sized) NewState() RouteState { return &sizedState{fakeState{route: r.fakeRoute}, r.n} }

type sizedState struct {
	fakeState
	n int
}

func (s *sizedState) Write(w io.Writer) error {
	_, err := w.Write(bytes.Repeat([]byte("x"), s.n))
	return err
}

// sizedPages returns an app with the pages /book (public) and /admin (signed-in viewers), each of n
// bytes, whose Data sets the headers data.
func sizedPages(n int, data http.Header) http.Handler {
	return New(map[string]Route{
		"/book":  sized{&fakeRoute{access: Access{Public: true}, log: &callLog{}, headers: data}, n},
		"/admin": sized{&fakeRoute{access: Access{Roles: []string{"*"}}, log: &callLog{}, headers: data}, n},
	}, Options{})
}

// getSized gets path of sizedPages(n, data) as subject, accepting gzip, with the headers set.
func getSized(n int, data http.Header, path, subject string, set http.Header) *httptest.ResponseRecorder {
	r := request(http.MethodGet, path, subject, nil)
	r.Header.Set("Accept-Encoding", "gzip")
	for name, values := range set {
		r.Header[name] = values
	}
	w := httptest.NewRecorder()
	sizedPages(n, data).ServeHTTP(w, r)
	return w
}

func TestGzipSafe(t *testing.T) {
	for _, c := range []struct {
		path, subject string
		cookie        []string
		always        bool
	}{
		{"/book", "", nil, true},
		{"/book", "", []string{"__Host-a=1"}, false},
		{"/admin", "alice", nil, false},
	} {
		for _, site := range []struct {
			values []string
			safe   bool
		}{
			{nil, false},
			{[]string{"same-origin"}, true},
			{[]string{"none"}, true},
			{[]string{"same-site"}, false},
			{[]string{"cross-site"}, false},
			{[]string{"same-origin", "same-origin"}, false},
			{[]string{"same-origin, none"}, false},
		} {
			w := getSized(1024, nil, c.path, c.subject, http.Header{"Cookie": c.cookie, "Sec-Fetch-Site": site.values})
			require.Equal(t, http.StatusOK, w.Code)
			assert.Equal(t, c.always || site.safe, w.Header().Get("Content-Encoding") == "gzip", "%s, cookie %q, Sec-Fetch-Site %q", c.path, c.cookie, site.values)
		}
	}
}

func TestGzipSize(t *testing.T) {
	w := getSized(1023, nil, "/book", "", nil)
	assert.Empty(t, w.Header().Values("Content-Encoding"))
	assert.Equal(t, 1023, w.Body.Len())

	for range 2 { // the second page reuses the first one's writer
		w = getSized(1024, nil, "/book", "", nil)
		assert.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
		zr, err := gzip.NewReader(w.Body)
		require.NoError(t, err)
		page, err := io.ReadAll(zr)
		require.NoError(t, err)
		assert.Equal(t, bytes.Repeat([]byte("x"), 1024), page)
	}
}

func TestGzipRefused(t *testing.T) {
	for _, accept := range [][]string{nil, {"br"}, {"gzip;q=0"}} {
		w := getSized(1024, nil, "/book", "", http.Header{"Accept-Encoding": accept})
		assert.Empty(t, w.Header().Values("Content-Encoding"), accept)
		assert.Equal(t, 1024, w.Body.Len(), accept)
	}
}

func TestPageVary(t *testing.T) {
	for _, n := range []int{10, 1024} {
		assert.Equal(t, []string{"Accept-Encoding"}, getSized(n, nil, "/book", "", nil).Header().Values("Vary"), n)
	}
	w := getSized(10, http.Header{"Etag": {"v1"}}, "/book", "", http.Header{"If-None-Match": {"*"}})
	assert.Equal(t, http.StatusNotModified, w.Code)
	assert.Equal(t, []string{"Accept-Encoding"}, w.Header().Values("Vary"))

	for _, c := range []struct{ app, want []string }{
		{[]string{"Cookie"}, []string{"Cookie", "Accept-Encoding"}},
		{[]string{"accept-encoding"}, []string{"accept-encoding"}},
		{[]string{"Cookie, Accept-encoding"}, []string{"Cookie, Accept-encoding"}},
		{[]string{"*"}, []string{"*"}},
	} {
		w := getSized(10, http.Header{"Vary": c.app}, "/book", "", nil)
		assert.Equal(t, c.want, w.Header().Values("Vary"))
	}
}

func TestGzipSharesETag(t *testing.T) {
	tag := http.Header{"Etag": {"v1"}}
	compressed := getSized(1024, tag, "/book", "", nil)
	plain := getSized(1024, tag, "/book", "", http.Header{"Accept-Encoding": nil})
	assert.Equal(t, "gzip", compressed.Header().Get("Content-Encoding"))
	assert.Empty(t, plain.Header().Values("Content-Encoding"))
	assert.NotEmpty(t, plain.Header().Get("ETag"))
	assert.Equal(t, plain.Header().Get("ETag"), compressed.Header().Get("ETag"))
}

// A real server, since a recorder keeps what is written to a HEAD.
func TestGzipHead(t *testing.T) {
	pages := sizedPages(1024, http.Header{"Etag": {"v1"}})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages.ServeHTTP(w, r.WithContext(withViewer(r.Context(), "")))
	}))
	defer srv.Close()
	ask := func(method string) (http.Header, []byte) {
		r, err := http.NewRequestWithContext(t.Context(), method, srv.URL+"/book", nil)
		require.NoError(t, err)
		r.Header.Set("Accept-Encoding", "gzip")
		resp, err := srv.Client().Do(r)
		require.NoError(t, err)
		defer resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.Header, body
	}
	get, page := ask(http.MethodGet)
	head, none := ask(http.MethodHead)
	assert.NotEmpty(t, page)
	assert.Empty(t, none)
	assert.Equal(t, "gzip", head.Get("Content-Encoding"))
	for _, name := range []string{"Content-Encoding", "Vary", "ETag"} {
		assert.NotEmpty(t, head.Values(name), name)
		assert.Equal(t, get.Values(name), head.Values(name), name)
	}
}

func TestHookEncodingDropped(t *testing.T) {
	hook := http.Header{"Content-Encoding": {"br"}, "Content-Length": {"3"}, "Etag": {"v1"}}
	for status, set := range map[int]http.Header{http.StatusOK: nil, http.StatusNotModified: {"If-None-Match": {"*"}}} {
		w := getSized(10, hook, "/book", "", set)
		assert.Equal(t, status, w.Code)
		assert.Empty(t, w.Header().Values("Content-Encoding"), status)
		assert.Empty(t, w.Header().Values("Content-Length"), status)
	}
}

func TestErrorPageIsPlain(t *testing.T) {
	s := cachedSite("rel_1", http.Header{"Content-Encoding": {"br"}, "Content-Length": {"3"}})
	s.routes["/book"].data = NotFound()
	for _, path := range []string{"/nowhere", "/book"} {
		r := request(http.MethodGet, path, "", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		w := s.serve(r)
		assert.Equal(t, http.StatusNotFound, w.Code, path)
		assert.Empty(t, w.Header().Values("Content-Encoding"), path)
		assert.Empty(t, w.Header().Values("Content-Length"), path)
	}
}
