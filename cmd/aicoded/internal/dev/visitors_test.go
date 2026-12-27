package dev

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/devconfig"
	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/runnerproto"
	"aicoded.dev/framework/runnerproto/server"
	"aicoded.dev/framework/runnerproto/viewer"
)

const (
	shopHost  = "shop.localhost:8080"
	loginPath = "/_aicoded/visitor/login"
)

var shop = manifest.Manifest{App: "shop",
	Audience: manifest.Audience{Public: true},
	Visitors: &manifest.Visitors{Login: manifest.VisitorLogin{Aicoded: true}, Roles: []string{"beta", "premium"}},
	Access: map[string]manifest.Access{
		"/about":    {Public: true},
		"/prices":   {Public: true, Visitor: manifest.VisitorOptional},
		"/requests": {Visitor: manifest.VisitorRequired},
		"/premium":  {Visitor: manifest.VisitorRequired, VisitorRoles: []string{"premium"}},
		"/admin":    {Require: []string{"staff"}},
	}}

// appSaw is what the app of a testShop saw of a request, which it answers as JSON.
type appSaw struct {
	Claims       viewer.Claims
	Mark, Cookie string
}

// testShop is a gateway that serves the app of a permission list as shop.
type testShop struct {
	*Gateway
	store *store
	asked atomic.Int32 // the requests that reached the app
}

// newShop serves m with the personas alice, of the role staff, and anonymous. The app keeps every
// live connection with the same-origin mark open and answers 400 to one without it, asks to
// be cached and tries to set the gateway's cookies.
func newShop(t *testing.T, m manifest.Manifest) *testShop {
	signer, err := NewSigner()
	require.NoError(t, err)
	s := &testShop{Gateway: NewGateway(8080, []devconfig.Persona{{Name: "alice", Roles: []string{"staff"}}}, signer, ui),
		store: newStore("shop", io.Discard)}
	s.Add("shop", serveAt(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asked.Add(1)
		c, err := viewer.Verify([]ed25519.PublicKey{signer.Public()}, r.Header.Get(viewer.Header), "shop", time.Now())
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		if r.Header.Get("Upgrade") != "" {
			if r.Header.Get(runnerproto.SameOriginHeader) != runnerproto.SameOriginValue {
				http.Error(w, "no same-origin mark", http.StatusBadRequest)
				return
			}
			if conn, err := websocket.Accept(w, r, nil); err == nil {
				_, _, _ = conn.Read(r.Context())
			}
			return
		}
		h := w.Header()
		h.Set("Cache-Control", "public, max-age=60")
		h.Set("ETag", `"1"`)
		h.Add("Set-Cookie", visitorCookie+"=vis_role-premium; Path=/; Secure")
		h.Add("Set-Cookie", "__Host-aicoded-visitor=x; Path=/; Secure")
		_ = json.NewEncoder(w).Encode(appSaw{c, r.Header.Get(runnerproto.SameOriginHeader), r.Header.Get("Cookie")})
	})), m, s.store)
	return s
}

// visitorHeader returns the headers of a request of the visitor id, or of none when id is empty,
// in a browser whose persona is alice, with the headers kv.
func visitorHeader(id string, kv ...string) http.Header {
	h := http.Header{"Cookie": {personaCookie + "=alice"}}
	if id != "" {
		h.Set("Cookie", h.Get("Cookie")+"; "+visitorCookie+"="+id)
	}
	for i := 0; i < len(kv); i += 2 {
		h.Set(kv[i], kv[i+1])
	}
	return h
}

func (s *testShop) get(path, visitor string) *httptest.ResponseRecorder {
	return serve(s.Gateway, http.MethodGet, shopHost, path, visitorHeader(visitor), "")
}

// post sends form to path as visitor, from a page of the app's own.
func (s *testShop) post(path, visitor, form string) *httptest.ResponseRecorder {
	return serve(s.Gateway, http.MethodPost, shopHost, path, visitorHeader(visitor,
		"Content-Type", "application/x-www-form-urlencoded", "Sec-Fetch-Site", "same-origin"), form)
}

// saw returns what the app answered in w.
func saw(t *testing.T, w *httptest.ResponseRecorder) appSaw {
	t.Helper()
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var a appSaw
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &a))
	return a
}

// dialLive opens a live connection at path as visitor.
func (s *testShop) dialLive(t *testing.T, path, visitor string) (*websocket.Conn, int) {
	t.Helper()
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	c, resp, err := websocket.Dial(t.Context(), srv.URL+path+"/__ws",
		&websocket.DialOptions{Host: shopHost, HTTPHeader: visitorHeader(visitor, "Origin", "http://"+shopHost)})
	if err == nil {
		t.Cleanup(func() { _ = c.CloseNow() })
	}
	require.NotNil(t, resp, err)
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
	return c, resp.StatusCode
}

