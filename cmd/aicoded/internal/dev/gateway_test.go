package dev

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/devconfig"
	"aicoded.dev/framework/cmd/aicoded/internal/problem"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/tracectx"
	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/runnerproto"
	"aicoded.dev/framework/runnerproto/socket"
	"aicoded.dev/framework/runnerproto/viewer"
)

// stubApp serves stubHandler on a socket and returns its path.
func stubApp(t *testing.T, pub ed25519.PublicKey, app string) string {
	path := filepath.Join(t.TempDir(), runnerproto.AppSocket)
	l, err := socket.Listen(t.Context(), path)
	require.NoError(t, err)
	srv := socket.NewServer(stubHandler(pub, app))
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })
	return path
}

// stubHandler answers with the verified subject, the Host it saw and whether a trace arrived.
func stubHandler(pub ed25519.PublicKey, app string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := viewer.Verify([]ed25519.PublicKey{pub}, r.Header.Get(viewer.Header), app, time.Now())
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		_, traced := tracectx.Parse(r.Header.Get("traceparent"))
		fmt.Fprintf(w, "%s %s %t", c.Subject, r.Host, traced)
	})
}

// ui stands in for the dev UI: it answers "ui" and the path.
var ui = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "ui "+r.URL.Path) })

func newTestGateway(t *testing.T, port int) *Gateway {
	signer, err := NewSigner()
	require.NoError(t, err)
	g := NewGateway(port, []devconfig.Persona{{Name: "viewer"}, {Name: "alice", Roles: []string{"hotel-ops"}}}, signer, ui)
	g.Add("rooms", stubApp(t, signer.Public(), "rooms"), manifest.Manifest{}, newStore("rooms", io.Discard))
	return g
}

func serve(g *Gateway, method, host, path string, header http.Header, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequestWithContext(context.Background(), method, "http://"+host+path, strings.NewReader(body))
	for k, v := range header {
		r.Header[k] = v
	}
	w := httptest.NewRecorder()
	g.ServeHTTP(w, r)
	return w
}

func TestGatewayReplacesViewerToken(t *testing.T) {
	g := newTestGateway(t, 8080)
	w := serve(g, http.MethodGet, "rooms.localhost:8080", "/", http.Header{viewer.Header: {"forged"}}, "")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "viewer rooms.localhost:8080 true", w.Body.String())
}

func TestGatewayRefusesForeignHosts(t *testing.T) {
	g := newTestGateway(t, 8080)
	for _, host := range []string{"evil.example:8080", "rooms.localhost:9999", "rooms.localhost", "a.rooms.localhost:8080", "127.0.0.1:8080"} {
		assert.Equal(t, http.StatusMisdirectedRequest, serve(g, http.MethodGet, host, "/", nil, "").Code, "host %s", host)
	}
	assert.Equal(t, http.StatusNotFound, serve(g, http.MethodGet, "billing.localhost:8080", "/", nil, "").Code)
}

func TestGatewayServesTheUIOnTheBareHost(t *testing.T) {
	g := newTestGateway(t, 8080)
	for _, path := range []string{"/", "/apps", personaPath, "/_aicoded/login"} {
		assert.Equal(t, "ui "+path, serve(g, http.MethodGet, "localhost:8080", path, nil, "").Body.String())
	}
	assert.Equal(t, "ui /", serve(g, http.MethodGet, "LOCALHOST:8080", "/", nil, "").Body.String())
	for _, host := range []string{"127.0.0.1:8080", "[::1]:8080", "evil.example:8080", "localhost:9999", "localhost"} {
		w := serve(g, http.MethodGet, host, "/", nil, "")
		assert.Equal(t, http.StatusMisdirectedRequest, w.Code, host)
		assert.NotContains(t, w.Body.String(), "ui", host)
	}
}

func TestGatewayOnPort80AcceptsHostWithoutPort(t *testing.T) {
	g := newTestGateway(t, 80)
	assert.Equal(t, "viewer rooms.localhost true", serve(g, http.MethodGet, "rooms.localhost", "/", nil, "").Body.String())
	assert.Equal(t, http.StatusMisdirectedRequest, serve(g, http.MethodGet, "evil.example", "/", nil, "").Code)
}

