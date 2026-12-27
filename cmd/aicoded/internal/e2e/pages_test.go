package e2e

import (
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"aicoded.dev/framework/cmd/aicoded/internal/check"
	"aicoded.dev/framework/cmd/aicoded/internal/devapi"
	"aicoded.dev/framework/cmd/aicoded/internal/devconfig"
	"aicoded.dev/framework/cmd/aicoded/internal/generate"
)

func TestPagesRender(t *testing.T) {
	s := startSite(t)
	resp, _ := s.get(t, "viewer", "/")
	assert.Equal(t, http.StatusFound, resp.StatusCode)
	assert.Equal(t, "/home", resp.Header.Get("Location"))

	resp, body := s.get(t, "viewer", "/home")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `<p id="viewer">viewer</p>`)
	assert.Equal(t, "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; "+
		"connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'",
		resp.Header.Get("Content-Security-Policy"))
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	assert.Regexp(t, `<link rel="stylesheet" href="/_aicoded/assets/pages/index-[^"]+\.css">`, body)
}

func TestValuesAreEscapedByContext(t *testing.T) {
	s := startSite(t)
	q := `<script>alert(1)</script>"&`
	_, body := s.get(t, "viewer", "/home?q="+url.QueryEscape(q)+"&link="+url.QueryEscape("javascript:alert(1)"))
	assert.Contains(t, body, `<p id="echo">&lt;script&gt;alert(1)&lt;/script&gt;&#34;&amp;</p>`)
	assert.Contains(t, body, `id="link" href="about:invalid#aicoded-unsafe-url"`)
	assert.Contains(t, body, `href="/home?q=%3cscript%3ealert%281%29%3c%2fscript%3e%22%26"`)
	assert.Contains(t, body, `<script type="application/json" id="page-data">{"q":"\u003cscript\u003ealert(1)\u003c/script\u003e\"\u0026"}</script>`)
	assert.NotContains(t, body, "<script>alert")
}

func TestAccessByRole(t *testing.T) {
	s := startSite(t)
	for _, c := range []struct {
		persona, path string
		status        int
	}{
		{"viewer", "/notes", http.StatusForbidden},
		{"editor", "/notes", http.StatusOK},
		{"editor", "/notes/abc", http.StatusNotFound},
		{"viewer", "/notes/1", http.StatusForbidden},
		{"editor", "/admin/live", http.StatusForbidden},
		{"admin", "/admin/live", http.StatusOK},
		{"admin", "/admin", http.StatusFound},
	} {
		resp, _ := s.get(t, c.persona, c.path)
		assert.Equal(t, c.status, resp.StatusCode, "%+v", c)
	}
}

// TestAccessSection checks that the permission list says what TestAccessByRole sees.
func TestAccessSection(t *testing.T) {
	s := startSite(t)
	data, err := os.ReadFile(filepath.Join(s.dir, "aicoded.yaml"))
	require.NoError(t, err)
	assert.Equal(t, `app: site
audience:
  internal: [everyone]
# access is written by aicoded generate from <ssr:access>; do not edit it
access:
  "/admin/live":
    require: ["admin"]
  "/admin/settings":
    require: ["admin"]
  "/home":
    require: ["*"]
  "/notes":
    require: ["editor"]
  "/notes/{id}":
    require: ["editor"]
    guard: true
    calls: ["star"]
`, string(data))
}

// writeApp writes the app name with files, next to its go.mod, go.sum and main.go, in a new folder,
// and returns the app's folder. The app uses the framework in checkout.
func writeApp(t *testing.T, name, checkout string, files map[string]string) string {
	t.Helper()
	gomod := regexp.MustCompile(`(?m)^replace aicoded.dev/framework => .*$`).ReplaceAllLiteralString(
		strings.Replace(readFile(t, filepath.Join("testdata", "site", "go.mod")), "module site", "module "+name, 1),
		"replace aicoded.dev/framework => "+checkout)
	dir := filepath.Join(t.TempDir(), name)
	files = maps.Clone(files)
	files["go.mod"] = gomod
	files["go.sum"] = readFile(t, filepath.Join("testdata", "site", "go.sum"))
	files["main.go"] = "package main\n\nimport (\n\t\"aicoded.dev/framework/app\"\n\n\t\"" + name + "/pages\"\n)\n\nfunc main() {\n\tapp.Main(app.Options{Handler: pages.NewHandler()})\n}\n"
	for rel, text := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte(text), 0o600))
	}
	return dir
}