// ended returns a channel that is closed when c ends.
func ended(t *testing.T, c *websocket.Conn) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		_, _, _ = c.Read(t.Context())
		close(done)
	}()
	return done
}

func TestTestVisitors(t *testing.T) {
	assert.Equal(t, []TestVisitor{
		{ID: "vis_test", Name: "Test visitor", Email: "test@example.com", EmailVerified: true},
		{ID: "vis_no-email", Name: "Visitor without an email"},
		{ID: "vis_role-beta", Name: "Visitor with the role beta", Email: "role-beta@example.com", EmailVerified: true, Roles: []string{"beta"}},
		{ID: "vis_role-premium", Name: "Visitor with the role premium", Email: "role-premium@example.com", EmailVerified: true, Roles: []string{"premium"}},
	}, TestVisitors(shop))
	assert.Empty(t, TestVisitors(manifest.Manifest{App: "shop"}))
}

func TestDevVisitorLogin(t *testing.T) {
	s := newShop(t, shop)
	w := s.get("/requests?page=2", "")
	require.Equal(t, http.StatusSeeOther, w.Code)
	login := w.Header().Get("Location")
	assert.Equal(t, loginPath+"?return=%2Frequests%3Fpage%3D2", login)

	w = s.get(login, "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, pageCSP, w.Header().Get("Content-Security-Policy"))
	for _, v := range TestVisitors(shop) {
		assert.Contains(t, w.Body.String(), `value="`+v.ID+`"`)
	}

	assert.Equal(t, http.StatusBadRequest, s.post(login, "", "id=vis_mallory").Code)
	w = s.post(login, "", "id=vis_test")
	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/requests?page=2", w.Header().Get("Location"))
	assert.Equal(t, "aicoded_dev_visitor=vis_test; Path=/; HttpOnly; Secure; SameSite=Lax", w.Header().Get("Set-Cookie"))

	c := saw(t, s.get("/requests?page=2", "vis_test")).Claims
	assert.Equal(t, viewer.Claims{VisitorID: "vis_test", Name: "Test visitor", Email: "test@example.com", EmailVerified: true,
		Audience: "shop", IssuedAt: c.IssuedAt, Expires: c.Expires}, c)
	assert.Equal(t, "vis_no-email", saw(t, s.get("/requests", "vis_no-email")).Claims.VisitorID)

	w = s.post("/_aicoded/visitor/logout", "vis_test", "")
	require.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, "/", w.Header().Get("Location"))
	assert.Equal(t, "aicoded_dev_visitor=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax", w.Header().Get("Set-Cookie"))
	w = s.get("/requests", "")
	assert.Equal(t, http.StatusSeeOther, w.Code)
	assert.Equal(t, loginPath+"?return=%2Frequests", w.Header().Get("Location"))
}

func TestDevVisitorsPageSignedOut(t *testing.T) {
	s := newShop(t, shop)
	for _, id := range []string{"", "vis_mallory", "vis_role-gone"} {
		assert.Equal(t, http.StatusSeeOther, s.get("/requests", id).Code, id)
	}
	head := serve(s.Gateway, http.MethodHead, shopHost, "/requests", visitorHeader(""), "")
	assert.Equal(t, http.StatusSeeOther, head.Code)
	assert.Equal(t, http.StatusUnauthorized, s.post("/requests", "", "").Code)
	assert.Equal(t, http.StatusUnauthorized, s.get("/requests/__ws", "").Code)
	upgrade := serve(s.Gateway, http.MethodGet, shopHost, "/requests", visitorHeader("", "Upgrade", "websocket"), "")
	assert.Equal(t, http.StatusUnauthorized, upgrade.Code)
	assert.Zero(t, s.asked.Load())
}

func TestDevVisitorAndPersona(t *testing.T) {
	s := newShop(t, shop)
	who := func(path, visitor string) viewer.Claims {
		c := saw(t, s.get(path, visitor)).Claims
		c.Audience, c.IssuedAt, c.Expires = "", 0, 0
		return c
	}
	visitor := viewer.Claims{VisitorID: "vis_role-beta", Name: "Visitor with the role beta", Email: "role-beta@example.com",
		EmailVerified: true, Roles: []string{"beta"}}
	assert.Equal(t, viewer.Claims{Subject: "alice", Name: "alice", Roles: []string{"staff"}}, who("/admin", "vis_role-beta"))
	assert.Equal(t, visitor, who("/requests", "vis_role-beta"))
	assert.Equal(t, viewer.Claims{Anonymous: true}, who("/about", "vis_role-beta"))
	assert.Equal(t, visitor, who("/prices", "vis_role-beta"))
	assert.Equal(t, viewer.Claims{Anonymous: true}, who("/prices", ""), "signed in as alice only")
}

