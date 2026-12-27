package dev

import (
	"context"
	"fmt"
	"html/template"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"aicoded.dev/framework/cmd/aicoded/internal/devconfig"
	"aicoded.dev/framework/cmd/aicoded/internal/problem"
	"aicoded.dev/framework/internal/errs"
	"aicoded.dev/framework/internal/tracectx"
	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/runnerproto"
	"aicoded.dev/framework/runnerproto/viewer"
)

const (
	personaCookie = "aicoded_dev_persona"
	// hostPrefix starts, byte for byte, the name of every cookie that reaches an app or that an
	// app sets.
	hostPrefix = "__Host-"
	// ownCookies starts, in lower case, the name of each cookie of the runner's, which never
	// reaches an app.
	ownCookies  = "__host-aicoded"
	personaPath = "/_aicoded/persona"
	// anonymousPersona is the persona with no viewer token, as a visitor with no session.
	anonymousPersona = "anonymous"
	pageCSP          = "default-src 'none'; form-action 'self'; frame-ancestors 'none'"
)

var pages = template.Must(template.New("").Parse(`
{{define "persona"}}<!doctype html><title>View as</title><h1>View the app as</h1>
{{range .Personas}}<form method="post"><input type="hidden" name="name" value="{{.Name}}"><button>{{.Name}}</button></form>{{end}}
{{with .VisitorLogin}}<p>On visitors' pages, <a href="{{.}}">sign in as a test visitor</a>.</p>{{end}}{{end}}
{{define "visitors"}}<!doctype html><title>Sign in as a visitor</title><h1>Sign in as a test visitor</h1>
{{range .}}<form method="post"><input type="hidden" name="id" value="{{.ID}}"><button>{{.Name}}</button>
{{.ID}}, {{or .Email "no email"}}{{range $i, $r := .Roles}}{{if $i}}, {{else}}; roles: {{end}}{{$r}}{{end}}</form>{{end}}{{end}}
{{define "starting"}}<!doctype html><title>{{.}} is starting</title><h1>{{.}} is starting</h1>
<p>aicoded dev is building the app. This page reloads by itself.</p>{{end}}
{{define "stopped"}}<!doctype html><title>{{.App}} is stopped</title><h1>{{.App}} is stopped</h1>
<p>{{.App}} is stopped. Start it on the dev UI at <a href="{{.UI}}">{{.UI}}</a>.</p>{{end}}
{{define "manual"}}<!doctype html><title>{{.App}} is not running</title><h1>{{.App}} is not running</h1>
<p>{{.App}} runs by hand and is not running now. Start it with:</p><pre>{{.Command}}</pre>{{end}}
{{define "unanswered"}}<!doctype html><title>{{.}} did not answer</title><h1>{{.}} did not answer</h1>
<p>aicoded dev could not reach the app. Its log lines say why.</p>{{end}}
{{define "failed"}}<!doctype html><title>{{.App}} is not running</title><h1>{{.App}} is not running</h1>
<p>aicoded dev could not build or start the app:</p>
<ul>{{range .Problems}}<li><p>{{with .Code}}<b>{{.}}</b> {{end}}{{with .Pos}}at <code>{{.}}</code>{{end}}</p><pre>{{.Message}}</pre>
{{with .Fix}}<p>Fix: {{.}}</p>{{end}}{{with .Docs}}<p><a href="{{.}}">{{.}}</a></p>{{end}}</li>{{end}}</ul>{{end}}
{{define "refused"}}<!doctype html><title>{{.Title}}</title><h1>{{.Title}}</h1>
<p>{{.Text}}</p><p><b>{{.Code}}</b>. Fix: {{.Fix}}</p>
<p><a href="{{.URL}}">More about {{.Code}}</a></p>{{end}}`))

// refusal is a page of the gateway's that refuses a request with a code, as the runner's pages do.
type refusal struct{ Title, Text, Code, Fix string }

// URL is where the refusal's code is explained.
func (r refusal) URL() string { return errs.DocsBase + r.Code }

// crossSite refuses a form post or live connection to a public or visitors' page that does not come
// from the app's own site.
var crossSite = refusal{Title: "Request refused",
	Text: "This page takes forms and live updates only from the app's own site, and this request came from another site " +
		"or did not say where it came from.",
	Code: "E-RUN-020", Fix: "send the form or open the live connection from a page of the app itself; " +
		"a tool must send Sec-Fetch-Site: same-origin, or an Origin of the app's own address"}