// writeEvents writes, in a new folder, the app events: a public page with a form under a public
// layout, and a page for organisers. It returns the app's folder.
func writeEvents(t *testing.T, checkout string) string {
	return writeApp(t, "events", checkout, map[string]string{
		"aicoded.yaml": "app: events\naudience: {public: true, internal: [everyone]}\n",
		"pages/index.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><ssr:access role="public"/><title>Events</title></head>` +
			`<body><ssr:content default="events"/></body></html>`,
		"pages/events/index.html": `<ssr:access role="public"/><ssr:var name="viewer" type="string"/><h1>Events</h1><p id="viewer">{{ viewer }}</p>` +
			`<ssr:form name="join"><ssr:input name="name" type="text" required/><button type="submit">Join</button></ssr:form>`,
		"pages/events/dataprovider.go": `package events

import (
	"context"

	"aicoded.dev/framework/auth"
	"aicoded.dev/framework/web"
)

// DP shows who views the page and takes sign-ups.
type DP struct{}

// NewDP returns the page's data provider.
func NewDP() *DP { return &DP{} }

// Data shows the viewer's name.
func (p *DP) Data(ctx context.Context, _ *web.Request, _ web.ResponseWriter, data *RouteData) error {
	data.Viewer = auth.Viewer(ctx).Name
	return nil
}

// InitJoin leaves the form empty.
func (p *DP) InitJoin(context.Context, *web.Request, web.ResponseWriter, *FormJoinValues) error {
	return nil
}

// ProcessJoin takes a sign-up.
func (p *DP) ProcessJoin(context.Context, *web.Request, web.ResponseWriter, *FormJoinValues) error {
	return web.Redirect("/events")
}
`,
		"pages/admin/index.html": `<ssr:access role="organisers"/><h1>Admin</h1>`,
	})
}

// An app with a public page and a page for organisers generates, builds and passes aicoded check.
func TestPublicPageGenerates(t *testing.T) {
	requireGo(t)
	checkout, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	require.NoError(t, err)
	dir := writeEvents(t, checkout)

	_, err = generate.Run(dir, generate.Options{})
	require.NoError(t, err)
	assert.Equal(t, `app: events
audience: {public: true, internal: [everyone]}
# access is written by aicoded generate from <ssr:access>; do not edit it
access:
  "/":
    public: true
  "/admin":
    require: ["organisers"]
  "/events":
    public: true
`, readFile(t, filepath.Join(dir, "aicoded.yaml")))
	r, err := check.Run(t.Context(), filepath.Dir(dir), check.Options{Frozen: true, FrameworkDir: checkout})
	require.NoError(t, err)
	var out strings.Builder
	require.NoError(t, r.WriteText(&out))
	assert.True(t, r.OK(), out.String())
}