func TestDevVisitorReturn(t *testing.T) {
	s := newShop(t, shop)
	for p, want := range map[string]string{
		"//evil.example": "/", "https://evil.example": "/", `/\evil`: "/", "/_aicoded/visitor/logout": "/", "": "/",
		`/x/../\evil`: "/", "/x/..//evil.example": "/evil.example", "/./_aicoded/visitor/logout": "/", "/%5faicoded/x": "/",
		"/_aicoded/..%2f": "/", "/_aicoded/visitor/x%2f..%2f..%2f..": "/",
		"/\t/evil.example": "/", "/x\r\nSet-Cookie: a=1": "/", "evil.example": "/", `/requests?q=a\b//c`: `/requests?q=a\b//c`,
	} {
		w := s.post(loginPath+"?return="+url.QueryEscape(p), "", "id=vis_test")
		assert.Equal(t, http.StatusSeeOther, w.Code, "%q", p)
		assert.Equal(t, want, w.Header().Get("Location"), "%q", p)
	}
}

func TestDevVisitorPaths(t *testing.T) {
	s, without := newShop(t, shop), newPublicGateway(t)
	const logout = "/_aicoded/visitor/logout"
	for _, path := range []string{loginPath, logout} {
		for name, h := range map[string]http.Header{
			"another origin": {"Origin": {"http://other.localhost:8080"}},
			"cross-site":     {"Sec-Fetch-Site": {"cross-site"}},
			"no origin":      {},
		} {
			h.Set("Content-Type", "application/x-www-form-urlencoded")
			w := serve(s.Gateway, http.MethodPost, shopHost, path, h, "id=vis_test")
			assert.Equal(t, http.StatusForbidden, w.Code, "%s from %s", path, name)
			assert.Empty(t, w.Header().Values("Set-Cookie"), "%s from %s", path, name)
		}
	}
	assert.Equal(t, http.StatusMethodNotAllowed, s.get(logout, "vis_test").Code)
	assert.Equal(t, http.StatusMethodNotAllowed, serve(s.Gateway, http.MethodPut, shopHost, loginPath, nil, "").Code)
	for _, path := range []string{"/_aicoded/visitor/", "/_aicoded/visitor/callback", "/_aicoded/visitor/callback/google", loginPath + "/__ws"} {
		assert.Equal(t, http.StatusNotFound, s.get(path+"?code=1", "vis_test").Code, path)
	}
	assert.Zero(t, s.asked.Load())

	for _, path := range []string{loginPath, logout, "/_aicoded/visitor/callback/google"} {
		w := serve(without, http.MethodGet, "events.localhost:8080", path, nil, "")
		assert.Equal(t, http.StatusNotFound, w.Code, "%s without visitors", path)
	}
	link := `<a href="` + loginPath + `">`
	assert.Contains(t, s.get(personaPath, "").Body.String(), link)
	assert.NotContains(t, serve(without, http.MethodGet, "events.localhost:8080", personaPath, nil, "").Body.String(), link)
}

func TestDevVisitorCrossSite(t *testing.T) {
	s := newShop(t, shop)
	h := visitorHeader("vis_test", "Sec-Fetch-Site", "cross-site")
	for method, path := range map[string]string{http.MethodPost: "/requests", http.MethodGet: "/requests/__ws"} {
		w := serve(s.Gateway, method, shopHost, path, h, "")
		assert.Equal(t, http.StatusForbidden, w.Code, method)
		assert.Contains(t, w.Body.String(), "E-RUN-020", method)
	}
	assert.Zero(t, s.asked.Load())
	assert.Equal(t, runnerproto.SameOriginValue, saw(t, s.post("/requests", "vis_test", "")).Mark)
	assert.Empty(t, saw(t, s.get("/requests", "vis_test")).Mark)
	_, status := s.dialLive(t, "/requests", "vis_test")
	assert.Equal(t, http.StatusSwitchingProtocols, status, "the app takes only a marked live connection")
}

func TestDevVisitorRole(t *testing.T) {
	s := newShop(t, shop)
	w := s.get("/premium", "vis_test")
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Contains(t, w.Body.String(), "<b>E-RUN-031</b>")
	assert.Zero(t, s.asked.Load())

	require.NoError(t, s.store.visitors.SetRoles(t.Context(), "vis_test", []string{"premium"}))
	assert.Equal(t, []string{"premium"}, saw(t, s.get("/premium", "vis_test")).Claims.Roles)
	require.NoError(t, s.store.visitors.SetRoles(t.Context(), "vis_role-premium", nil))
	assert.Equal(t, http.StatusForbidden, s.get("/premium", "vis_role-premium").Code)
	require.ErrorIs(t, s.store.visitors.SetRoles(t.Context(), "vis_mallory", nil), server.ErrNoVisitor)
}

