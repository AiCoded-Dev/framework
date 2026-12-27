package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"aicoded.dev/framework/internal/routecases"
	"aicoded.dev/framework/manifest"
	"aicoded.dev/framework/runnerproto"
)

func TestRouterServesCases(t *testing.T) {
	for _, c := range routecases.Cases {
		routes := map[string]Route{}
		for _, f := range c.Folders {
			r := &fakeRoute{name: f, access: Access{Roles: []string{"*"}}, log: &callLog{}}
			if !slices.Contains(c.Keys, accessKey(f)) || slices.Contains(c.Layouts, f) {
				r.layout, r.children = true, defaultPage(f, c.Folders)
			}
			routes[f] = r
		}
		w := httptest.NewRecorder()
		New(routes, Options{}).ServeHTTP(w, request(http.MethodGet, c.Path, "alice", nil))
		if c.Want == "" {
			assert.NotEqual(t, http.StatusOK, w.Code, "%v at %s", c.Folders, c.Path)
			continue
		}
		assert.Equal(t, http.StatusOK, w.Code, "%v at %s", c.Folders, c.Path)
		assert.Equal(t, c.Want, accessKey(w.Header().Get("X-Route")), "%v at %s", c.Folders, c.Path)
	}
}

// An anonymous request reaches exactly the public paths. A fake page has no live values, so on a
// public live path the checks pass and the handler answers 404 instead of upgrading.
func TestMuxPublicCases(t *testing.T) {
	for _, c := range routecases.Cases {
		r, live := caseRequest(c, "")
		w := httptest.NewRecorder()
		h := New(publicRoutes(c), Options{})
		h.ServeHTTP(w, r)
		_, _, _, known := h.(*mux).match(strings.TrimSuffix(r.URL.Path, liveSuffix))
		switch {
		case !c.Public && !known:
			assert.Equal(t, http.StatusNotFound, w.Code, "%v at %s", c.Folders, c.Path)
		case !c.Public:
			assert.Equal(t, http.StatusUnauthorized, w.Code, "%v at %s", c.Folders, c.Path)
		case live:
			assert.Equal(t, http.StatusNotFound, w.Code, "%v at %s", c.Folders, c.Path)
		default:
			assert.Contains(t, []int{http.StatusOK, http.StatusFound}, w.Code, "%v at %s", c.Folders, c.Path)
		}
	}
}

// A visitor reaches exactly the visitors' pages and the public paths, and neither an employee nor
// an anonymous request reaches a visitors' page.
func TestMuxVisitorCases(t *testing.T) {
	for _, c := range routecases.VisitorCases {
		h := New(publicRoutes(c), Options{})
		serve := func(viewer, visitor string) (*httptest.ResponseRecorder, bool) {
			r, live := caseRequest(c, viewer)
			if visitor != "" {
				r = r.WithContext(withVisitor(r.Context(), visitor))
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w, live
		}
		w, live := serve("", "vis_a")
		switch {
		case !c.Visitor && !c.Public:
			want := http.StatusNotFound
			if c.Want != "" || live {
				want = http.StatusUnauthorized
			}
			assert.Equal(t, want, w.Code, "%s as a visitor", c.Path)
		case live:
			assert.Equal(t, http.StatusNotFound, w.Code, "%s as a visitor", c.Path)
		case c.Want == "":
			assert.Equal(t, http.StatusFound, w.Code, "%s as a visitor", c.Path)
		default:
			assert.Equal(t, http.StatusOK, w.Code, "%s as a visitor", c.Path)
			assert.Equal(t, c.Want, accessKey(w.Header().Get("X-Route")), "%s as a visitor", c.Path)
		}
		if c.Visitor {
			for _, viewer := range []string{"", "alice"} {
				w, _ := serve(viewer, "")
				assert.Equal(t, http.StatusUnauthorized, w.Code, "%s as %q", c.Path, viewer)
			}
		}
	}
}

// No page is served at a path the matcher calls unknown: a signed-in viewer gets 404 too, but at a
// layout without a rule, which opens its default page.
func TestUnknownNeverServes(t *testing.T) {
	for _, c := range routecases.Cases {
		if len(c.PublicKeys) == 0 || !publicAccess(c).Unknown(c.Path) {
			continue
		}
		h := New(publicRoutes(c), Options{})
		r, _ := caseRequest(c, "")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		assert.Contains(t, []int{http.StatusNotFound, http.StatusUnauthorized}, w.Code, "%v at %s", c.Folders, c.Path)

		want := http.StatusNotFound
		if slices.Contains(c.NoRule, c.Path) {
			want = http.StatusFound
		}
		r, _ = caseRequest(c, "alice")
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		assert.Equal(t, want, w.Code, "%v at %s as alice", c.Folders, c.Path)
	}
}

func FuzzUnknownNeverServes(f *testing.F) {
	for _, c := range routecases.Cases {
		f.Add(c.Path)
	}
	for _, path := range []string{"/admin%2F..%2Fbook", "//admin", "/admin/../book", "/staff", "/x/__ws", "/deep", "/deep/a/in", "/p/w", "/p/w/d", "/p/a/d"} {
		f.Add(path)
	}
	site := routecases.Case{
		Folders:    []string{"/", "/book", "/book/n_id", "/admin", "/staff", "/staff/list", "/deep/s_x", "/deep/s_x/in", "/p/w/c", "/p/s_x/d"},
		Keys:       []string{"/", "/book", "/book/{id}", "/admin", "/staff/list", "/deep/{x}/in", "/p/w/c", "/p/{x}/d"},
		PublicKeys: []string{"/", "/book", "/book/{id}", "/p/w/c"},
		Layouts:    []string{"/"},
	}
	h, routes := New(publicRoutes(site), Options{}), publicAccess(site)
	f.Fuzz(func(t *testing.T, target string) {
		u, err := url.ParseRequestURI(target)
		if err != nil || !routes.Unknown(target) {
			t.Skip()
		}
		for _, viewer := range []string{"", "alice"} {
			r := request(http.MethodGet, "/", viewer, nil)
			r.URL, r.RequestURI = u, target
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			assert.Equal(t, http.StatusNotFound, w.Code, "%s as %q", target, viewer)
		}
	})
}

func TestMatchRouteUsesRouterPaths(t *testing.T) {
	keys := map[string]manifest.Access{"/notes/{id}": {}}
	assert.Equal(t, "/notes/{id}", manifest.MatchRoute(keys, "/notes/12"+liveSuffix))
	assert.Equal(t, manifest.TargetAssets, manifest.MatchRoute(keys, assetsPrefix+"x.js"))
}

// The matcher calls assets the paths where the pages handler serves a root file, and no others.
func TestRootFilePaths(t *testing.T) {
	h := New(map[string]Route{"/s_lang": &fakeRoute{name: "lang", access: Access{Public: true}, log: &callLog{}}}, Options{Assets: testRootFiles})
	keys := map[string]manifest.Access{"/{lang}": {Public: true}}
	for _, path := range []string{"/robots.txt", "/favicon.ico", "/robots.txt?x=1", "/robots%2Etxt", "/%66avicon.ico",
		"/robots.txt/", "//robots.txt", "/./robots.txt", "/robots.txt/__ws", "/robots.txt%2F", "/robots.txt%00", "/Robots.txt", "/x/robots.txt", "/security.txt"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, request(http.MethodGet, path, "", nil))
		file := w.Code == http.StatusOK && w.Header().Get("X-Route") == ""
		assert.Equal(t, file, manifest.MatchRoute(keys, path) == manifest.TargetAssets, path)
	}
}