func TestPersonaSwitch(t *testing.T) {
	g := newTestGateway(t, 8080)
	form := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}
	assert.Equal(t, http.StatusForbidden, serve(g, http.MethodPost, "rooms.localhost:8080", personaPath, form, "name=alice").Code)
	for _, origin := range []string{"http://billing.localhost:8080", "null", "https://rooms.localhost:8080"} {
		form.Set("Origin", origin)
		assert.Equal(t, http.StatusForbidden, serve(g, http.MethodPost, "rooms.localhost:8080", personaPath, form, "name=alice").Code, "origin %s", origin)
	}

	form.Set("Origin", "http://rooms.localhost:8080")
	assert.Equal(t, http.StatusBadRequest, serve(g, http.MethodPost, "rooms.localhost:8080", personaPath, form, "name=mallory").Code)
	w := serve(g, http.MethodPost, "rooms.localhost:8080", personaPath, form, "name=alice")
	require.Equal(t, http.StatusSeeOther, w.Code)
	c, err := http.ParseSetCookie(w.Header().Get("Set-Cookie"))
	require.NoError(t, err)
	assert.True(t, c.Secure)
	assert.True(t, c.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, c.SameSite)

	w = serve(g, http.MethodGet, "rooms.localhost:8080", "/", http.Header{"Cookie": {c.Name + "=" + c.Value}}, "")
	assert.Equal(t, "alice rooms.localhost:8080 true", w.Body.String())

	page := serve(g, http.MethodGet, "rooms.localhost:8080", personaPath, nil, "")
	assert.Equal(t, http.StatusOK, page.Code)
	assert.Contains(t, page.Body.String(), `value="alice"`)
	assert.Contains(t, page.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")
}

func TestGatewayErrorPage(t *testing.T) {
	g := newTestGateway(t, 8080)
	g.Fail("rooms", []problem.Problem{{App: "rooms", Code: "E-CHK-002", Pos: "main.go:3", Message: "<script>alert(1)</script>",
		Fix: "fix <b>it</b>", Docs: errs.DocsBase + "E-CHK-002"}})
	w := serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, pageCSP, w.Header().Get("Content-Security-Policy"))
	body := w.Body.String()
	assert.Contains(t, body, "<title>rooms is not running</title>")
	assert.Contains(t, body, "<b>E-CHK-002</b> at <code>main.go:3</code>")
	assert.Contains(t, body, "&lt;script&gt;alert(1)&lt;/script&gt;")
	assert.Contains(t, body, "Fix: fix &lt;b&gt;it&lt;/b&gt;")
	assert.Contains(t, body, `<a href="https://aicoded.dev/docs/errors/E-CHK-002">`)
	assert.NotContains(t, body, "<script>")
	assert.Equal(t, http.StatusOK, serve(g, http.MethodGet, "rooms.localhost:8080", personaPath, nil, "").Code, "the persona page still works")

	g.Fail("rooms", []problem.Problem{{Message: "m", Docs: "javascript:alert(1)"}})
	body = serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "").Body.String()
	assert.Contains(t, body, `href="#ZgotmplZ"`, "a docs link that is not a web address is no link")
	assert.NotContains(t, body, `href="javascript:`)
}

func TestGatewayStartingAndRemove(t *testing.T) {
	g := newTestGateway(t, 8080)
	g.Starting("rooms")
	w := serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "1", w.Header().Get("Refresh"))
	assert.Contains(t, w.Body.String(), "<title>rooms is starting</title>")

	g.Remove("rooms")
	assert.Equal(t, http.StatusNotFound, serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "").Code)
}