func TestDevVisitorRolesOutlastRebuild(t *testing.T) {
	s := newShop(t, shop)
	require.NoError(t, s.store.visitors.SetRoles(t.Context(), "vis_test", []string{"beta", "premium"}))
	path := stubApp(t, s.signer.Public(), "shop")
	s.Add("shop", path, shop, s.store)
	assert.Equal(t, http.StatusOK, s.get("/premium", "vis_test").Code)

	fewer := shop
	fewer.Visitors = &manifest.Visitors{Login: shop.Visitors.Login, Roles: []string{"beta"}}
	s.Add("shop", path, fewer, s.store)
	v, ok := s.store.visitors.find("vis_test")
	assert.True(t, ok)
	assert.Equal(t, []string{"beta"}, v.Roles, "premium is no longer declared")
	_, ok = s.store.visitors.find("vis_role-premium")
	assert.False(t, ok)
}

func TestDevRoleChangeClosesLive(t *testing.T) {
	s := newShop(t, shop)
	require.NoError(t, s.store.visitors.SetRoles(t.Context(), "vis_test", []string{"premium"}))
	c, _ := s.dialLive(t, "/premium", "vis_test")
	other, _ := s.dialLive(t, "/requests", "vis_role-beta")
	closed := ended(t, c)
	ended(t, other)
	require.NoError(t, s.store.visitors.SetRoles(t.Context(), "vis_test", nil))
	requireClosed(t, closed, "the live connection outlasted the role")
	_, status := s.dialLive(t, "/premium", "vis_test")
	assert.Equal(t, http.StatusForbidden, status)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	assert.NoError(t, other.Ping(ctx), "another visitor's live connection stays")
}

func TestDevSignOutClosesLive(t *testing.T) {
	s := newShop(t, shop)
	for path, form := range map[string]string{"/_aicoded/visitor/logout": "", loginPath: "id=vis_no-email"} {
		for _, page := range []string{"/requests", "/prices"} {
			c, _ := s.dialLive(t, page, "vis_test")
			closed := ended(t, c)
			require.Equal(t, http.StatusSeeOther, s.post(path, "vis_test", form).Code)
			requireClosed(t, closed, page+" stayed live after "+path)
		}
	}
}

func TestDevSignInWithoutVisitorKeepsLive(t *testing.T) {
	s := newShop(t, shop)
	c, _ := s.dialLive(t, "/prices", "")
	ended(t, c)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for path, form := range map[string]string{"/_aicoded/visitor/logout": "", loginPath: "id=vis_test"} {
		require.Equal(t, http.StatusSeeOther, s.post(path, "", form).Code)
		require.NoError(t, c.Ping(ctx), path)
	}
}

func TestDevVisitorsOnlyApp(t *testing.T) {
	m := shop
	m.Access = map[string]manifest.Access{"/requests": {Visitor: manifest.VisitorRequired}}
	s := newShop(t, m)
	for _, path := range []string{"/_aicoded/assets/pages/index.css", "/robots.txt", "/nope"} {
		for _, visitor := range []string{"vis_test", ""} {
			assert.True(t, saw(t, s.get(path, visitor)).Claims.Anonymous, "%s as %q", path, visitor)
		}
	}
}

func TestDevVisitorCookieDropped(t *testing.T) {
	s := newShop(t, shop)
	h := http.Header{"Cookie": {visitorCookie + "=vis_test; __Host-aicoded-visitor=x; __Host-theme=dark"}}
	for _, path := range []string{"/requests", "/prices", "/about"} {
		w := serve(s.Gateway, http.MethodGet, shopHost, path, h, "")
		assert.Equal(t, "__Host-theme=dark", saw(t, w).Cookie, path)
		assert.Empty(t, w.Header().Values("Set-Cookie"), path)
	}
}

func TestDevVisitorNoStore(t *testing.T) {
	s := newShop(t, shop)
	for path, want := range map[string]string{"/requests": "no-store", "/prices": "no-store", "/about": "public, max-age=60"} {
		w := s.get(path, "vis_test")
		assert.Equal(t, want, w.Header().Get("Cache-Control"), path)
		assert.Equal(t, strings.HasPrefix(want, "public"), w.Header().Get("ETag") != "", path)
	}
	assert.Equal(t, "no-store", s.get("/prices", "").Header().Get("Cache-Control"), "with no visitor too")
}