// caseRequest returns a GET of the path of c as subject, and whether it opens a live connection,
// as it does on a live path.
func caseRequest(c routecases.Case, subject string) (r *http.Request, live bool) {
	r = request(http.MethodGet, c.Path, subject, nil)
	live = strings.HasSuffix(r.URL.Path, liveSuffix)
	if live {
		r.Header.Set("Connection", "Upgrade")
		r.Header.Set("Upgrade", "websocket")
		r.Header.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
	}
	return r, live
}

// publicRoutes returns fake routes for the folders of c: public for those of its public keys, for
// visitors for those of its visitor keys, and for employees for the others.
func publicRoutes(c routecases.Case) map[string]Route {
	routes := map[string]Route{}
	for _, f := range c.Folders {
		r := &fakeRoute{name: f, access: Access{Roles: []string{"*"}}, log: &callLog{}}
		if slices.Contains(c.PublicKeys, accessKey(f)) {
			r.access = Access{Public: true, VisitorOptional: slices.Contains(c.OptionalKeys, accessKey(f))}
		}
		if slices.Contains(c.VisitorKeys, accessKey(f)) {
			r.access = Access{Visitor: true}
		}
		if slices.Contains(c.NoRule, f) {
			r.access = Access{}
		}
		if !slices.Contains(c.Keys, accessKey(f)) || slices.Contains(c.Layouts, f) {
			r.layout, r.children = true, defaultPage(f, c.Folders)
		}
		routes[f] = r
	}
	return routes
}

// publicAccess returns the matcher of the keys of c, public for its public keys.
func publicAccess(c routecases.Case) *manifest.Routes {
	access := map[string]manifest.Access{}
	for _, k := range c.Keys {
		access[k] = manifest.Access{Public: slices.Contains(c.PublicKeys, k)}
	}
	return manifest.NewRoutes(access)
}

// accessKey returns the access key of the page folder f: /notes/n_id becomes /notes/{id}.
func accessKey(f string) string {
	segs := segments(f)
	for i, s := range segs {
		if name, _, ok := paramFolder(s); ok {
			segs[i] = "{" + name + "}"
		}
	}
	return "/" + strings.Join(segs, "/")
}

// defaultPage returns the first folder right below f in folders that is not a parameter folder,
// relative to f, or "".
func defaultPage(f string, folders []string) string {
	for _, g := range folders {
		if rest, ok := strings.CutPrefix(g, strings.TrimSuffix(f, "/")+"/"); ok && rest != "" && !strings.Contains(rest, "/") {
			if _, _, param := paramFolder(rest); !param {
				return rest
			}
		}
	}
	return ""
}