func TestGatewayNoPersonas(t *testing.T) {
	signer, err := NewSigner()
	require.NoError(t, err)
	g := NewGateway(8080, nil, signer, nil)
	g.Add("rooms", stubApp(t, signer.Public(), "rooms"), manifest.Manifest{}, newStore("rooms", io.Discard))
	assert.Equal(t, "no-roles rooms.localhost:8080 true", serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "").Body.String())
	assert.Contains(t, serve(g, http.MethodGet, "rooms.localhost:8080", personaPath, nil, "").Body.String(), `value="no-roles"`)
}

func TestGatewayAddClosesOld(t *testing.T) {
	signer, err := NewSigner()
	require.NoError(t, err)
	g := NewGateway(8080, nil, signer, nil)
	path, closed := closedConns(t, stubHandler(signer.Public(), "rooms"))
	g.Add("rooms", path, manifest.Manifest{}, newStore("rooms", io.Discard))
	require.Equal(t, http.StatusOK, serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "").Code)
	g.Add("rooms", stubApp(t, signer.Public(), "rooms"), manifest.Manifest{}, newStore("rooms", io.Discard))
	requireClosed(t, closed, "the replaced proxy kept its idle connection")
	assert.Equal(t, http.StatusOK, serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "").Code)
}

func TestGatewayStopped(t *testing.T) {
	g := newTestGateway(t, 8080)
	g.Stopped("rooms")
	w := serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, pageCSP, w.Header().Get("Content-Security-Policy"))
	assert.Contains(t, w.Body.String(),
		`rooms is stopped. Start it on the dev UI at <a href="http://localhost:8080/apps/rooms">http://localhost:8080/apps/rooms</a>.`)
	assert.Equal(t, http.StatusOK, serve(g, http.MethodGet, "rooms.localhost:8080", personaPath, nil, "").Code, "the persona page still works")
}

// TestGatewayAppDidNotAnswer swaps the standard logger, so no test of the package may run in
// parallel with it.
func TestGatewayAppDidNotAnswer(t *testing.T) {
	var std bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&std)
	t.Cleanup(func() { log.SetOutput(orig) })
	signer, err := NewSigner()
	require.NoError(t, err)
	g := NewGateway(8080, nil, signer, nil)
	var out bytes.Buffer
	st := newStore("rooms", &out)
	g.Add("rooms", filepath.Join(t.TempDir(), runnerproto.AppSocket), manifest.Manifest{}, st)

	w := serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "")
	assert.Equal(t, http.StatusBadGateway, w.Code)
	assert.Equal(t, pageCSP, w.Header().Get("Content-Security-Policy"))
	assert.Contains(t, w.Body.String(), "<title>rooms did not answer</title>")
	entries := st.logs.All()
	require.Len(t, entries, 1)
	assert.Equal(t, sourceRunner, entries[0].Source)
	assert.Equal(t, "ERROR", entries[0].Level)
	assert.Contains(t, entries[0].Message, "gateway: the app did not answer: dial unix ")
	assert.Contains(t, out.String(), "rooms | gateway: the app did not answer: dial unix ", "it is printed")
	assert.Empty(t, std.String(), "nothing goes to the standard logger")
}

func TestGatewayAnswerCutOff(t *testing.T) {
	signer, err := NewSigner()
	require.NoError(t, err)
	g := NewGateway(8080, nil, signer, nil)
	var out bytes.Buffer
	st := newStore("rooms", &out)
	g.Add("rooms", serveAt(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "short")
	})), manifest.Manifest{}, st)

	serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "")
	entries := st.logs.All()
	require.NotEmpty(t, entries)
	assert.Contains(t, entries[0].Message, "gateway: httputil: ReverseProxy read error during body copy: unexpected EOF")
	for _, e := range entries {
		assert.Equal(t, "WARN", e.Level, e.Message)
	}
	assert.Empty(t, out.String(), "nothing is printed")
}

func TestGatewayPersonas(t *testing.T) {
	assert.Equal(t, []devconfig.Persona{{Name: "viewer"}, {Name: "alice", Roles: []string{"hotel-ops"}}, {Name: "anonymous"}},
		newTestGateway(t, 8080).Personas())
	assert.Equal(t, []devconfig.Persona{{Name: "no-roles"}, {Name: "anonymous"}}, NewGateway(8080, nil, nil, nil).Personas())
}