// An app with public, optional, visitors' and employees' pages generates, builds and passes aicoded
// check, and is refused without its visitors section.
func TestVisitorPagesGenerate(t *testing.T) {
	requireGo(t)
	checkout, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	require.NoError(t, err)
	const list = "app: shop\naudience: {public: true, internal: [everyone]}\n"
	files := map[string]string{
		"aicoded.yaml": list + "visitors: {login: aicoded, roles: [premium]}\n",
		"pages/index.html": `<!doctype html><html lang="en"><head><meta charset="utf-8"><ssr:access role="public"/><title>Shop</title></head>` +
			`<body><ssr:content default="prices"/></body></html>`,
		"pages/prices/index.html":         `<ssr:access role="public" visitor="optional"/><h1>Prices</h1>`,
		"pages/account/index.html":        `<ssr:access role="visitor"/><ssr:content default="orders"/>`,
		"pages/account/orders/index.html": `<h1>Orders</h1>`,
		"pages/account/club/index.html":   `<ssr:access role="visitor" visitor-role="premium"/><h1>Club</h1>`,
		"pages/staff/index.html":          `<ssr:access role="staff"/><h1>Staff</h1>`,
	}
	dir := writeApp(t, "shop", checkout, files)
	_, err = generate.Run(dir, generate.Options{})
	require.NoError(t, err)
	assert.Equal(t, files["aicoded.yaml"]+`# access is written by aicoded generate from <ssr:access>; do not edit it
access:
  "/":
    public: true
  "/account":
    visitor: required
  "/account/club":
    visitor: required
    visitor_roles: ["premium"]
  "/account/orders":
    visitor: required
  "/prices":
    public: true
    visitor: optional
  "/staff":
    require: ["staff"]
`, readFile(t, filepath.Join(dir, "aicoded.yaml")))
	r, err := check.Run(t.Context(), filepath.Dir(dir), check.Options{Frozen: true, FrameworkDir: checkout})
	require.NoError(t, err)
	var out strings.Builder
	require.NoError(t, r.WriteText(&out))
	assert.True(t, r.OK(), out.String())

	files["aicoded.yaml"] = list
	_, err = generate.Run(writeApp(t, "shop", checkout, files), generate.Options{})
	assert.ErrorContains(t, err, "E-MAN-039")
}

// aicoded dev starts an app whose public pages generate has not written into its permission list
// yet. A public page sees no viewer whichever persona is chosen, takes a post from its own site
// only, and the persona anonymous opens no other page.
func TestDevPublicPages(t *testing.T) {
	requireGo(t)
	s, err := launch(writeEvents(t, ""), devconfig.Workspace{Personas: []devconfig.Persona{{Name: "organiser", Roles: []string{"organisers"}}}})
	require.NoError(t, err)
	t.Cleanup(s.stop)

	resp, page := s.get(t, "organiser", "/events")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, page, `<p id="viewer"></p>`)
	resp, _ = s.get(t, "organiser", "/admin")
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	resp, _ = s.get(t, "anonymous", "/admin")
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	join := url.Values{"_aicoded_form": {field(t, page, "_aicoded_form")}, "name": {"Ann"}}
	resp, _ = s.post(t, "anonymous", "/events", join)
	assert.Equal(t, http.StatusSeeOther, resp.StatusCode)
	for _, origin := range []string{"http://other.localhost:1", ""} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url("/events"), strings.NewReader(join.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, _ = s.do(t, "organiser", req)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, "origin %q", origin)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

// Defect 1: a valid token from a page the viewer may open does not reach the Process hook of
// a form under a parent that denies the viewer.
func TestPostUnderDeniedParent(t *testing.T) {
	s := startSite(t)
	_, page := s.get(t, "editor", "/notes")
	_, settings := s.get(t, "admin", "/admin/settings")
	denied, saved := s.logged(t, "processed", "form", "save", "by", "editor"), s.logged(t, "processed", "form", "save", "by", "admin")
	save := func(persona, token string) *response {
		resp, _ := s.post(t, persona, "/admin/settings", url.Values{
			"_aicoded_form": {field(t, settings, "_aicoded_form")},
			"_aicoded_csrf": {token},
			"motto":         {"x"},
		})
		return resp
	}
	assert.Equal(t, http.StatusForbidden, save("editor", field(t, page, "_aicoded_csrf")).StatusCode)
	assert.Equal(t, http.StatusSeeOther, save("admin", field(t, settings, "_aicoded_csrf")).StatusCode)
	s.waitLogged(t, saved+1, "processed", "form", "save", "by", "admin")
	assert.Equal(t, denied, s.logged(t, "processed", "form", "save", "by", "editor"))
}

