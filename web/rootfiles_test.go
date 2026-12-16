package web

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testRootFiles = fstest.MapFS{"root/robots.txt": {Data: []byte("User-agent: *\n")}, "root/favicon.ico": {Data: []byte{0, 0, 1, 0}}}

func TestRootFileOrPage(t *testing.T) {
	open, closed := Access{Public: true}, Access{Roles: []string{"*"}}
	for name, c := range map[string]struct {
		method string
		access Access // of the page /s_lang
		fsys   fs.FS
		viewer string
		status int
		kind   string
	}{
		"the file":                       {"GET", open, testRootFiles, "", 200, "text/plain; charset=utf-8"},
		"before a page behind sign-in":   {"GET", closed, testRootFiles, "", 200, "text/plain; charset=utf-8"},
		"HEAD":                           {"HEAD", open, testRootFiles, "", 200, "text/plain; charset=utf-8"},
		"POST goes to the page":          {"POST", closed, testRootFiles, "", 401, "text/html; charset=utf-8"},
		"no file, an open page":          {"GET", open, nil, "", 200, "text/html; charset=utf-8"},
		"no file, a page behind sign-in": {"GET", closed, nil, "", 401, "text/html; charset=utf-8"},
		"no file, signed in":             {"GET", closed, nil, "alice", 200, "text/html; charset=utf-8"},
	} {
		h := New(map[string]Route{"/s_lang": &fakeRoute{name: "lang", access: c.access, log: &callLog{}}}, Options{Assets: c.fsys})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(c.method, "/robots.txt", c.viewer, nil))
		assert.Equal(t, c.status, w.Code, name)
		assert.Equal(t, c.kind, w.Header().Get("Content-Type"), name)
		if c.method == http.MethodHead {
			assert.Empty(t, w.Body.String(), name)
		}
	}
}

func TestRootFileCaching(t *testing.T) {
	get := func(fsys fs.FS, path, ifNoneMatch string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		if ifNoneMatch != "" {
			r.Header.Set("If-None-Match", ifNoneMatch)
		}
		w := httptest.NewRecorder()
		New(nil, Options{Assets: fsys}).ServeHTTP(w, r)
		return w
	}
	w := get(testRootFiles, "/robots.txt", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "User-agent: *\n", w.Body.String())
	assert.Equal(t, "no-cache", w.Header().Get("Cache-Control"))
	assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, csp, w.Header().Get("Content-Security-Policy"))
	etag := w.Header().Get("ETag")
	assert.Regexp(t, `^"[^"]+"$`, etag)

	for _, sent := range []string{etag, `"x", ` + etag, "W/" + etag} {
		w = get(testRootFiles, "/robots.txt", sent)
		assert.Equal(t, http.StatusNotModified, w.Code, sent)
		assert.Equal(t, etag, w.Header().Get("ETag"), sent)
		assert.Empty(t, w.Body.String(), sent)
	}
	w = get(fstest.MapFS{"root/robots.txt": {Data: []byte("User-agent: x\n")}}, "/robots.txt", etag)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.NotEqual(t, etag, w.Header().Get("ETag"))
	assert.Equal(t, "image/x-icon", get(testRootFiles, "/favicon.ico", "").Header().Get("Content-Type"))
}

func TestRootFileIsNoAsset(t *testing.T) {
	h := New(nil, Options{Assets: testRootFiles})
	for _, name := range []string{"root/robots.txt", "root/favicon.ico", "root%2Frobots.txt"} {
		assert.Equal(t, http.StatusNotFound, getAsset(t, h, http.MethodGet, name, nil).Code, name)
	}
	assert.Empty(t, h.(*mux).assets.files, "a refused name is not loaded")
}