func TestGatewayManual(t *testing.T) {
	g := newTestGateway(t, 8080)
	g.AddManual("rooms", filepath.Join(t.TempDir(), runnerproto.AppSocket), "cd '/src/<rooms>' && go run .", manifest.Manifest{}, newStore("rooms", io.Discard))
	w := serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, pageCSP, w.Header().Get("Content-Security-Policy"))
	assert.Contains(t, w.Body.String(), "rooms runs by hand and is not running now. Start it with:")
	assert.Contains(t, w.Body.String(), "<pre>cd &#39;/src/&lt;rooms&gt;&#39; &amp;&amp; go run .</pre>")

	g.AddManual("rooms", stubApp(t, g.signer.Public(), "rooms"), "go run .", manifest.Manifest{}, newStore("rooms", io.Discard))
	assert.Equal(t, "viewer rooms.localhost:8080 true", serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "").Body.String())
}

// newPublicGateway serves events, with the public page /signup and the page /admin, through an
// app that answers 401 "no token" without a viewer token, 401 with a token that does not verify,
// and otherwise with the token's subject, whether it is anonymous, the same-origin marks, the
// Cookie header and the names of the other headers that start with Aicoded.
func newPublicGateway(t *testing.T) *Gateway {
	signer, err := NewSigner()
	require.NoError(t, err)
	g := NewGateway(8080, []devconfig.Persona{{Name: "alice", Roles: []string{"organisers"}}}, signer, ui)
	g.Add("events", serveAt(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokens := r.Header.Values(viewer.Header)
		if len(tokens) == 0 {
			http.Error(w, "no token", http.StatusUnauthorized)
			return
		}
		c, err := viewer.Verify([]ed25519.PublicKey{signer.Public()}, strings.Join(tokens, ","), "events", time.Now())
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		var other []string
		for k := range r.Header {
			if strings.HasPrefix(strings.ToLower(k), "aicoded") && k != viewer.Header && k != runnerproto.SameOriginHeader {
				other = append(other, k)
			}
		}
		fmt.Fprintf(w, "subject=%s anonymous=%t mark=%s cookie=%s other=%s", c.Subject, c.Anonymous,
			strings.Join(r.Header.Values(runnerproto.SameOriginHeader), ","), r.Header.Get("Cookie"), strings.Join(other, ","))
	})), manifest.Manifest{
		Audience: manifest.Audience{Public: true},
		Access:   map[string]manifest.Access{"/signup": {Public: true}, "/admin": {Require: []string{"organisers"}}},
	}, newStore("events", io.Discard))
	return g
}

// as returns the headers of a request as persona, with another cookie and the headers kv, whose
// names it keeps as given.
func as(persona string, kv ...string) http.Header {
	h := http.Header{"Cookie": {personaCookie + "=" + persona + "; __Host-theme=dark"}}
	for i := 0; i < len(kv); i += 2 {
		h[kv[i]] = append(h[kv[i]], kv[i+1])
	}
	return h
}

// seen is what the app of newPublicGateway answers for a request it took.
func seen(subject string, anonymous bool, mark string) string {
	return fmt.Sprintf("subject=%s anonymous=%t mark=%s cookie=__Host-theme=dark other=", subject, anonymous, mark)
}

func TestDevPublicAnonymous(t *testing.T) {
	g := newPublicGateway(t)
	forged := []string{viewer.Header, "forged", "AICODED-VIEWER", "forged", runnerproto.SameOriginHeader, runnerproto.SameOriginValue,
		"aicoded_same_origin", "1", "Aicoded-Other", "x"}
	for _, path := range []string{"/signup", "/signup/", "/signup?x=1", "/_aicoded/assets/pages/index.css"} {
		w := serve(g, http.MethodGet, "events.localhost:8080", path, as("alice", forged...), "")
		assert.Equal(t, seen("", true, ""), w.Body.String(), path)
	}
	w := serve(g, http.MethodGet, "events.localhost:8080", "/admin", as("alice", forged...), "")
	assert.Equal(t, seen("alice", false, ""), w.Body.String(), "no client header that starts with Aicoded reaches the app")
	w = serve(g, http.MethodPost, "events.localhost:8080", "/admin", as("alice", "Sec-Fetch-Site", "cross-site"), "")
	assert.Equal(t, seen("alice", false, ""), w.Body.String(), "pages that are not public are the app's to check")
}

