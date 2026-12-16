package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/internal/identity"
)

// secret stands for an internal detail in an error or a panic.
const secret = "secret-dsn"

// fakeErrorPage writes the failure and the viewer it got as status|title|message|path|subject, and
// then pad.
type fakeErrorPage struct {
	data  func(ctx context.Context, r *Request) error // what Data does, if set
	write error                                       // returned by the template
	pad   string
}

func (p *fakeErrorPage) NewState() ErrorState { return &fakeErrorState{page: p} }

type fakeErrorState struct {
	page   *fakeErrorPage
	f      Failure
	viewer auth.Identity
}

func (s *fakeErrorState) Data(ctx context.Context, r *Request, f Failure) error {
	s.f, s.viewer = f, auth.Viewer(ctx)
	if s.page.data != nil {
		return s.page.data(ctx, r)
	}
	return nil
}

func (s *fakeErrorState) Write(w io.Writer) error {
	_, _ = fmt.Fprintf(w, "%d|%s|%s|%s|%s%s", s.f.Status, s.f.Title, s.f.Message, s.f.Path, s.viewer.Subject, s.page.pad)
	return s.page.write
}

// errorSite serves / (a public layout), /book (public, as the route book), /broken (public, with a
// template that fails) and /admin (role admin), with the error page p.
func errorSite(p *fakeErrorPage, book *fakeRoute) http.Handler {
	log := &callLog{}
	book.name, book.access, book.log = "book", Access{Public: true}, log
	return New(map[string]Route{
		"/":       &fakeRoute{name: "root", access: Access{Public: true}, log: log, layout: true, children: "/book"},
		"/book":   book,
		"/broken": &fakeRoute{name: "broken", access: Access{Public: true}, log: log},
		"/admin":  &fakeRoute{name: "admin", access: Access{Roles: []string{"admin"}}, log: log},
	}, Options{ErrorPage: p, Assets: fstest.MapFS{}})
}