// noRole refuses a visitor without the visitor roles of a visitors' page.
var noRole = refusal{Title: "This page needs a visitor role",
	Text: "You are signed in as a visitor, but this page opens only to visitors with a role you do not have.",
	Code: "E-RUN-031", Fix: "give the visitor the role on an employees' page of the app, which calls auth.SetVisitorRoles; " +
		"in aicoded dev, you can also sign in as the test visitor with that role at " + visitorLoginPath}

// Gateway fronts apps at http://<app>.localhost:<port>, and serves the dev UI at
// http://localhost:<port>. It stands in for the company login, visitor login and the runner: a
// request to a public page, or to an unknown path of an app with public pages, reaches the app with
// a fresh anonymous viewer token, whatever the persona; one to a visitors' page, or to a public page
// that may recognise a visitor, with the token of the test visitor chosen on
// /_aicoded/visitor/login; and every other request with a fresh viewer token for the persona chosen
// on /_aicoded/persona, or none for the persona anonymous. Client headers
// that start with Aicoded- or Aicoded_ never reach the app, and of the client's cookies only those
// whose name starts with __Host- and not __Host-aicoded do; a cookie the app sets reaches the
// browser by the same rule, and never in an interim (1xx) answer. An app that is starting, failed
// or stopped gets a page that says so instead.
type Gateway struct {
	port     string
	signer   *Signer
	ui       http.Handler
	mu       sync.RWMutex
	personas []devconfig.Persona
	apps     map[string]*gatewayApp
}

// gatewayApp is what the gateway serves at an app's host: the app through proxy, with its access
// section and the routes of it, whether it has public pages, and its test visitors; the starting or
// stopped page; or, with none of them, the failed page with problems.
type gatewayApp struct {
	proxy     *httputil.ReverseProxy
	transport *http.Transport
	access    map[string]manifest.Access
	routes    *manifest.Routes
	public    bool
	visitors  *visitorStore
	starting  bool
	stopped   bool
	problems  []problem.Problem
}

// forward is what the gateway adds to a request to an app: the viewer token, if any, and
// whether to mark the request same-origin. With noStore, no cache may keep the app's answer.
type forward struct {
	token      string
	sameOrigin bool
	noStore    bool
}

type forwardKey struct{}

// NewGateway returns a gateway for apps served on port, which serves ui at the bare host. With
// no personas, a viewer is the persona no-roles; the persona anonymous always comes last.
func NewGateway(port int, personas []devconfig.Persona, signer *Signer, ui http.Handler) *Gateway {
	g := &Gateway{port: strconv.Itoa(port), signer: signer, ui: ui, apps: map[string]*gatewayApp{}}
	g.setPersonas(personas)
	return g
}

// setPersonas sets the personas a viewer can choose from, followed by the persona anonymous;
// with none, the persona no-roles and then anonymous.
func (g *Gateway) setPersonas(personas []devconfig.Persona) {
	if len(personas) == 0 {
		personas = []devconfig.Persona{{Name: "no-roles"}}
	}
	personas = append(slices.Clone(personas), devconfig.Persona{Name: anonymousPersona})
	g.mu.Lock()
	defer g.mu.Unlock()
	g.personas = personas
}

// Personas returns the personas a viewer can choose from.
func (g *Gateway) Personas() []devconfig.Persona {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return slices.Clone(g.personas)
}

// Add routes <name>.localhost to the app listening on socketPath, whose permission list is m. When
// the app does not answer, the host answers 502 with a page, and st keeps and prints a runner ERROR
// entry that says why. The proxy's other errors, such as an answer cut off on the way, st keeps as
// runner WARN entries without printing them, and so is each cookie of the app's it drops.
func (g *Gateway) Add(name, socketPath string, m manifest.Manifest, st *store) {
	g.put(name, newProxy(socketPath, m, st, log.New(entryLog{st}, "gateway: ", 0), func(w http.ResponseWriter, r *http.Request, err error) {
		if r.Context().Err() == nil {
			st.add(sourceRunner, "ERROR", "gateway: the app did not answer: "+err.Error(), true)
		}
		page(w, http.StatusBadGateway, "unanswered", name)
	}))
}

// AddManual routes <name>.localhost to the app the developer runs by hand, on socketPath, whose
// permission list is m. While the app does not answer, the host answers 503 with a page that
// shows command. st keeps a runner WARN entry, unprinted, for each cookie of the app's it drops.
func (g *Gateway) AddManual(name, socketPath, command string, m manifest.Manifest, st *store) {
	g.put(name, newProxy(socketPath, m, st, log.New(io.Discard, "", 0), func(w http.ResponseWriter, _ *http.Request, _ error) {
		page(w, http.StatusServiceUnavailable, "manual", struct{ App, Command string }{name, command})
	}))
}