func TestDevUnknownPathAnonymous(t *testing.T) {
	g := newPublicGateway(t)
	for _, path := range []string{"/nowhere", "/signup/more", "/admin/x"} {
		assert.Equal(t, seen("", true, ""), serve(g, http.MethodGet, "events.localhost:8080", path, as("alice"), "").Body.String(), path)
	}
	assert.Equal(t, seen("alice", false, ""), serve(g, http.MethodGet, "events.localhost:8080", "/", as("alice"), "").Body.String(), "above /admin")
	w := serve(g, http.MethodPost, "events.localhost:8080", "/nowhere", as("alice", "Sec-Fetch-Site", "cross-site"), "")
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestDevUnknownPathWithoutPublicPages(t *testing.T) {
	g := newTestGateway(t, 8080)
	g.Add("rooms", stubApp(t, g.signer.Public(), "rooms"),
		manifest.Manifest{Access: map[string]manifest.Access{"/rooms": {Require: []string{"*"}}}}, newStore("rooms", io.Discard))
	w := serve(g, http.MethodGet, "rooms.localhost:8080", "/nowhere", as("alice"), "")
	assert.Equal(t, "alice rooms.localhost:8080 true", w.Body.String())
}

// Both apps have a page behind sign-in, /{page}, that the paths would match.
func TestDevRootFiles(t *testing.T) {
	g := newTestGateway(t, 8080)
	staff := manifest.Access{Require: []string{"*"}}
	g.Add("site", stubApp(t, g.signer.Public(), "site"), manifest.Manifest{Audience: manifest.Audience{Public: true},
		Access: map[string]manifest.Access{"/": {Public: true}, "/{page}": staff}}, newStore("site", io.Discard))
	g.Add("rooms", stubApp(t, g.signer.Public(), "rooms"),
		manifest.Manifest{Access: map[string]manifest.Access{"/{page}": staff}}, newStore("rooms", io.Discard))
	for _, path := range []string{"/robots.txt", "/favicon.ico"} {
		for _, persona := range []string{"alice", anonymousPersona} {
			w := serve(g, http.MethodGet, "site.localhost:8080", path, as(persona), "")
			assert.Equal(t, " site.localhost:8080 true", w.Body.String(), "%s as %s", path, persona)
		}
		w := serve(g, http.MethodGet, "rooms.localhost:8080", path, as("alice"), "")
		assert.Equal(t, "alice rooms.localhost:8080 true", w.Body.String(), path)
	}
}

// The app sees the client's Accept-Encoding, or none, so the encoding of its answer is its choice.
func TestGatewayKeepsAcceptEncoding(t *testing.T) {
	g := newTestGateway(t, 8080)
	g.Add("rooms", serveAt(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%q", r.Header.Values("Accept-Encoding"))
	})), manifest.Manifest{}, newStore("rooms", io.Discard))
	for want, h := range map[string]http.Header{`[]`: nil, `["br"]`: {"Accept-Encoding": {"br"}}} {
		assert.Equal(t, want, serve(g, http.MethodGet, "rooms.localhost:8080", "/", h, "").Body.String())
	}
}

func TestDevPersonaCookieDropped(t *testing.T) {
	g := newPublicGateway(t)
	for _, path := range []string{"/signup", "/admin"} {
		h := http.Header{"Cookie": {"__Host-theme=dark; " + personaCookie + "=alice", "AICODED_DEV_PERSONA=x"}}
		w := serve(g, http.MethodGet, "events.localhost:8080", path, h, "")
		assert.Contains(t, w.Body.String(), "cookie=__Host-theme=dark other=", path)
	}
	h := http.Header{"Cookie": {personaCookie + "=alice"}}
	w := serve(g, http.MethodGet, "events.localhost:8080", "/admin", h, "")
	assert.Equal(t, "subject=alice anonymous=false mark= cookie= other=", w.Body.String(), "no Cookie header is left")
}