func TestNotesFlow(t *testing.T) {
	s := startSite(t)
	// form fills the add form of persona's list page with kv.
	form := func(persona string, kv ...string) url.Values {
		_, page := s.get(t, persona, "/notes")
		v := url.Values{"_aicoded_form": {field(t, page, "_aicoded_form")}, "_aicoded_csrf": {field(t, page, "_aicoded_csrf")}}
		for i := 0; i < len(kv); i += 2 {
			v.Set(kv[i], kv[i+1])
		}
		return v
	}
	invalid, added := s.logged(t, "processed", "form", "add", "by", "editor2"), s.logged(t, "processed", "form", "add", "by", "editor")

	for _, bad := range []url.Values{form("editor2", "title", "", "priority", "1"), form("editor2", "title", "x", "priority", "9")} {
		resp, body := s.post(t, "editor2", "/notes", bad)
		assert.Equal(t, http.StatusOK, resp.StatusCode)
		assert.Contains(t, body, `id="form-error"`)
	}

	resp, _ := s.post(t, "editor", "/notes", form("editor", "title", "Mine", "priority", "2"))
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	s.waitLogged(t, added+1, "processed", "form", "add", "by", "editor")
	assert.Equal(t, invalid, s.logged(t, "processed", "form", "add", "by", "editor2"), "Process never runs for an invalid form")
	note := resp.Header.Get("Location")
	require.Regexp(t, `^/notes/\d+$`, note)
	resp, body := s.get(t, "editor", note)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, body, `<h1 id="title">Mine</h1>`)

	denied, renamed := s.logged(t, "processed", "form", "rename", "by", "editor2"), s.logged(t, "processed", "form", "rename", "by", "editor")
	resp, _ = s.get(t, "editor2", note)
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "the guard hides other viewers' notes")
	_, other := s.get(t, "editor2", "/notes")
	rename := func(persona, token, title string) *response {
		resp, _ := s.post(t, persona, note, url.Values{
			"_aicoded_form": {routeKey("/notes/n_id") + ".rename"},
			"_aicoded_csrf": {token},
			"title":         {title},
		})
		return resp
	}
	assert.Equal(t, http.StatusNotFound, rename("editor2", field(t, other, "_aicoded_csrf"), "Theirs").StatusCode)
	assert.Equal(t, http.StatusSeeOther, rename("editor", field(t, body, "_aicoded_csrf"), "Renamed").StatusCode)
	s.waitLogged(t, renamed+1, "processed", "form", "rename", "by", "editor")
	assert.Equal(t, denied, s.logged(t, "processed", "form", "rename", "by", "editor2"))
	_, body = s.get(t, "editor", note)
	assert.Contains(t, body, `<h1 id="title">Renamed</h1>`)
}

func TestFormTokens(t *testing.T) {
	s := startSite(t)
	_, page := s.get(t, "editor", "/notes")
	_, adminPage := s.get(t, "admin", "/notes")
	id := field(t, page, "_aicoded_form")
	for name, token := range map[string]string{"no token": "", "another viewer's token": field(t, adminPage, "_aicoded_csrf")} {
		resp, _ := s.post(t, "editor", "/notes", url.Values{"_aicoded_form": {id}, "_aicoded_csrf": {token}, "title": {"x"}, "priority": {"1"}})
		assert.Equal(t, http.StatusForbidden, resp.StatusCode, name)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url("/notes"),
		strings.NewReader(url.Values{"_aicoded_form": {id}, "_aicoded_csrf": {field(t, page, "_aicoded_csrf")}}.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://other.localhost:1")
	resp, _ := s.do(t, "editor", req)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "cross-site")
}

func TestBodyLimit(t *testing.T) {
	s := startSite(t)
	resp, _ := s.post(t, "editor", "/notes", url.Values{"x": {strings.Repeat("a", 33<<20)}})
	assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)
}