// Fail answers <name>.localhost with a 503 page that lists ps.
func (g *Gateway) Fail(name string, ps []problem.Problem) {
	g.put(name, &gatewayApp{problems: slices.Clone(ps)})
}

// Starting answers <name>.localhost with a 503 page that reloads itself every second.
func (g *Gateway) Starting(name string) { g.put(name, &gatewayApp{starting: true}) }

// Stopped answers <name>.localhost with a 503 page that says the app is stopped and where to
// start it.
func (g *Gateway) Stopped(name string) { g.put(name, &gatewayApp{stopped: true}) }

// Remove answers <name>.localhost with 404, as for a name no app has.
func (g *Gateway) Remove(name string) { g.put(name, nil) }

// put serves a at the host of name, or nothing when a is nil, and closes the idle connections
// to the app served there before.
func (g *Gateway) put(name string, a *gatewayApp) {
	g.mu.Lock()
	old := g.apps[name]
	if a == nil {
		delete(g.apps, name)
	} else {
		g.apps[name] = a
	}
	g.mu.Unlock()
	if old != nil && old.transport != nil {
		old.transport.CloseIdleConnections()
	}
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, ok := g.route(r.Host)
	if !ok {
		http.Error(w, "unknown host; open http://localhost:"+g.port+"/", http.StatusMisdirectedRequest)
		return
	}
	if name == "" {
		g.ui.ServeHTTP(w, r)
		return
	}
	g.mu.RLock()
	a := g.apps[name]
	g.mu.RUnlock()
	if a == nil {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path == personaPath {
		g.persona(w, r, a)
		return
	}
	switch {
	case a.starting:
		w.Header().Set("Refresh", "1")
		page(w, http.StatusServiceUnavailable, "starting", name)
	case a.stopped:
		page(w, http.StatusServiceUnavailable, "stopped", struct{ App, UI string }{name, "http://localhost:" + g.port + "/apps/" + name})
	case a.proxy == nil:
		page(w, http.StatusServiceUnavailable, "failed", struct {
			App      string
			Problems []problem.Problem
		}{name, a.problems})
	case strings.HasPrefix(r.URL.Path, visitorPrefix):
		a.visitors.visitor(w, r)
	default:
		g.forward(w, r, name, a)
	}
}

// forward sends r to the app name through a. A request to a public page, or to the framework's
// assets, /robots.txt, /favicon.ico or an unknown path of an app with public pages, goes with an
// anonymous token, or, to a page that may recognise a visitor, with that of the signed-in visitor.
// A request to a visitors' page goes with the visitor's token, once admitVisitor lets it pass. When
// any of these is not a GET or HEAD, or opens a live connection, it must come from the app's own
// site, and goes marked so.
// Any other request goes with the chosen persona's token, or none for the persona anonymous.
func (g *Gateway) forward(w http.ResponseWriter, r *http.Request, name string, a *gatewayApp) {
	var (
		f        forward
		visitor  TestVisitor
		signedIn bool
		err      error
		now      = time.Now()
		kind     = a.routes.Kind(r.RequestURI)
		public   = a.publicPath(r.RequestURI)
	)
	if kind == manifest.VisitorsPage || kind == manifest.OptionalPage {
		f.noStore = true
		id := visitorID(r)
		if live(r) {
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			defer a.visitors.track(id, cancel)()
			r = r.WithContext(ctx)
		}
		visitor, signedIn = a.visitors.find(id)
	}
	if kind == manifest.VisitorsPage && !a.admitVisitor(w, r, visitor, signedIn) {
		return
	}
	if (public || kind == manifest.VisitorsPage) && (!reads(r) || live(r)) {
		if !sameOrigin(r) {
			page(w, http.StatusForbidden, "refused", crossSite)
			return
		}
		f.sameOrigin = true
	}
	if signedIn {
		f.token, err = g.signer.MintVisitor(visitor, name, now)
	} else if public {
		f.token, err = g.signer.MintAnonymous(name, now)
	} else if p := g.personaFor(r); p.Name != anonymousPersona {
		f.token, err = g.signer.Mint(p, name, now)
	}
	if err != nil {
		http.Error(w, "cannot mint a viewer token", http.StatusInternalServerError)
		return
	}
	a.proxy.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), forwardKey{}, f)))
}