func TestDevCookieNames(t *testing.T) {
	g := newPublicGateway(t)
	h := http.Header{"Cookie": {"a=1; __Host-x=2;__host-y=3; __Host-aicoded-z=4; =__Host-w=5; __Host-v",
		personaCookie + "=alice;\t__HOST-x=6; __Host-AICODED-u=7; x__Host-y=8"}}
	w := serve(g, http.MethodGet, "events.localhost:8080", "/admin", h, "")
	assert.Equal(t, "subject=alice anonymous=false mark= cookie=__Host-x=2 other=", w.Body.String())

	app := func(w http.ResponseWriter, _ *http.Request) {
		for _, c := range []string{"a=1; Secure", "__HOST-a=1; Secure", "__Host-a=1; Path=/; Secure", "=__Host-b=1; Secure",
			"__Host-aicoded_session=x; Path=/; Secure", "__Host-AICODED_x=y; Path=/; Secure", "__HOST-AICODED_x=y"} {
			w.Header().Add("Set-Cookie", c)
		}
	}
	add := map[string]func(*Gateway, string, *store){
		"Add": func(g *Gateway, path string, st *store) { g.Add("rooms", path, manifest.Manifest{}, st) },
		"AddManual": func(g *Gateway, path string, st *store) {
			g.AddManual("rooms", path, "go run .", manifest.Manifest{}, st)
		},
	}
	for name, add := range add {
		st := newStore("rooms", io.Discard)
		add(g, serveAt(t, http.HandlerFunc(app)), st)
		w := serve(g, http.MethodGet, "rooms.localhost:8080", "/", nil, "")
		assert.Equal(t, []string{"__Host-a=1; Path=/; Secure"}, w.Header().Values("Set-Cookie"), name)
		var logged []string
		for _, e := range st.logs.All() {
			assert.Equal(t, "WARN", e.Level, name)
			logged = append(logged, e.Message)
		}
		require.Len(t, logged, 6, name)
		assert.Contains(t, logged[0], `E-RUN-023: the app set the cookie "a", which aicoded dev dropped`, name)
		assert.Contains(t, logged[1], `"__HOST-a"`, name)
		assert.Contains(t, logged[2], `the cookie ""`, name)
		assert.Contains(t, logged[0], "fix: name the cookie `__Host-…`, with `Path=/` and `Secure`, and no `Domain`", name)
		assert.Contains(t, logged[3], `E-RUN-023: the app set the cookie "__Host-aicoded_session", which aicoded dev dropped: `+
			"its name starts with __Host-aicoded", name)
		assert.Contains(t, logged[3], "fix: name the cookie `__Host-…`, but not `__Host-aicoded…`", name)
		assert.Contains(t, logged[4], `"__Host-AICODED_x", which aicoded dev dropped: its name starts with __Host-aicoded`, name)
		assert.Contains(t, logged[5], `"__HOST-AICODED_x", which aicoded dev dropped: its name does not start with __Host-`, name)
	}
}

func TestDevInterimAnswerCookies(t *testing.T) {
	g := newTestGateway(t, 8080)
	g.Add("hints", serveAt(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		h := w.Header()
		h.Set("Link", "</app.css>; rel=preload")
		h.Set("Set-Cookie", "__Host-x=1; Path=/; Secure")
		h.Set("Strict-Transport-Security", "max-age=60")
		h.Set("Clear-Site-Data", `"cookies"`)
		w.WriteHeader(http.StatusEarlyHints)
		clear(h)
		_, _ = io.WriteString(w, "ok")
	})), manifest.Manifest{}, newStore("hints", io.Discard))
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)

	var interim []textproto.MIMEHeader
	trace := &httptrace.ClientTrace{Got1xxResponse: func(code int, h textproto.MIMEHeader) error {
		assert.Equal(t, http.StatusEarlyHints, code)
		interim = append(interim, h)
		return nil
	}}
	r, err := http.NewRequestWithContext(httptrace.WithClientTrace(t.Context(), trace), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	r.Host = "hints.localhost:8080"
	resp, err := srv.Client().Do(r)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	require.Len(t, interim, 1)
	assert.Equal(t, "</app.css>; rel=preload", interim[0].Get("Link"))
	assert.Empty(t, interim[0].Values("Set-Cookie"))
	assert.Empty(t, interim[0].Values("Strict-Transport-Security"))
	assert.Empty(t, interim[0].Values("Clear-Site-Data"))
}