func answer(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func get(target string) *http.Request { return request(http.MethodGet, target, "", nil) }

func TestErrorPage(t *testing.T) {
	large := request(http.MethodPost, "/admin", "alice", url.Values{}, "admin")
	large.ContentLength = maxBodyBytes + 1
	large.Header.Set("Origin", "http://site.test")
	crossSite := request(http.MethodPost, "/book", "", url.Values{})
	crossSite.Header.Set("Origin", "https://evil.example")

	for name, c := range map[string]struct {
		r    *http.Request
		book fakeRoute
		want string
	}{
		"no such page":      {get("/nowhere"), fakeRoute{}, "404|Not Found|This page does not exist.|/nowhere|"},
		"no viewer":         {get("/admin"), fakeRoute{}, "401|Unauthorized|Sign in through the company login.|/admin|"},
		"another role":      {request(http.MethodGet, "/admin", "bob", nil), fakeRoute{}, "403|Forbidden|You do not have access to this page.|/admin|bob"},
		"PUT":               {request(http.MethodPut, "/book", "", nil), fakeRoute{}, "405|Method Not Allowed|This page does not take this kind of request.|/book|"},
		"a large form":      {large, fakeRoute{}, "413|Request Entity Too Large|The form is too large.|/admin|alice"},
		"a cross-site form": {crossSite, fakeRoute{}, "403|Forbidden|You do not have access to this page.|/book|"},
		"web.Error":         {get("/book"), fakeRoute{data: Error(503, "Back at noon.")}, "503|Service Unavailable|Back at noon.|/book|"},
		"another error": {get("/book"), fakeRoute{data: errors.New(secret), headers: http.Header{"Etag": {"v1"}}},
			"500|Internal Server Error|Something went wrong.|/book|"},
		"a panic":           {get("/book"), fakeRoute{panics: secret}, "500|Internal Server Error|Something went wrong.|/book|"},
		"a broken template": {get("/broken"), fakeRoute{}, "500|Internal Server Error|Something went wrong.|/broken|"},
	} {
		t.Run(name, func(t *testing.T) {
			l := captureLogs(t)
			w := answer(errorSite(&fakeErrorPage{}, &c.book), c.r)
			assert.Equal(t, c.want, w.Body.String())
			assert.Equal(t, c.want[:3], fmt.Sprint(w.Code))
			assertUncached(t, w.Header(), name)
			assert.Equal(t, csp, w.Header().Get("Content-Security-Policy"))
			assert.Equal(t, "text/html; charset=utf-8", w.Header().Get("Content-Type"))
			assert.Equal(t, "Accept-Encoding", w.Header().Get("Vary"))
			if w.Code == http.StatusMethodNotAllowed {
				assert.Equal(t, "GET, HEAD, POST", w.Header().Get("Allow"))
			}
			if c.book.panics != nil {
				line := l.line(t, "panic serving request")
				assert.Contains(t, line, " value=string stack=")
				assert.NotContains(t, line, secret)
				assert.NotContains(t, l.text(), "request failed", "a panic is logged once")
			}
		})
	}

	w := answer(errorSite(&fakeErrorPage{}, &fakeRoute{data: Redirect("/")}), get("/book"))
	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/", w.Header().Get("Location"))
}

func TestErrorPageNotUsed(t *testing.T) {
	page := &fakeErrorPage{data: func(context.Context, *Request) error { t.Error("the error page ran"); return nil }}
	h := errorSite(page, &fakeRoute{})
	live := request(http.MethodGet, "/admin/__ws", "bob", nil)
	live.Header.Set("Upgrade", "websocket")
	live.Header.Set("Origin", "http://site.test")
	for name, c := range map[string]struct {
		r      *http.Request
		status int
	}{
		"a missing asset":          {get("/_aicoded/assets/x.js"), http.StatusNotFound},
		"a POST of an asset":       {request(http.MethodPost, "/_aicoded/assets/x.js", "", nil), http.StatusMethodNotAllowed},
		"live at no page":          {get("/nowhere/__ws"), http.StatusNotFound},
		"live without a viewer":    {get("/admin/__ws"), http.StatusUnauthorized},
		"a live connection":        {live, http.StatusForbidden},
		"no live connection":       {get("/book/__ws"), http.StatusBadRequest},
		"a request with no runner": {httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/book", nil), http.StatusInternalServerError},
	} {
		w := answer(h, c.r)
		assert.Equal(t, c.status, w.Code, name)
		assert.Contains(t, w.Body.String(), "<!doctype html>", name)
	}

	srv := servePages(t, New(map[string]Route{"/admin/tool": &callRoute{
		fakeRoute: fakeRoute{name: "tool", access: Access{Roles: []string{"admin"}}, log: &callLog{}},
		handle:    func(context.Context, *Request, string, json.RawMessage) (any, error) { return nil, NotFound() },
	}}, Options{ErrorPage: page}))
	c := openTool(t, srv)
	call(t, c, 1, "rk000002", "x", `null`)
	assert.Equal(t, map[string]any{"t": "fail", "id": float64(1), "status": float64(404), "msg": "This page does not exist."}, readFrame(t, c))
}

func TestErrorPageFails(t *testing.T) {
	ends := func(err error) func(context.Context, *Request) error {
		return func(context.Context, *Request) error { return err }
	}
	answered := make(chan struct{})
	for name, c := range map[string]struct {
		page  fakeErrorPage
		takes time.Duration
	}{
		"an error":          {page: fakeErrorPage{data: ends(errors.New(secret))}},
		"a redirect":        {page: fakeErrorPage{data: ends(Redirect("/"))}},
		"a download":        {page: fakeErrorPage{data: ends(Download("a.csv", []byte(secret)))}},
		"a panic":           {page: fakeErrorPage{data: func(context.Context, *Request) error { panic(secret) }}},
		"an abort":          {page: fakeErrorPage{data: func(context.Context, *Request) error { panic(http.ErrAbortHandler) }}},
		"a broken template": {page: fakeErrorPage{write: errors.New(secret)}},
		"no end": {takes: 2 * time.Second, page: fakeErrorPage{data: func(context.Context, *Request) error {
			<-answered
			return errors.New(secret)
		}}},
	} {
		t.Run(name, func(t *testing.T) {
			l := captureLogs(t)
			synctest.Test(t, func(t *testing.T) {
				answered = make(chan struct{})
				start := time.Now()
				w := answer(errorSite(&c.page, &fakeRoute{}), get("/nowhere"))
				assert.Equal(t, c.takes, time.Since(start))
				close(answered)
				assert.Equal(t, http.StatusNotFound, w.Code)
				assert.Equal(t, `<!doctype html><html lang="en"><meta charset="utf-8"><title>404 Not Found</title>`+
					`<h1>Not Found</h1><p>This page does not exist.</p></html>`, w.Body.String())
				assertUncached(t, w.Header(), name)
				assert.Empty(t, w.Header().Values("Location"))
				assert.Empty(t, w.Header().Values("Content-Disposition"))
			})
			assert.Equal(t, 1, strings.Count(l.text(), "\n"), "one line is logged")
			assert.Contains(t, l.line(t, "error page failed"), "E-WEB-011")
			assert.NotContains(t, l.text(), secret)
		})
	}
}

func TestErrorPageVisitorGone(t *testing.T) {
	for name, c := range map[string]struct {
		after func(ctx context.Context) error
		lines int
	}{
		"the context's error": {context.Context.Err, 0},
		"its own error":       {func(context.Context) error { return errors.New(secret) }, 1},
		"a panic":             {func(context.Context) error { panic(secret) }, 1},
	} {
		t.Run(name, func(t *testing.T) {
			l := captureLogs(t)
			synctest.Test(t, func(t *testing.T) {
				r := get("/nowhere")
				gone, leave := context.WithCancel(r.Context())
				w := answer(errorSite(&fakeErrorPage{data: func(ctx context.Context, _ *Request) error {
					leave()
					<-ctx.Done()
					return c.after(ctx)
				}}, &fakeRoute{}), r.WithContext(gone))
				assert.Equal(t, http.StatusNotFound, w.Code)
			})
			assert.Equal(t, c.lines, strings.Count(l.text(), `msg="error page failed"`))
			assert.NotContains(t, l.text(), secret)
		})
	}
}

func TestFailurePath(t *testing.T) {
	h := errorSite(&fakeErrorPage{}, &fakeRoute{})
	for target, want := range map[string]string{"//evil.example/x": "/evil.example/x", "/a/../b": "/b"} {
		assert.Equal(t, "404|Not Found|This page does not exist.|"+want+"|", answer(h, get(target)).Body.String())
	}
}

func TestErrorPageViewer(t *testing.T) {
	var token, csrf string
	h := errorSite(&fakeErrorPage{data: func(ctx context.Context, r *Request) error {
		token, csrf = identity.Token(ctx), r.CSRFToken()
		return nil
	}}, &fakeRoute{data: NotFound()})
	for target, want := range map[string]string{"/admin": "alice", "/nowhere": "", "/book": ""} {
		w := answer(h, withToken(request(http.MethodGet, target, "alice", nil)))
		_, subject, _ := strings.Cut(w.Body.String(), target+"|")
		assert.Equal(t, want, subject, target)
		assert.Equal(t, want != "", token != "", "the viewer's token on %s", target)
		assert.Equal(t, want != "", csrf != "", "the form token on %s", target)
	}
}

// The error page gets the request without what was posted, whether or not the form was read.
func TestErrorPageRequest(t *testing.T) {
	h := errorSite(&fakeErrorPage{data: func(_ context.Context, r *Request) error {
		assert.Equal(t, http.NoBody, r.Body)
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "1", r.FormValue("q"))
		assert.Empty(t, r.FormValue(FormField))
		return nil
	}}, &fakeRoute{})
	for _, roles := range [][]string{nil, {"admin"}} {
		w := answer(h, post("/admin?q=1", "alice", "no.form", roles...))
		assert.Contains(t, w.Body.String(), "|/admin|alice")
	}
}

func TestErrorPageGzip(t *testing.T) {
	h := errorSite(&fakeErrorPage{pad: strings.Repeat("x", 2048)}, &fakeRoute{})
	r := get("/nowhere")
	r.Header.Set("Accept-Encoding", "gzip")
	w := answer(h, r)
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.Equal(t, "gzip", w.Header().Get("Content-Encoding"))

	r.Header.Set("Cookie", "__Host-a=1")
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	assert.Empty(t, answer(h, r).Header().Values("Content-Encoding"))
}

func TestAbortGoesOn(t *testing.T) {
	l := captureLogs(t)
	h := errorSite(&fakeErrorPage{}, &fakeRoute{panics: http.ErrAbortHandler})
	require.PanicsWithValue(t, http.ErrAbortHandler, func() { answer(h, get("/book")) })
	assert.Empty(t, l.text())
}

func TestPanicWithoutErrorPage(t *testing.T) {
	h := fileSite(&fakeRoute{panics: "boom"}).h
	require.PanicsWithValue(t, "boom", func() { answer(h, get("/file")) })
}