// admitVisitor reports whether r, a request to a visitors' page of a, may reach the app as visitor,
// and answers it when not: with no visitor signed in, it sends a page load to the login page and
// answers 401 to anything else; without the roles the page asks for, it answers E-RUN-031.
func (a *gatewayApp) admitVisitor(w http.ResponseWriter, r *http.Request, visitor TestVisitor, signedIn bool) bool {
	switch {
	case !signedIn && reads(r) && !live(r):
		http.Redirect(w, r, loginFor(r), http.StatusSeeOther)
	case !signedIn:
		http.Error(w, "sign in to this site first, at "+visitorLoginPath, http.StatusUnauthorized)
	case !a.access[a.routes.Match(r.RequestURI)].AdmitsVisitor(visitor.Roles):
		page(w, http.StatusForbidden, "refused", noRole)
	default:
		return true
	}
	return false
}

// publicPath reports whether the request target uri is a public page of a, or, when a has public
// pages, the framework's assets, /robots.txt, /favicon.ico or an unknown path.
func (a *gatewayApp) publicPath(uri string) bool {
	return a.routes.Public(uri) || a.public && (a.routes.Match(uri) == manifest.TargetAssets || a.routes.Unknown(uri))
}

// reads reports whether r is a GET or HEAD.
func reads(r *http.Request) bool { return r.Method == http.MethodGet || r.Method == http.MethodHead }

// live reports whether r opens a live connection.
func live(r *http.Request) bool {
	return r.Header.Get("Upgrade") != "" || strings.HasSuffix(r.URL.Path, "/__ws")
}

// sameOrigin reports whether r comes from the site the browser opened at r.Host: one
// Sec-Fetch-Site of same-origin, or, without Sec-Fetch-Site, one Origin of http://<r.Host>.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Values("Sec-Fetch-Site"); len(site) > 0 {
		return len(site) == 1 && site[0] == "same-origin"
	}
	origin := r.Header.Values("Origin")
	return len(origin) == 1 && origin[0] == "http://"+r.Host
}

// route maps a Host header to an app name; "" is the dev UI. Only localhost
// names on the gateway's port are accepted, which also stops DNS rebinding. A Host without
// a port means port 80.
func (g *Gateway) route(hostport string) (string, bool) {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil && !strings.Contains(hostport, ":") {
		host, port, err = hostport, "80", nil
	}
	if err != nil || port != g.port {
		return "", false
	}
	host = strings.ToLower(host)
	if host == "localhost" {
		return "", true
	}
	name, ok := strings.CutSuffix(host, ".localhost")
	if !ok || name == "" || strings.Contains(name, ".") {
		return "", false
	}
	return name, true
}

// persona serves the page where a viewer of a chooses a persona. It links to the page for test
// visitors when a has visitor login.
func (g *Gateway) persona(w http.ResponseWriter, r *http.Request, a *gatewayApp) {
	g.mu.RLock()
	personas := g.personas
	g.mu.RUnlock()
	switch r.Method {
	case http.MethodGet:
		data := struct {
			Personas     []devconfig.Persona
			VisitorLogin string
		}{Personas: personas}
		if a.visitors != nil && len(a.visitors.all()) > 0 {
			data.VisitorLogin = visitorLoginPath
		}
		page(w, http.StatusOK, "persona", data)
	case http.MethodPost:
		if r.Header.Get("Origin") != "http://"+r.Host {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		name := r.PostFormValue("name")
		if !slices.ContainsFunc(personas, func(p devconfig.Persona) bool { return p.Name == name }) {
			http.Error(w, "unknown persona", http.StatusBadRequest)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: personaCookie, Value: name, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
	}
}

func (g *Gateway) personaFor(r *http.Request) devconfig.Persona {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if c, err := r.Cookie(personaCookie); err == nil {
		for _, p := range g.personas {
			if p.Name == c.Value {
				return p
			}
		}
	}
	return g.personas[0]
}

func page(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", pageCSP)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = pages.ExecuteTemplate(w, name, data)
}

// newProxy returns the entry of the app on socketPath, whose permission list is m, and makes the
// test visitors of st those of m. When the app does not answer, unanswered writes the answer; the
// proxy's other errors go to errLog, and the cookies of the app's it drops to st.
func newProxy(socketPath string, m manifest.Manifest, st *store, errLog *log.Logger, unanswered func(http.ResponseWriter, *http.Request, error)) *gatewayApp {
	t := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		},
		DisableCompression: true,
	}
	st.visitors.declare(m)
	return &gatewayApp{transport: t, access: m.Access, routes: manifest.NewRoutes(m.Access), public: m.HasPublic(), visitors: st.visitors, proxy: &httputil.ReverseProxy{
		Transport:    interimFilter{t},
		ErrorLog:     errLog,
		ErrorHandler: unanswered,
		ModifyResponse: func(resp *http.Response) error {
			dropAppCookies(resp.Header, st)
			if f, _ := resp.Request.Context().Value(forwardKey{}).(forward); f.noStore {
				forbidStore(resp.Header)
			}
			return nil
		},
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(&url.URL{Scheme: "http", Host: "app"})
			pr.Out.Host = pr.In.Host
			pr.SetXForwarded()
			h := pr.Out.Header
			for k := range h {
				if lower := strings.ToLower(k); strings.HasPrefix(lower, "aicoded-") || strings.HasPrefix(lower, "aicoded_") {
					delete(h, k)
				}
			}
			keepAppCookies(h)
			f, _ := pr.In.Context().Value(forwardKey{}).(forward)
			if f.token != "" {
				h.Set(viewer.Header, f.token)
			}
			if f.sameOrigin {
				h.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
			}
			sc := tracectx.SpanContext{TraceID: tracectx.NewTraceID(), SpanID: tracectx.NewSpanID(), Sampled: true}
			pr.Out.Header.Set("traceparent", sc.Traceparent())
		},
	}}
}

