package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/runner"
	"aicoded.dev/framework/runnerproto"
)

// fileSite serves / (a public layout), /file (public, as the route file) and /admin (signed-in
// viewers), whose Data answers as that of file does.
func fileSite(file *fakeRoute) *site {
	log := &callLog{}
	root := &fakeRoute{name: "root", access: Access{Public: true}, log: log, layout: true, children: "/file"}
	file.name, file.access, file.log = "file", Access{Public: true}, log
	admin := &fakeRoute{name: "admin", access: Access{Roles: []string{"*"}}, log: log, data: file.data, headers: file.headers}
	routes := map[string]*fakeRoute{"/": root, "/file": file, "/admin": admin}
	return &site{log: log, routes: routes, h: New(map[string]Route{"/": root, "/file": file, "/admin": admin}, Options{})}
}

// getFile gets /file, whose Data returns err.
func getFile(t *testing.T, err error) *httptest.ResponseRecorder {
	t.Helper()
	return fileSite(&fakeRoute{data: err}).serve(request(http.MethodGet, "/file", "", nil))
}

// asDownload returns nil for a download and err itself for any other error.
func asDownload(err error) error {
	if d := (*download)(nil); errors.As(err, &d) {
		return nil
	}
	return err
}

func TestDownload(t *testing.T) {
	for name, want := range map[string][2]string{
		"sale-median.csv": {"text/csv; charset=utf-8", `attachment; filename=sale-median.csv`},
		`a "b".TXT`:       {"text/plain; charset=utf-8", `attachment; filename="a \"b\".TXT"`},
		"área.pdf":        {"application/pdf", `attachment; filename*=utf-8''%C3%A1rea.pdf`},
		"page.html":       {"application/octet-stream", `attachment; filename=page.html`},
		"run.js":          {"application/octet-stream", `attachment; filename=run.js`},
		"logo.svg":        {"application/octet-stream", `attachment; filename=logo.svg`},
		"noext":           {"application/octet-stream", `attachment; filename=noext`},
	} {
		w := getFile(t, Download(name, []byte("<script>1</script>")))
		assert.Equal(t, http.StatusOK, w.Code, name)
		assert.Equal(t, want, [2]string{w.Header().Get("Content-Type"), w.Header().Get("Content-Disposition")}, name)
		assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"), name)
		assert.Equal(t, csp, w.Header().Get("Content-Security-Policy"), name)
		assert.Equal(t, "<script>1</script>", w.Body.String(), name)
	}
}

func TestDownloadRefused(t *testing.T) {
	for _, name := range []string{"", "a/b.csv", `a\b.csv`, "a\nb.csv", "a\x7f.csv", "\xff.csv", strings.Repeat("a", 256)} {
		assert.Equal(t, "E-WEB-008", errs.Code(Download(name, nil)), "%q", name)
	}
	require.NoError(t, asDownload(Download(strings.Repeat("a", 255), nil)))
	assert.Equal(t, "E-WEB-009", errs.Code(Download("a.zip", make([]byte, maxBodyBytes+1))))
	assert.NoError(t, asDownload(Download("a.zip", make([]byte, maxBodyBytes))))
}

func TestDownloadFromEachHook(t *testing.T) {
	file := Download("a.csv", []byte("a,b"))
	for _, err := range []error{file, fmt.Errorf("export: %w", file)} {
		for hook, route := range map[string]*fakeRoute{"init": {init: err}, "process": {process: err}, "data": {data: err}} {
			r := request(http.MethodGet, "/file", "", nil)
			if hook == "process" {
				r = request(http.MethodPost, "/file", "", url.Values{FormField: {"file.form"}})
				r.Header.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
			}
			s := fileSite(route)
			w := s.serve(r)
			assert.Equal(t, http.StatusOK, w.Code, hook)
			assert.Equal(t, "attachment; filename=a.csv", w.Header().Get("Content-Disposition"), hook)
			assertUncached(t, w.Header(), hook)
			assert.Equal(t, "a,b", w.Body.String(), hook)
			calls := s.log.all()
			assert.Equal(t, "file."+hook, calls[len(calls)-1])
		}
	}
}