func TestDevCrossSitePost(t *testing.T) {
	g := newPublicGateway(t)
	for name, h := range map[string]http.Header{
		"cross-site":                    as("alice", "Sec-Fetch-Site", "cross-site"),
		"same-site":                     as("alice", "Sec-Fetch-Site", "same-site"),
		"typed in":                      as("alice", "Sec-Fetch-Site", "none"),
		"cross-site with our origin":    as("alice", "Sec-Fetch-Site", "cross-site", "Origin", "http://events.localhost:8080"),
		"another origin":                as("alice", "Origin", "http://other.localhost:8080"),
		"another scheme":                as("alice", "Origin", "https://events.localhost:8080"),
		"origin null":                   as("alice", "Origin", "null"),
		"neither header":                as("alice"),
		"two Sec-Fetch-Site values":     as("alice", "Sec-Fetch-Site", "same-origin", "Sec-Fetch-Site", "cross-site"),
		"cross-site live connection":    as("alice", "Upgrade", "websocket", "Origin", "http://other.localhost:8080"),
		"live connection with no proof": as("alice", "Upgrade", "websocket"),
	} {
		method, path := http.MethodPost, "/signup"
		if h.Get("Upgrade") != "" {
			method, path = http.MethodGet, "/signup/__ws"
		}
		w := serve(g, method, "events.localhost:8080", path, h, "")
		assert.Equal(t, http.StatusForbidden, w.Code, name)
		assert.Contains(t, w.Body.String(), "<b>E-RUN-020</b>. Fix: send the form", name)
	}
	for name, h := range map[string]http.Header{
		"same-origin":                as("alice", "Sec-Fetch-Site", "same-origin"),
		"our origin":                 as("alice", "Origin", "http://events.localhost:8080"),
		"same-origin live":           as("alice", "Upgrade", "websocket", "Sec-Fetch-Site", "same-origin"),
		"live with our origin":       as("alice", "Upgrade", "websocket", "Origin", "http://events.localhost:8080"),
		"same-origin, forged mark 0": as("alice", "Sec-Fetch-Site", "same-origin", runnerproto.SameOriginHeader, "0"),
		"same-origin, forged mark _": as("alice", "Sec-Fetch-Site", "same-origin", "AICODED_SAME_ORIGIN", "0"),
	} {
		method, path := http.MethodPost, "/signup"
		if h.Get("Upgrade") != "" {
			method, path = http.MethodGet, "/signup/__ws"
		}
		w := serve(g, method, "events.localhost:8080", path, h, "")
		assert.Equal(t, seen("", true, "1"), w.Body.String(), name)
	}
}

func TestDevAnonymousPersonaAdmin(t *testing.T) {
	g := newPublicGateway(t)
	assert.Contains(t, serve(g, http.MethodGet, "events.localhost:8080", personaPath, nil, "").Body.String(), `value="anonymous"`)
	w := serve(g, http.MethodGet, "events.localhost:8080", "/admin", as("anonymous", viewer.Header, "forged", "AICODED-VIEWER", "forged"), "")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
	assert.Equal(t, "no token\n", w.Body.String(), "no token reaches the app")
	w = serve(g, http.MethodGet, "events.localhost:8080", "/signup", as("anonymous"), "")
	assert.Equal(t, seen("", true, ""), w.Body.String())
}