// keepAppCookies keeps in the Cookie headers of h only the cookies whose name starts with
// __Host-, byte for byte, and not with __Host-aicoded, in any case, and joins them into one Cookie
// header, or none. A pair with no name, or no "=", is dropped.
func keepAppCookies(h http.Header) {
	var kept []string
	for _, line := range h.Values("Cookie") {
		for pair := range strings.SplitSeq(line, ";") {
			pair = strings.Trim(pair, " \t")
			name, _, named := strings.Cut(pair, "=")
			if named && strings.HasPrefix(name, hostPrefix) && !strings.HasPrefix(strings.ToLower(name), ownCookies) {
				kept = append(kept, pair)
			}
		}
	}
	h.Del("Cookie")
	if len(kept) > 0 {
		h.Set("Cookie", strings.Join(kept, "; "))
	}
}

// dropAppCookies removes from h each Set-Cookie whose cookie's name does not start with __Host-,
// byte for byte, or starts with __Host-aicoded, in any case, and keeps an E-RUN-023 runner WARN
// entry, unprinted, for each in st. A cookie with no name, or no "=", has its value where its name
// would be, so its name is empty.
func dropAppCookies(h http.Header, st *store) {
	values := h.Values("Set-Cookie")
	h.Del("Set-Cookie")
	for _, v := range values {
		pair, _, _ := strings.Cut(v, ";")
		name, _, named := strings.Cut(strings.Trim(pair, " \t"), "=")
		reason := "its name does not start with __Host-, so the browser would send it to every site under the domain"
		fix := "name the cookie `__Host-…`, with `Path=/` and `Secure`, and no `Domain`"
		switch {
		case !named:
			name = ""
		case !strings.HasPrefix(name, hostPrefix):
		case strings.HasPrefix(strings.ToLower(name), ownCookies):
			reason = "its name starts with __Host-aicoded, which names the runner's own cookies"
			fix = "name the cookie `__Host-…`, but not `__Host-aicoded…`, with `Path=/` and `Secure`, and no `Domain`"
		default:
			h.Add("Set-Cookie", v)
			continue
		}
		if len(name) > 64 {
			name = name[:64] + "…"
		}
		err := errs.New("E-RUN-023", fmt.Sprintf("the app set the cookie %q, which aicoded dev dropped: %s", name, reason), fix)
		st.add(sourceRunner, "WARN", "gateway: "+err.Error(), false)
	}
}

// forbidStore makes h the headers of an answer that no cache may keep.
func forbidStore(h http.Header) {
	h.Set("Cache-Control", "no-store")
	h.Del("ETag")
	h.Del("Last-Modified")
	h.Del("Expires")
}

// interimFilter takes every Set-Cookie, Strict-Transport-Security and Clear-Site-Data out of the
// interim (1xx) answers of an app, such as 103 Early Hints, which the proxy passes on as they come,
// before ModifyResponse sees them.
type interimFilter struct{ http.RoundTripper }

func (t interimFilter) RoundTrip(r *http.Request) (*http.Response, error) {
	trace := &httptrace.ClientTrace{Got1xxResponse: func(_ int, h textproto.MIMEHeader) error {
		delete(h, "Set-Cookie")
		delete(h, "Strict-Transport-Security")
		delete(h, "Clear-Site-Data")
		return nil
	}}
	return t.RoundTripper.RoundTrip(r.WithContext(httptrace.WithClientTrace(r.Context(), trace)))
}

// entryLog is the output of a logger whose lines st keeps as runner WARN entries, unprinted.
type entryLog struct{ st *store }

func (e entryLog) Write(p []byte) (int, error) {
	e.st.add(sourceRunner, "WARN", strings.TrimSuffix(string(p), "\n"), false)
	return len(p), nil
}