func TestDownloadIsGuarded(t *testing.T) {
	file := Download("a.csv", []byte("a,b"))
	s := fileSite(&fakeRoute{guard: Forbidden(), data: file})
	w := s.serve(request(http.MethodGet, "/file", "", nil))
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Empty(t, w.Header().Values("Content-Disposition"))
	assert.NotContains(t, s.log.all(), "file.data")

	for path, set := range map[string]func(*site){
		"/file": func(s *site) { s.routes["/file"].guard = file },
		"/":     func(s *site) { s.routes["/"].childErr = file },
	} {
		l := captureLogs(t)
		s := fileSite(&fakeRoute{})
		set(s)
		w := s.serve(request(http.MethodGet, path, "", nil))
		assert.Equal(t, http.StatusInternalServerError, w.Code, path)
		assert.Empty(t, w.Header().Values("Content-Disposition"), path)
		assert.NotContains(t, w.Body.String(), "a,b", path)
		assert.Contains(t, l.line(t, "request failed"), "E-WEB-010", path)
	}
}

func TestDownloadNotModified(t *testing.T) {
	s := fileSite(&fakeRoute{data: Download("a.csv", []byte("a,b")), headers: http.Header{"Etag": {"v1"}}})
	r := request(http.MethodGet, "/file", "", nil)
	etag := s.serve(r).Header().Get("ETag")
	require.NotEmpty(t, etag)

	r.Header.Set("If-None-Match", etag)
	w := s.serve(r)
	assert.Equal(t, http.StatusNotModified, w.Code)
	assert.Equal(t, "attachment; filename=a.csv", w.Header().Get("Content-Disposition"))
	assert.Equal(t, etag, w.Header().Get("ETag"))
	assert.Empty(t, w.Body.String())

	r = request(http.MethodGet, "/admin", "alice", nil)
	r.Header.Set("If-None-Match", etag)
	w = s.serve(r)
	assert.Equal(t, http.StatusOK, w.Code)
	assertUncached(t, w.Header(), "behind sign-in")
}

func TestDownloadGzip(t *testing.T) {
	gzipped := func(path, subject, ext, site string) (contentType string, ok bool) {
		r := request(http.MethodGet, path, subject, nil)
		r.Header.Set("Accept-Encoding", "gzip")
		r.Header.Set("Sec-Fetch-Site", site)
		h := fileSite(&fakeRoute{data: Download("a"+ext, make([]byte, 2048))}).serve(r).Header()
		assert.Equal(t, "Accept-Encoding", h.Get("Vary"), ext)
		return h.Get("Content-Type"), h.Get("Content-Encoding") == "gzip"
	}
	for ext, want := range map[string]struct {
		contentType string
		gzipped     bool
	}{
		".csv":  {"text/csv; charset=utf-8", true},
		".txt":  {"text/plain; charset=utf-8", true},
		".ics":  {"text/calendar; charset=utf-8", true},
		".json": {"application/json", true},
		".pdf":  {"application/pdf", false},
		".zip":  {"application/zip", false},
		".xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", false},
		".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", false},
		".png":  {"image/png", false},
		".jpg":  {"image/jpeg", false},
		".jpeg": {"image/jpeg", false},
		".gif":  {"image/gif", false},
		".webp": {"image/webp", false},
		".html": {"application/octet-stream", false},
	} {
		contentType, ok := gzipped("/file", "", ext, "cross-site")
		assert.Equal(t, want.contentType, contentType, ext)
		assert.Equal(t, want.gzipped, ok, ext)
	}
	_, ok := gzipped("/admin", "alice", ".csv", "same-origin")
	assert.True(t, ok, "behind sign-in, from the app's own site")
	_, ok = gzipped("/admin", "alice", ".csv", "cross-site")
	assert.False(t, ok, "behind sign-in, from another site")
}

// Under aicoded dev the log holds the error's whole text.
func TestDownloadLogsNeitherNameNorData(t *testing.T) {
	l := captureLogs(t)
	s := fileSite(&fakeRoute{data: Download(marker+"/x", []byte("secret"))})
	r := request(http.MethodGet, "/file", "", nil)
	w := s.serve(r.WithContext(runner.With(r.Context(), inEnv("dev"))))
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, l.line(t, "request failed"), "E-WEB-008")
	for _, text := range []string{l.b.String(), Download(marker, []byte("secret")).Error()} {
		assert.NotContains(t, text, marker)
		assert.NotContains(t, text, "secret")
	}
}