func TestAssetsServed(t *testing.T) {
	s := startSite(t)
	_, body := s.get(t, "admin", "/admin/live")
	assert.Contains(t, body, "/_aicoded/assets/aicoded/reactive-")
	links := regexp.MustCompile(`(?:src|href)="(/_aicoded/assets/[^"]+)"`).FindAllStringSubmatch(body, -1)
	require.NotEmpty(t, links)
	for _, m := range links {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.url(m[1]), nil)
		require.NoError(t, err)
		req.Header.Set("Accept-Encoding", "gzip")
		resp, _ := s.do(t, "admin", req)
		assert.Equal(t, http.StatusOK, resp.StatusCode, m[1])
		assert.Equal(t, "public, max-age=31536000, immutable", resp.Header.Get("Cache-Control"), m[1])
		assert.Equal(t, "gzip", resp.Header.Get("Content-Encoding"), m[1])
	}
}

// The list page is a gate: its access rule covers the note pages below it, and its markup and
// add form are not on them.
func TestListIsAGate(t *testing.T) {
	s := startSite(t)
	note := addNote(t, s, "editor", "Gated")
	resp, page := s.get(t, "editor", note)
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotContains(t, page, `id="notes"`, "the list is not on the note page")
	assert.NotContains(t, page, `name="priority"`, "nor its add form")

	resp, _ = s.get(t, "viewer", note)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode, "the list's role rule covers the note page")

	_, list := s.get(t, "editor", "/notes")
	added := s.logged(t, "processed", "form", "add", "by", "editor")
	resp, _ = s.post(t, "editor", note, url.Values{
		"_aicoded_form": {field(t, list, "_aicoded_form")},
		"_aicoded_csrf": {field(t, list, "_aicoded_csrf")},
		"title":         {"Through the gate"},
		"priority":      {"1"},
	})
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode, "the add form is not on the note page")
	addNote(t, s, "editor", "After the gate")
	s.waitLogged(t, added+1, "processed", "form", "add", "by", "editor")
}

// addNote adds a note as persona through the form and returns its path.
func addNote(t *testing.T, s *site, persona, title string) string {
	t.Helper()
	_, page := s.get(t, persona, "/notes")
	resp, _ := s.post(t, persona, "/notes", url.Values{
		"_aicoded_form": {field(t, page, "_aicoded_form")},
		"_aicoded_csrf": {field(t, page, "_aicoded_csrf")},
		"title":         {title},
		"priority":      {"1"},
	})
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	return resp.Header.Get("Location")
}

// logged returns how many of the app's log entries have the message msg and the attributes kv,
// given as key, value pairs.
func (s *site) logged(t *testing.T, msg string, kv ...string) int {
	t.Helper()
	entries, err := s.ws.Logs(t.Context(), devapi.LogQuery{App: s.app, Contains: msg, Limit: 1000})
	require.NoError(t, err)
	n := 0
	for _, e := range entries {
		if e.Message == msg && hasAttrs(e.Attrs, kv) {
			n++
		}
	}
	return n
}

// hasAttrs reports whether attrs holds every key, value pair of kv.
func hasAttrs(attrs map[string]any, kv []string) bool {
	for i := 0; i < len(kv); i += 2 {
		if v, ok := attrs[kv[i]]; !ok || fmt.Sprint(v) != kv[i+1] {
			return false
		}
	}
	return true
}

// waitLogged waits until the app has logged msg with the attributes kv n times. The app's lines
// arrive in order, so once a line is in, every line logged before it is too: a test counts a
// refused action by attributes that only the refused actor's line has, after it waits for a
// later allowed one.
func (s *site) waitLogged(t *testing.T, n int, msg string, kv ...string) {
	t.Helper()
	assert.Eventually(t, func() bool { return s.logged(t, msg, kv...) == n }, 5*time.Second, 20*time.Millisecond,
		"want %s %v logged exactly %d times", msg, kv, n)
}
