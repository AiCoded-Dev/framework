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
		r := request(http.MethodGet, c.Path, "", nil)
		live := strings.HasSuffix(r.URL.Path, liveSuffix)
		if live {
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", "websocket")
			r.Header.Set(runnerproto.SameOriginHeader, runnerproto.SameOriginValue)
		}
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

// No page is served without a signed-in viewer at a path the matcher calls unknown.
func TestUnknownNeverServes(t *testing.T) {
	for _, c := range routecases.Cases {
		if len(c.PublicKeys) == 0 || !publicAccess(c).Unknown(c.Path) {
			continue
		}
		w := httptest.NewRecorder()
		New(publicRoutes(c), Options{}).ServeHTTP(w, request(http.MethodGet, c.Path, "", nil))
		assert.Contains(t, []int{http.StatusNotFound, http.StatusUnauthorized}, w.Code, "%v at %s", c.Folders, c.Path)
	}
}

func FuzzUnknownNeverServes(f *testing.F) {
	for _, c := range routecases.Cases {
		f.Add(c.Path)
	}
	for _, path := range []string{"/admin%2F..%2Fbook", "//admin", "/admin/../book", "/staff", "/x/__ws"} {
		f.Add(path)
	}
	site := routecases.Case{
		Folders:    []string{"/", "/book", "/book/n_id", "/admin", "/staff", "/staff/list"},
		Keys:       []string{"/", "/book", "/book/{id}", "/admin", "/staff/list"},
		PublicKeys: []string{"/", "/book", "/book/{id}"},
		Layouts:    []string{"/"},
	}
	h, routes := New(publicRoutes(site), Options{}), publicAccess(site)
	f.Fuzz(func(t *testing.T, target string) {
		u, err := url.ParseRequestURI(target)
		if err != nil || !routes.Unknown(target) {
			t.Skip()
		}
		r := request(http.MethodGet, "/", "", nil)
		r.URL, r.RequestURI = u, target
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		assert.Contains(t, []int{http.StatusNotFound, http.StatusUnauthorized}, w.Code, target)
	})
}

func TestMatchRouteUsesRouterPaths(t *testing.T) {
	keys := map[string]manifest.Access{"/notes/{id}": {}}
	assert.Equal(t, "/notes/{id}", manifest.MatchRoute(keys, "/notes/12"+liveSuffix))
	assert.Equal(t, manifest.TargetAssets, manifest.MatchRoute(keys, assetsPrefix+"x.js"))
}

// publicRoutes returns fake routes for the folders of c, public for those of its public keys.
func publicRoutes(c routecases.Case) map[string]Route {
	routes := map[string]Route{}
	for _, f := range c.Folders {
		r := &fakeRoute{name: f, access: Access{Roles: []string{"*"}}, log: &callLog{}}
		if slices.Contains(c.PublicKeys, accessKey(f)) {
			r.access = Access{Public: true}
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
